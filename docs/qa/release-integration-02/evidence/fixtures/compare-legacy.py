import hashlib
import json
import pathlib
import sqlite3
import sys

root = pathlib.Path.cwd()
source, target = (root / arg for arg in sys.argv[1:3])
if (target / ".shionari-active").exists():
    target = target / ".shionari-libraries" / (target / ".shionari-active").read_text().strip()


def connect(folder):
    return sqlite3.connect((folder / "shionari.sqlite").as_uri() + "?mode=ro", uri=True)


def fingerprint(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


with connect(source) as old, connect(target) as new:
    old_version = old.execute("PRAGMA user_version").fetchone()[0]
    assert new.execute("PRAGMA user_version").fetchone() == (8,)
    assert new.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
    assert not new.execute("PRAGMA foreign_key_check").fetchall()
    counts = {}
    for table, order in dict(works="id", launch_configs="work_id", play_sessions="id",
                             play_spans="session_id, sequence", appearance_preferences="id").items():
        cols = [row[1] for row in old.execute(f"PRAGMA table_info({table})")]
        # Stable tuple order regardless of legacy schema column counts.
        query = f"SELECT {', '.join(cols)} FROM {table} ORDER BY {order}"
        rows = old.execute(query).fetchall()
        assert rows == new.execute(query).fetchall(), table
        counts[table] = len(rows)
    personal = new.execute("SELECT personal_rating, completed_date, historical_play_ms FROM works ORDER BY id").fetchall()
    manual = new.execute("SELECT work_id, played_date, credited_ms FROM manual_play_records ORDER BY id").fetchall()
    if old_version == 7:
        assert personal == [(None, None, None), (None, None, None)]
        assert manual == []
    else:
        assert personal == [(0, "2024-02", 5400000), (None, None, None)]
        assert manual == [(2, "2026-07-07", 9000000)]
    assert new.execute("SELECT sum(credited_ms) FROM play_spans").fetchone() == (3600000,)
    refs = new.execute("SELECT cover_ref,background_ref FROM works WHERE id=1").fetchone()
    for ref in refs:
        assert fingerprint(source / ref) == fingerprint(target / ref)
    print(json.dumps(dict(source=sys.argv[1], target=sys.argv[2], from_schema=old_version,to_schema=8,
        row_counts=counts, personal=personal, manual=manual, automatic_ms=3600000,
        resources={ref:fingerprint(target/ref) for ref in refs}, integrity="ok", foreign_keys=0),ensure_ascii=False))
