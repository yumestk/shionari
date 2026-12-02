export function summaryDuration(ms: number) {
  if (ms <= 0) return "0 分钟";
  if (ms < 60_000) return "不足 1 分钟";
  const minutes = Math.floor(ms / 60_000);
  const hours = Math.floor(minutes / 60);
  const remainder = minutes % 60;
  return [hours ? `${hours} 小时` : "", remainder ? `${remainder} 分钟` : ""].filter(Boolean).join(" ");
}

export function recentPlayLabel(ms: number, now = Date.now(), timeZone?: string) {
  const formatter = new Intl.DateTimeFormat("zh-Hans", {
    year: "numeric", month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit",
    hourCycle: "h23", timeZone,
  });
  const parts = (value: number) => Object.fromEntries(formatter.formatToParts(value).map(({ type, value }) => [type, value]));
  const played = parts(ms);
  const today = parts(now);
  // Compare civil dates in the display zone, including 23/25-hour days.
  const civilDay = ({ year, month, day }: Record<string, string>) => {
    const date = new Date(0);
    date.setUTCFullYear(Number(year), Number(month) - 1, Number(day));
    return date.getTime();
  };
  const clock = `${played.hour}:${played.minute}`;
  if (played.year !== today.year) return `${played.year}年${played.month}月${played.day}日 ${clock}`;
  const gap = civilDay(today) - civilDay(played);
  if (gap === 0) return `今天 ${clock}`;
  if (gap === 86_400_000) return `昨天 ${clock}`;
  return `${played.month}月${played.day}日 ${clock}`;
}
