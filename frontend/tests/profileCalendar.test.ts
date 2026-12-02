import assert from "node:assert/strict";
import test from "node:test";
import { heatLevel, moveCalendarDay, profileCalendar, profileDuration } from "../src/profileCalendar.ts";

test("heat levels are fixed at the specified millisecond boundaries", () => {
  const min = 60_000;
  const values = [0, 1, 30 * min - 1, 30 * min, 60 * min - 1, 60 * min, 180 * min - 1, 180 * min, 365 * 24 * 60 * min];
  assert.deepEqual(values.map(heatLevel), [0, 1, 1, 2, 2, 3, 3, 4, 4]);
  assert.equal(profileDuration(1), "不足 1 秒");
  assert.equal(profileDuration(0), "0 秒");
  assert.equal(profileDuration(3660000), "1 小时 1 分");
});

test("Monday-first calendar covers every day and positions each month from its actual dates", () => {
  const leap = profileCalendar(2024);
  assert.equal(leap.offset, 0);
  assert.equal(leap.dates.length, 366);
  assert.equal(leap.dates[59].key, "2024-02-29");
  assert.equal(leap.dates.at(-1)?.key, "2024-12-31");
  assert.deepEqual(leap.dates.filter((day) => day.monthStart).map((day) => day.key),
    Array.from({ length: 12 }, (_, i) => `2024-${String(i + 1).padStart(2, "0")}-01`));
  const regular = profileCalendar(2026);
  assert.equal(regular.dates.length, 365);
  assert.equal(regular.offset, 3);
  assert.equal(regular.weeks, 53);
  assert.equal(profileCalendar(2012).weeks, 54);
});

test("keyboard moves along columns and rows without entering year padding", () => {
  const { dates, offset } = profileCalendar(2026);
  const move = (index: number, key: string, ctrl = false) => moveCalendarDay(index, dates.length, offset, key, ctrl);
  assert.equal(dates[move(0, "ArrowRight")].key, "2026-01-08");
  assert.equal(dates[move(0, "ArrowDown")].key, "2026-01-02");
  assert.equal(move(0, "ArrowUp"), 0);
  assert.equal(move(0, "ArrowLeft"), 0);
  assert.equal(move(4, "ArrowUp"), 4);
  assert.equal(move(16, "Home"), 2);
  assert.equal(move(16, "End"), 359);
  assert.equal(move(16, "Home", true), 0);
  assert.equal(move(16, "End", true), 364);
});
