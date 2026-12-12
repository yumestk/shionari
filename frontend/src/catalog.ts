import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";

import { localDate } from "./personal.ts";

export const progressLabels = {
  unplayed: "未游玩",
  playing: "游玩中",
  completed: "已通关",
  on_hold: "已搁置",
};

export const categories = [
  ["all", "全部"],
  ["playing", progressLabels.playing],
  ["unplayed", progressLabels.unplayed],
  ["completed", progressLabels.completed],
  ["favorite", "收藏"],
] as const;

export type Category = (typeof categories)[number][0];
export type Sort = "recent" | "title" | "played" | "rating";

const collator = new Intl.Collator("zh-Hans", { numeric: true, sensitivity: "base" });

function newestFirst(a: WorkSummary, b: WorkSummary) {
  if (a.createdAtUtcMs !== b.createdAtUtcMs) return b.createdAtUtcMs - a.createdAtUtcMs;
  if (a.id === b.id) return 0;
  return BigInt(a.id) < BigInt(b.id) ? 1 : -1;
}

function normalize(text: string) {
  return text.normalize("NFKC").toLowerCase();
}

function playKey(work: WorkSummary) {
  const at = work.lastPlayedAtUtcMs;
  const automatic = at == null ? "" : localDate(at);
  const date = work.lastManualDate;
  const manual = date && (at == null || date > automatic) ? date : null;
  return { work, date: manual ?? automatic, manual: manual !== null, at: at ?? 0 };
}

function sortByPlay(works: WorkSummary[]) {
  return works.map(playKey).sort((a, b) => {
    if (a.date !== b.date) return a.date < b.date ? 1 : -1;
    const order = a.manual || b.manual ? Number(a.manual) - Number(b.manual) : b.at - a.at;
    return order || newestFirst(a.work, b.work);
  }).map(({ work }) => work);
}

export function selectWorks(works: readonly WorkSummary[], query: string, category: Category, sort: Sort) {
  const needle = normalize(query.trim());
  const filtered = works.filter((work) => {
    if (needle && !normalize(work.title).includes(needle)) return false;
    if (category === "favorite") return work.favorite;
    return category === "all" || category === work.progress;
  });
  if (sort === "played") return sortByPlay(filtered);
  return filtered.sort((a, b) => {
    const order = sort === "title" ? collator.compare(a.title, b.title)
      : sort === "rating" ? (b.personalRating ?? -1) - (a.personalRating ?? -1) : 0;
    return order || newestFirst(a, b);
  });
}

export function recentWorks(works: readonly WorkSummary[]) {
  const ranked = selectWorks(works, "", "all", "played");
  const seen = new Set<string>();
  return ranked.filter((work) => {
    if (seen.has(work.id)) return false;
    seen.add(work.id);
    return true;
  }).slice(0, 10);
}
