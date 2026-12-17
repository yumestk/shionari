import type { App as Native } from "../../bindings/github.com/yumestk/shionari";
import { work } from "../work";

type Reply<K extends keyof typeof Native> = Awaited<ReturnType<typeof Native[K]>>;
function request<T>(value: T | Promise<T>) {
  return Object.assign(Promise.resolve(value), { cancel() {} });
}

const preferences = { blur: 50, brightness: 70, motion: "off" };
const saved = Promise.withResolvers<void>();
const stale = Promise.withResolvers<void>();
const appearanceSave = Promise.withResolvers<void>();
const listeners = new Map<string, Set<(event: { data: string }) => void>>();

export const Events = {
  On(name: string, notify: (event: { data: string }) => void) {
    const callbacks = listeners.get(name) ?? new Set();
    listeners.set(name, callbacks);
    callbacks.add(notify);
    return () => callbacks.delete(notify);
  },
};

async function deliver(resolve: () => void) {
  resolve();
  await new Promise(requestAnimationFrame);
  await new Promise(requestAnimationFrame);
}

const catalog = {
  emit: (name: string, data: string) => listeners.get(name)?.forEach(notify => notify({ data })),
  savedAppearance: () => appearanceSave.resolve(),
  replies: [] as [string, boolean][],
  skipped: [] as string[],
  quits: 0,
  failSave: false,
  works: [work],
  launches: [] as Reply<"LaunchStatuses">,
  saving: false,
  holdNextRead: false,
  held: false,
  failReads: false,
  commit: () => deliver(saved.resolve),
  release: () => deliver(stale.resolve),
};
declare global {
  interface Window { catalog: typeof catalog }
}
window.catalog = catalog;

export const App = {
  GetAppDetails: () => request<Reply<"GetAppDetails">>({ dataDir: "synthetic", version: "qa", trayEnabled: true }),
  SaveAppearance: () => request(catalog.failSave ? Promise.reject(Error("save failed")) : appearanceSave.promise),
  FinishWindowSave(ticket: string, saved: boolean) {
    catalog.replies.push([ticket, saved]);
    return request(undefined);
  },
  SkipWindowSave(ticket: string) {
    catalog.skipped.push(ticket);
    return request(undefined);
  },
  RequestStopAndQuit() {
    catalog.quits++;
    return request(undefined);
  },
  GetAppearance: () => request<Reply<"GetAppearance">>({ preferences, defaults: preferences }),
  LaunchStatuses: () => request(catalog.launches),
  GetWork: (id: string) => request(catalog.works.find(item => item.id === id) ?? Promise.reject(Error("missing"))),
  GetPlayHistory: () => request<Reply<"GetPlayHistory">>({
    totalMs: 0, manualMs: 0, settledMs: 0, historicalMs: null, history: [], manual: [],
    current: null, firstPlayedAtUtcMs: null, lastPlayedAtUtcMs: null,
  }),
  GetProfile: () => request<Reply<"GetProfile">>({
    year: 2026, currentYear: 2026, today: "2026-01-01", years: [2026], workCount: catalog.works.length,
    completedCount: 0, totalMs: 0, historicalMs: 0, manualMs: 0, settledMs: 0, activeDays: 0, days: [], recent: [],
  }),
  ListWorks() {
    if (catalog.failReads) return request(Promise.reject(Error("read failed")));
    const snapshot = [...catalog.works];
    if (!catalog.holdNextRead) return request(snapshot);
    catalog.holdNextRead = false;
    catalog.held = true;
    return request(stale.promise.then(() => snapshot));
  },
  async SaveImport(input: Parameters<typeof Native.SaveImport>[0]): Promise<Reply<"SaveImport">> {
    catalog.saving = true;
    await saved.promise;
    const added = { ...work, ...input, id: "2", createdAtUtcMs: 20 };
    catalog.works.push(added);
    catalog.emit("profile:changed", "");
    return { work: added, duplicates: [], coverWarning: "" };
  },
};
