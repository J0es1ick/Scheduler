import argparse
import json
import os
import tempfile
import time
from pathlib import Path

import psycopg

from ai.automation.jobs import claim, fail, finish, try_lock_worker
from ai.automation.registry import publish, register_initial_model
from ai.release import acceptance
from ai.training.metadata import corpus_digest
from ai.training.pipeline import run_pipeline


def tick(conn, registry):
    previous = publish(conn, registry)
    job = claim(conn)
    if not job:
        return
    run, rows = job
    started = time.monotonic()
    try:
        with tempfile.TemporaryDirectory(dir=registry) as folder:
            root = Path(folder)
            path = run_pipeline(root, rows)
            report = acceptance(path, previous)
            summary = json.loads(path.with_name("report.json").read_text(encoding="utf-8"))
            report.update(
                recipe=summary["recipe"],
                seconds=round(time.monotonic() - started, 2),
                examples=len(rows),
                corpus=corpus_digest(),
                train_peak_bytes=max(
                    json.loads(p.read_text(encoding="utf-8")).get("peak_memory_bytes") or 0
                    for p in root.glob("*/report.json")
                ),
            )
            finish(conn, run, registry, path, report)
    except Exception as error:
        fail(conn, run, error)
        print("training failed:", type(error).__name__, flush=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--registry", type=Path, required=True)
    parser.add_argument("--once", action="store_true")
    args = parser.parse_args()
    args.registry.mkdir(parents=True, exist_ok=True)
    dsn = os.getenv("SCHEDULER_AI_TRAIN_DATABASE_URL", "")
    if not dsn and not all(os.getenv(key) for key in ("PGHOST", "PGUSER", "PGDATABASE", "PGPASSWORD")):
        parser.error("provide a training database")
    if not os.getenv("TEST_DATABASE_URL") or dsn == os.getenv("TEST_DATABASE_URL"):
        parser.error("use an isolated test database")
    with psycopg.connect(dsn, autocommit=True) as conn:
        if not try_lock_worker(conn):
            return
        register_initial_model(conn, args.registry)
        while True:
            tick(conn, args.registry)
            if args.once:
                return
            time.sleep(15)


if __name__ == "__main__":
    main()
