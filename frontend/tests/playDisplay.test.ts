import assert from "node:assert/strict";
import test from "node:test";
import { recentPlayLabel, summaryDuration } from "../src/playDisplay.ts";

test("summary time omits seconds and keeps positive sub-minute values visible", () => {
  assert.equal(summaryDuration(0), "0 分钟");
  assert.equal(summaryDuration(1), "不足 1 分钟");
  assert.equal(summaryDuration(59999), "不足 1 分钟");
  assert.equal(summaryDuration(60_000), "1 分钟");
  assert.equal(summaryDuration(9_811_000), "2 小时 43 分钟");
});

test("recent play formats the local date across midnight, DST and the year boundary", () => {
  const label = (played: string, now: string, zone = "Asia/Shanghai") => recentPlayLabel(Date.parse(played), Date.parse(now), zone);
  assert.equal(label("2026-12-03T12:01Z", "2026-12-03T13:00Z"), "今天 20:01");
  assert.equal(label("2026-12-02T12:01Z", "2026-12-02T16:00Z"), "昨天 20:01");
  assert.equal(label("2026-11-28T11:42Z", "2026-12-03T13:00Z"), "11月28日 19:42");
  assert.equal(label("2025-12-31T12:01Z", "2025-12-31T16:00Z"), "2025年12月31日 20:01");
  assert.equal(label("2024-11-03T04:30Z", "2024-11-04T06:00Z", "America/New_York"), "昨天 00:30");
});
