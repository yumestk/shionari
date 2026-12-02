import { recentPlayLabel } from "./playDisplay";

const dates = new Intl.DateTimeFormat("zh-Hans", { dateStyle: "medium", timeStyle: "medium" });
type Duration = { hours: number; minutes: number; seconds: number };
const { DurationFormat } = Intl as typeof Intl & {
  DurationFormat?: new (locale: string, options: { style: "long" }) => { format(duration: Duration): string };
};
const durationFormatter = DurationFormat ? new DurationFormat("zh-Hans", { style: "long" }) : undefined;
const secondsFormatter = new Intl.NumberFormat("zh-Hans", { style: "unit", unit: "second" });

export function duration(ms: number) {
  if (ms > 0 && ms < 1000) return "不足 1 秒";
  const seconds = Math.floor(ms / 1000);
  return durationFormatter?.format({
    hours: Math.floor(seconds / 3600), minutes: Math.floor(seconds / 60) % 60, seconds: seconds % 60,
  }) || secondsFormatter.format(seconds);
}

export function playDate(ms: number) {
  return <time dateTime={new Date(ms).toISOString()}>{dates.format(ms)}</time>;
}

export function recentPlayDate(ms: number, timeZone?: string) {
  return <time dateTime={new Date(ms).toISOString()}>{recentPlayLabel(ms, Date.now(), timeZone)}</time>;
}
