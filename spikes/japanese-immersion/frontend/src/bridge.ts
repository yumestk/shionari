import { Call, Events } from "@wailsio/runtime";

export type Token = { session: number; generation: number };
export type LineRef = Token & { seq: number };
export type Line = LineRef & { text: string; receivedUs: number; committedUs: number };
export type Counts = Record<"received" | "committed" | "duplicate" | "rejected" | "dropped" | "evicted" | "merged" | "peak" | "attempts" | "connections", number>;
export type Snapshot = Token & {
  revision: number; work: string; kind: string; status: string; gap: boolean;
  counts: Counts; lines: Line[]; queued: number; bytes: number;
};
export type Configuration = { work: string; kind: string; url: string; intervalMs?: number; replay?: string[] };
export type Range = { start: number; end: number };
export type Meaning = { index: number; gloss: string[]; pos: string[] | null; notes: string[] | null };
export type Variant = { lemma: string; reading: string; pos: string[] | null; senses: Meaning[] };
export type Candidate = Range & Variant & {
  id: number; surface: string; variants?: Variant[]; reasons: string[]; score: number;
};
export type Annotation = Range & { reading: string };
export type Status = { ready: boolean; message: string; entries: number };
export type Saved = {
  key: number; id: number; surface: string; lemma: string; reading: string;
  gloss: string; text: string; position: number; sense: number; at: string;
};
function call<T>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName("main.Reader." + method, ...args).then(value => value as T);
}

function reference(line?: LineRef) {
  return line ? {session:line.session,generation:line.generation,seq:line.seq} : null;
}

export const bridge = {
  snapshot: () => call<Snapshot>("ReadingSnapshot"),
  readingChanged: (notice: (revision: number) => void) => Events.On("reading:changed", event => notice(Number(event.data))),
  start: (config: Configuration) => call<Snapshot>("StartReading", config),
  stop: () => call<Snapshot>("StopReading"),
  paste: (work: string, text: string) => call<Snapshot>("PasteReading", work, text),
  closeQAWindow: () => call<void>("QAWindowClose"),
  appendQA: (kind: string, payload: string) => call<void>("QAAppend",kind,payload),
  commitTimings: () => call<void>("QACommitTimings"),
  stats: () => call<Record<string, number>>("QAStats"),
  status: () => call<Status>("Status"),
  lookup: (text: string, position: number, ref?: LineRef) => call<{ candidates: Candidate[] }>("Lookup", text, position, reference(ref)),
  annotate: (text: string) => call<Annotation[] | null>("Annotate", text),
  pickText: () => call<string>("PickText"),
  saved: () => call<Saved[]>("ListSaved"),
  remove: (key: number) => call<void>("DeleteSaved", key),
  save: (text: string, position: number, id: number, sense: number, lemma: string, reading: string, ref?: LineRef) =>
    call<void>("Save", { text, position, id, sense, lemma, reading, ref:reference(ref) }),
  qa: (payload: string) => call<void>("RecordQA", payload),
};
