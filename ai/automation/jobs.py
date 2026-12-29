import shutil

from psycopg.types.json import Jsonb

from ai.release import passed

WORKER_LOCK = 817345703


def try_lock_worker(conn):
    return conn.execute("SELECT pg_try_advisory_lock(%s)", (WORKER_LOCK,)).fetchone()[0]


def claim(conn):
    with conn.transaction():
        conn.execute("SELECT pg_advisory_xact_lock_shared(hashtext('scheduler_ai_settings'))")
        conn.execute("DELETE FROM ai_pending WHERE expires_at<=now()")
        conn.execute("DELETE FROM ai_receipts WHERE expires_at<=now()")
        conn.execute("DELETE FROM ai_dialogs WHERE expires_at<=now()")
        conn.execute("DELETE FROM scheduler_access WHERE expires_at<=now()")
        conn.execute("DELETE FROM max_deliveries WHERE expires_at<now()-interval '2 days'")
        conn.execute(
            "UPDATE ai_runs SET status='failed',finished_at=now() WHERE invalidated AND status IN ('queued','running')"
        )
        conn.execute("""
            UPDATE ai_runs SET status='failed',finished_at=now(),metrics='{"failure":"interrupted"}'
            WHERE status IN ('queued','running') AND reason IN ('schedule','examples')
            AND NOT (SELECT auto_training FROM ai_settings)
        """)
        conn.execute("""
            WITH counts AS (
                SELECT count(*) n FROM ai_examples e
                WHERE labels IS NOT NULL AND NOT EXISTS (
                    SELECT 1 FROM ai_run_examples r JOIN ai_runs m ON m.id=r.run_id
                    WHERE r.example_id=e.id AND NOT m.invalidated AND m.version IS NOT NULL
                )
            )
            INSERT INTO ai_runs(reason)
            SELECT CASE WHEN n>=threshold THEN 'examples' ELSE 'schedule' END
            FROM ai_settings CROSS JOIN counts
            WHERE auto_training AND (n>=threshold OR NOT EXISTS(
                SELECT 1 FROM ai_runs WHERE created_at>now()-interval '1 day'*interval_days))
            AND NOT EXISTS(SELECT 1 FROM ai_runs WHERE created_at>now()-interval '1 hour')
            ON CONFLICT DO NOTHING
        """)
        job = conn.execute(
            "SELECT id,status FROM ai_runs WHERE status IN ('running','queued') FOR UPDATE"
        ).fetchone()
        if not job:
            return None
        run, status = job
        if status == "queued":
            conn.execute(
                """
                INSERT INTO ai_run_examples SELECT %s,e.id FROM ai_examples e
                JOIN ai_contributions c ON c.example_id=e.id JOIN scheduler_accounts a ON c.account_id=a.id
                WHERE a.training_consent AND e.labels IS NOT NULL FOR SHARE OF e
            """,
                (run,),
            )
        conn.execute("UPDATE ai_runs SET status='running',started_at=now() WHERE id=%s", (run,))
        rows = conn.execute(
            """
            SELECT labels->>'label',phrase FROM ai_run_examples r JOIN ai_examples e ON e.id=r.example_id
            WHERE r.run_id=%s ORDER BY e.id
        """,
            (run,),
        ).fetchall()
        return run, rows


def finish(conn, run, registry, path, report):
    with conn.transaction():
        (invalid,) = conn.execute(
            "SELECT invalidated FROM ai_runs WHERE id=%s FOR UPDATE", (run,)
        ).fetchone()
        if invalid:
            conn.execute("UPDATE ai_runs SET status='failed',finished_at=now() WHERE id=%s", (run,))
            return
        dest = registry / (report["version"] + ".npz")
        if not dest.exists():
            shutil.move(path, dest)
        conn.execute(
            "UPDATE ai_runs SET status=%s,metrics=%s,version=%s,finished_at=now() WHERE id=%s",
            ("verified" if passed(report) else "failed", Jsonb(report), report["version"], run),
        )


def fail(conn, run, error):
    conn.execute(
        "UPDATE ai_runs SET status='failed',metrics=%s,finished_at=now() WHERE id=%s",
        (Jsonb({"failure": type(error).__name__}), run),
    )
