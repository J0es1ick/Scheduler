import hashlib
import json
import re
import shutil

from psycopg.types.json import Jsonb

from ai.release import passed
from ai.runtime import Model


def register_initial_model(conn, registry):
    manifest = registry / "model.json"
    if not manifest.exists() or conn.execute("SELECT 1 FROM ai_runs LIMIT 1").fetchone():
        return
    source = registry / "model.npz"
    data = json.loads(manifest.read_text(encoding="utf-8"))
    report = data["metrics"]
    with source.open("rb") as stream:
        checksum = hashlib.file_digest(stream, "sha256").hexdigest()
    if checksum != data["sha256"] or not passed(report):
        raise ValueError("invalid initial model manifest")
    version = Model.load(source).version
    if version != report["version"]:
        raise ValueError("model version mismatch")
    target = registry / (version + ".npz")
    if not target.exists():
        temp = registry / "initial.tmp"
        shutil.copyfile(source, temp)
        temp.replace(target)
    elif Model.load(target).version != version:
        raise ValueError("invalid model in registry")
    conn.execute(
        """
        INSERT INTO ai_runs(reason,status,version,metrics,active,finished_at,published_at)
        SELECT 'initial','verified',%s,%s,true,now(),now()
        WHERE NOT EXISTS (SELECT 1 FROM ai_runs)
        ON CONFLICT DO NOTHING
        """,
        (version, Jsonb(report)),
    )


def publish(conn, registry):
    row = conn.execute("SELECT version FROM ai_runs WHERE active").fetchone()
    if not row:
        return None
    version = row[0]
    if not version or not re.fullmatch("[0-9a-f]{64}", version):
        return None
    target = registry / (version + ".npz")
    if target.is_file():
        marker = registry / "active"
        if not marker.exists() or marker.read_text(encoding="ascii") != version:
            if Model.load(target).version != version:
                return None
            temp = registry / "active.tmp"
            temp.write_text(version, encoding="ascii")
            temp.replace(marker)
        return target
    return None
