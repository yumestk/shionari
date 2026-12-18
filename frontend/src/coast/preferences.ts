export const preferenceKey = "shionari.coast.1";
type Mode = "moon" | "surf";
export type Scene = Mode | "library" | "memories";
export const defaults = { amber:false, showSamples:false, mode:"surf" as Mode, sound:false, ambient:false, level:45, foam:33 };
export function preferences() {
  try {
    const value = JSON.parse(localStorage.getItem(preferenceKey) || "{}");
    const volume = (n: unknown, fallback: number) => typeof n === "number" && n >= 0 && n <= 100 ? n : fallback;
    return { amber:value.amber === true, showSamples:value.showSamples === true, mode:value.mode === "moon" ? "moon" as const : "surf" as const,
      sound:value.sound === true, ambient:value.ambient === true,
      level:volume(value.level,45), foam:volume(value.foam,33) };
  } catch { return defaults; }
}
