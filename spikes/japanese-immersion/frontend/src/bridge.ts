import { Call } from "@wailsio/runtime";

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

export const bridge = {
  status: () => call<Status>("Status"),
  lookup: (text: string, position: number) => call<{ candidates: Candidate[] }>("Lookup", text, position),
  annotate: (text: string) => call<Annotation[] | null>("Annotate", text),
  pickText: () => call<string>("PickText"),
  saved: () => call<Saved[]>("ListSaved"),
  remove: (key: number) => call<void>("DeleteSaved", key),
  save: (text: string, position: number, id: number, sense: number, lemma: string, reading: string) =>
    call<void>("Save", { text, position, id, sense, lemma, reading }),
  qa: (payload: string) => call<void>("RecordQA", payload),
};
