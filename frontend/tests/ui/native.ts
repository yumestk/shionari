import type { App as Native } from "../../bindings/github.com/yumestk/shionari";
import { work } from "../work";

type Reply<K extends keyof typeof Native> = Awaited<ReturnType<typeof Native[K]>>;
function request<T>(value: T | Promise<T>) {
  return Object.assign(Promise.resolve(value), { cancel() {} });
}

const preferences = { blur: 50, brightness: 70, motion: "off" };
const saved = Promise.withResolvers<void>();
const stale = Promise.withResolvers<void>();
const statuses = Promise.withResolvers<Reply<"LaunchStatuses">>();
const listeners = new Map<string, Set<() => void>>();

export const Events = {
  On(name: string, notify: () => void) {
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
  works: [work],
  sampleIds: [] as string[],
  saving: false,
  starts: 0,
  launchState: "",
  minimised: 0,
  exits: 0,
  failMinimise: false,
  failExit: false,
  failAppearance: false,
  autoHistory: false,
  holdStatuses: false,
  releaseStatuses: () => statuses.resolve([]),
  requestClose: () => listeners.get("appearance:flush")?.forEach(notify => notify()),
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

export const Window = {
  async Minimise() {
    if (catalog.failMinimise) throw Error("minimise failed");
    catalog.minimised++;
  },
};

export const App = {
  GetAppearance: () => request<Reply<"GetAppearance">>({ preferences, defaults: preferences }),
  SaveAppearance: () => request(catalog.failAppearance ? Promise.reject(Error("write failed")) : undefined),
  async FinishAppearanceClose() {
    if (catalog.failExit) throw Error("exit failed");
    catalog.exits++;
  },
  LaunchStatuses: () => request<Reply<"LaunchStatuses">>(catalog.holdStatuses ? statuses.promise :
    catalog.launchState ? [{
      workId:work.id, state:catalog.launchState, installation:"ready", detail:"", recoveryKey:"",
      recoveryRequiresRestart:false, lastPlayedAtUtcMs:null, playClockUnavailable:false,
    }] : []),
  ChooseEXE: () => request({ hints:{path:"C:/fixture.exe"}, duplicates:[] }),
  InspectEXE: (path:string) => {
    if (!path.endsWith(".exe")) throw Error("invalid", {cause:{message:"请选择单个 .exe 文件。",field:"launchPath"}});
    return request({hints:{path},duplicates:[]});
  },
  StartGame: () => { catalog.starts++; return request(undefined); },
  UpdateWork: (id:string, input:Parameters<typeof Native.UpdateWork>[1]) => {
    const index = catalog.works.findIndex(item => item.id === id);
    const result = {...catalog.works[index], ...input};
    catalog.works[index] = result;
    listeners.get("profile:changed")?.forEach(notify => notify());
    return request(result);
  },
  GetWork: (id: string) => request(catalog.works.find(item => item.id === id) ?? Promise.reject(Error("missing"))),
  GetPlayHistory: () => request<Reply<"GetPlayHistory">>({
    totalMs: 0, manualMs: 0, settledMs: 0, historicalMs: null, manual: [],
    history: catalog.autoHistory ? [{id:"1",startedAtUtcMs:1,confirmedAtUtcMs:1001,
      closedAtUtcMs:1002,endReason:"job_empty",creditedMs:1000}] : [],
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
    listeners.get("profile:changed")?.forEach(notify => notify());
    return { work: added, duplicates: [], coverWarning: "" };
  },
};

export const Call = {
  ByName: (name:string) => request(name === "main.App.CoastSamples" ? catalog.sampleIds : name === "main.App.SearchNotes" ? { "1:12": ["灯塔"] } :
    name === "main.App.GetPlayTotals" ? { "1": 3_600_000, "2": 1_800_000 } : ""),
};
