import assert from "node:assert/strict";
import test from "node:test";
import { recentWorks, selectWorks } from "../src/catalog.ts";
import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library/models.ts";
import { work as common } from "./work.ts";

const works: WorkSummary[] = [
  { ...common, id: "9007199254740992", title: "Alpha 10", synopsis: "other", progress: "playing", favorite: false },
  { ...common, id: "9007199254740993", title: "Ａlpha 2", progress: "unplayed", favorite: true },
  { ...common, id: "3", title: "潮鳴り", progress: "completed", favorite: false, createdAtUtcMs: 13 },
  { ...common, id: "4", title: "同じ海", progress: "on_hold", favorite: true, createdAtUtcMs: 11 },
];

const titles = (items: WorkSummary[]) => items.map(({ title }) => title);

test("filters by progress or independent favorite, combines normalized title search", () => {
  assert.deepEqual(titles(selectWorks(works, "", "playing", "recent")), ["Alpha 10"]);
  assert.deepEqual(titles(selectWorks(works, "", "unplayed", "recent")), ["Ａlpha 2"]);
  assert.deepEqual(titles(selectWorks(works, "", "completed", "recent")), ["潮鳴り"]);
  assert.deepEqual(titles(selectWorks(works, "", "favorite", "recent")), ["Ａlpha 2", "同じ海"]);
  assert.deepEqual(titles(selectWorks(works, "  ALPHA ", "favorite", "recent")), ["Ａlpha 2"]);
  assert.deepEqual(titles(selectWorks(works, "潮鳴", "all", "title")), ["潮鳴り"]);
  assert.deepEqual(titles(selectWorks(works, "other", "all", "recent")), []);
});

test("stable recent order uses exact string IDs and name order uses numeric collation", () => {
  assert.deepEqual(titles(selectWorks(works, "", "all", "recent")), ["潮鳴り", "Ａlpha 2", "Alpha 10", "同じ海"]);
  assert.deepEqual(titles(selectWorks(works, "alpha", "all", "title")), ["Ａlpha 2", "Alpha 10"]);
  assert.equal(works[0].title, "Alpha 10");
});

test("recent play uses settled history and stable ties for unplayed works", () => {
  const values = works.map((work, i) => ({ ...work, lastPlayedAtUtcMs: i < 2 ? 1700 : null }));
  assert.deepEqual(selectWorks(values, "", "all", "played").map((work) => work.id),
    [works[1].id, works[0].id, works[2].id, works[3].id]);
});

test("homepage uses played works first, fills with newest works, deduplicates IDs and caps at ten", () => {
  const seed = works[0];
  const added = Array.from({ length: 12 }, (_, i) => ({
    ...seed, id: String(i + 1), createdAtUtcMs: i + 1, lastPlayedAtUtcMs: null,
  }));
  const played = [
    { ...added[0], lastPlayedAtUtcMs: 501 },
    { ...added[1], lastPlayedAtUtcMs: 500 },
    { ...added[0], lastPlayedAtUtcMs: 499 },
  ];
  assert.deepEqual(recentWorks([...added, ...played]).map((work) => work.id),
    ["1", "2", "12", "11", "10", "9", "8", "7", "6", "5"]);
  assert.equal(recentWorks(added)[0].id, "12");
  assert.deepEqual(recentWorks([]), []);
});

test("Home and library compare manual days with the local date of automatic play", (t) => {
  const previous = process.env.TZ;
  t.after(() => {
    if (previous === undefined) delete process.env.TZ;
    else process.env.TZ = previous;
  });
  const items = [
    { ...common, id: "1", lastPlayedAtUtcMs: Date.parse("2026-12-31T18:00Z") },
    { ...common, id: "2", lastManualDate: "2027-01-01" },
    { ...common, id: "3", lastPlayedAtUtcMs: Date.parse("2026-12-31T23:00Z") },
  ];
  for (const [zone, expected] of [
    ["Asia/Shanghai", ["3", "1", "2"]],
    ["America/New_York", ["2", "3", "1"]],
  ] as const) {
    process.env.TZ = zone;
    assert.deepEqual(recentWorks(items).map(item => item.id), expected, zone);
    assert.deepEqual(selectWorks(items, "", "all", "played").map(item => item.id), expected, zone);
  }
});
