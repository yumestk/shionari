#!/usr/bin/env python3
"""Convert the spike's fixed English index to an unbundled test-only Yomitan dictionary."""
import json
import sqlite3
import sys
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


def rules(pos):
    for tag in pos:
        if tag.startswith("v5"):
            yield "v5"
        elif tag.startswith("v1"):
            yield "v1"
        elif tag.startswith("vs"):
            yield "vs"
        elif tag == "vk":
            yield "vk"
        elif tag in {"vz", "adj-i", "adj-ix"}:
            yield "adj-i" if tag == "adj-ix" else tag


def records(db):
    for (data,) in db.execute("SELECT payload FROM entry ORDER BY id"):
        entry = json.loads(data)
        spellings = entry["Spellings"] or []
        for reading in entry["Readings"] or []:
            words = [""] if reading["NoKanji"] is not None or not spellings else [
                spelling["Text"] for spelling in spellings
                if not reading["Restrict"] or spelling["Text"] in reading["Restrict"]
            ]
            for word in words:
                for sense in entry["Senses"] or []:
                    if sense["Spellings"] and word not in sense["Spellings"]:
                        continue
                    kana = reading["Text"]
                    if sense["Readings"] and kana not in sense["Readings"]:
                        continue
                    gloss = [g["Text"] for g in sense["Gloss"] or []]
                    if gloss:
                        yield [word or kana, kana if word else "", "",
                               " ".join(sorted(set(rules(sense["POS"] or [])))),
                               0, gloss, entry["ID"], ""]


with sqlite3.connect(Path(sys.argv[1]).absolute().as_uri() + "?mode=ro&immutable=1", uri=True) as db:
    with ZipFile(sys.argv[2], "w", compression=ZIP_DEFLATED) as archive:
        archive.writestr("index.json", json.dumps({
            "title": "JMdict spike fixture", "format": 3, "revision": "2026-12-12",
            "sequenced": True, "author": "Electronic Dictionary Research and Development Group",
            "description": "Test conversion of JMdict. CC BY-SA 4.0. https://www.edrdg.org/edrdg/licence.html",
        }))
        batch = []
        bank = 1
        for row in records(db):
            batch.append(row)
            if len(batch) == 10000:
                archive.writestr(f"term_bank_{bank}.json", json.dumps(batch, ensure_ascii=False))
                bank += 1
                batch = []
        if batch:
            archive.writestr(f"term_bank_{bank}.json", json.dumps(batch, ensure_ascii=False))
