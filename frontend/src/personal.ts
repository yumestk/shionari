export function localDate(ms = Date.now()) {
  const date = new Date(ms);
  return [String(date.getFullYear()).padStart(4, "0"),
    String(date.getMonth() + 1).padStart(2, "0"), String(date.getDate()).padStart(2, "0")].join("-");
}

export function civilLabel(date: string) {
  const [year, month, day] = date.split("-");
  return `${Number(year)}年${month ? `${Number(month)}月` : ""}${day ? `${Number(day)}日` : ""}`;
}

export function latestManual(automatic: number | null, manual?: string | null) {
  return manual && (automatic == null || manual > localDate(automatic)) ? manual : null;
}

export function durationMinutes(hours: string, minutes: string) {
  if (hours === "" && minutes === "") return null;
  const h = Number(hours), m = Number(minutes);
  if (!Number.isSafeInteger(h) || !Number.isSafeInteger(m) || h < 0 || m < 0 || m > 59) return NaN;
  return h * 60 + m;
}

export function ratingTenths(raw: string) {
  if (raw === "") return null;
  if (!/^(?:[0-9]|10)(?:\.[0-9])?$/.test(raw)) return NaN;
  const [whole, decimal = "0"] = raw.split(".");
  return Number(whole) * 10 + Number(decimal);
}
