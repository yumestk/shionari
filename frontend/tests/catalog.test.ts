import assert from "node:assert/strict";
import test from "node:test";
import { selectWorks } from "../src/catalog.ts";
import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library/models.ts";

const common = { launchPath: null, synopsis: "other", coverRef: null, vndb: null, createdAtUtcMs: 12, lastPlayedAtUtcMs: null };
const works: WorkSummary[] = [
  { ...common, id: "9007199254740992", title: "Alpha 10", progress: "playing", favorite: false },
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
