const dayMs = 86_400_000;
const minutes = 60_000;

export function heatLevel(ms: number) {
  if (ms <= 0) return 0;
  if (ms < 30 * minutes) return 1;
  if (ms < 60 * minutes) return 2;
  if (ms < 180 * minutes) return 3;
  return 4;
}

export function profileDuration(ms: number) {
  if (ms > 0 && ms < 1000) return "不足 1 秒";
  const seconds = Math.floor(ms / 1000);
  return [
    seconds >= 3600 ? `${Math.floor(seconds / 3600)} 小时` : "",
    seconds >= 60 ? `${Math.floor(seconds / 60) % 60} 分` : "",
    seconds % 60 || seconds < 60 ? `${seconds % 60} 秒` : "",
  ].filter(Boolean).join(" ");
}

// These UTC dates model calendar labels only. All time-zone bucketing comes from Go.
export function profileCalendar(year: number) {
  const first = new Date(0);
  first.setUTCFullYear(year, 0, 1);
  const next = new Date(first);
  next.setUTCFullYear(year + 1);
  const offset = (first.getUTCDay() + 6) % 7;
  const count = (next.getTime() - first.getTime()) / dayMs;
  const dates = Array.from({ length: count }, (_, i) => {
    const date = new Date(first.getTime() + i * dayMs);
    return { key: date.toISOString().split("T")[0], monthStart: date.getUTCDate() === 1 ? date.getUTCMonth() + 1 : 0 };
  });
  return { dates, offset, weeks: Math.ceil((offset + count) / 7) };
}

export function moveCalendarDay(index: number, days: number, offset: number, key: string, control: boolean) {
  const weekday = (index + offset) % 7;
  if (key === "Home") return control ? 0 : index % 7;
  if (key === "End") return control ? days - 1 : index + Math.floor((days - 1 - index) / 7) * 7;
  const next = key === "ArrowLeft" ? index - 7 : key === "ArrowRight" ? index + 7
    : key === "ArrowUp" && weekday > 0 ? index - 1 : key === "ArrowDown" && weekday < 6 ? index + 1 : index;
  return next >= 0 && next < days ? next : index;
}
