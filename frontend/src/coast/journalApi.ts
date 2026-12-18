import { Call } from "@wailsio/runtime";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";

export async function readNote(work: WorkSummary): Promise<string> {
  return Call.ByName("main.App.ReadNote", work.id, work.createdAtUtcMs);
}

export async function saveNote(work: WorkSummary, expected: string, note: string): Promise<void> {
  await Call.ByName("main.App.SaveNote", work.id, work.createdAtUtcMs, expected, note);
}

export async function setProgress(id: string, progress: string): Promise<WorkSummary> {
  return Call.ByName("main.App.SetProgress", id, progress);
}
