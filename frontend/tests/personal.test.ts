import assert from "node:assert/strict";
import test from "node:test";
import { selectWorks } from "../src/catalog.ts";
import { work } from "./work.ts";
import { civilLabel, durationMinutes, latestManual, localDate, ratingTenths } from "../src/personal.ts";

test("optional ratings preserve zero and require at most a tenth", () => {
  assert.equal(ratingTenths(""), null);
  assert.equal(ratingTenths("0.0"), 0);
  assert.equal(ratingTenths("8.3"), 83);
  assert.equal(ratingTenths("10.0"), 100);
  assert.ok(Number.isNaN(ratingTenths("8.37")));
  assert.ok(Number.isNaN(ratingTenths("-1")));
});

test("civil precision and duration input preserve unknown values", () => {
  assert.equal(civilLabel("2025"), "2025年");
  assert.equal(civilLabel("2025-08"), "2025年8月");
  assert.equal(civilLabel("2024-02-29"), "2024年2月29日");
  assert.equal(durationMinutes("", ""), null);
  assert.equal(durationMinutes("40", "5"), 2405);
  assert.ok(Number.isNaN(durationMinutes("1", "60")));
});

test("rating order keeps zero ahead of unrated and ties stable", () => {
  const works = [
    { ...work, id: "1", personalRating: null, createdAtUtcMs: 5 },
    { ...work, id: "2", personalRating: 0, createdAtUtcMs: 1 },
    { ...work, id: "3", personalRating: 83, createdAtUtcMs: 1 },
    { ...work, id: "4", personalRating: 83, createdAtUtcMs: 2 },
  ];
  assert.deepEqual(selectWorks(works, "", "all", "rating").map(work => work.id), ["4", "3", "2", "1"]);
});

test("recent order honors manual dates and gives same-day automatic time priority", () => {
  const stamp = new Date(2025, 7, 16, 20, 30).getTime();
  assert.equal(localDate(stamp), "2025-08-16");
  assert.equal(latestManual(stamp, "2025-08-16"), null);
  const works = [
    { ...work, id: "1", lastManualDate: "2025-08-16", lastPlayedAtUtcMs: null, createdAtUtcMs: 5 },
    { ...work, id: "2", lastManualDate: null, lastPlayedAtUtcMs: stamp, createdAtUtcMs: 1 },
    { ...work, id: "3", lastManualDate: "2025-08-17", lastPlayedAtUtcMs: null, createdAtUtcMs: 1 },
    { ...work, id: "4", lastManualDate: null, lastPlayedAtUtcMs: null, historicalMs: 3600000, createdAtUtcMs: 9 },
  ];
  assert.deepEqual(selectWorks(works, "", "all", "played").map(work => work.id), ["3", "2", "1", "4"]);
});
