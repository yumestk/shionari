import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";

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
export type Sort = "recent" | "title";

const collator = new Intl.Collator("zh-Hans", { numeric: true, sensitivity: "base" });

function newestFirst(a: WorkSummary, b: WorkSummary) {
  if (a.createdAtUtcMs !== b.createdAtUtcMs) return b.createdAtUtcMs - a.createdAtUtcMs;
  if (a.id === b.id) return 0;
  return BigInt(a.id) < BigInt(b.id) ? 1 : -1;
}

function normalize(text: string) {
  return text.normalize("NFKC").toLowerCase();
}

export function selectWorks(works: readonly WorkSummary[], query: string, category: Category, sort: Sort) {
  const needle = normalize(query.trim());
  return works.filter((work) => {
    if (needle && !normalize(work.title).includes(needle)) return false;
    if (category === "favorite") return work.favorite;
    return category === "all" || category === work.progress;
  }).sort((a, b) => (sort === "title" ? collator.compare(a.title, b.title) : 0) || newestFirst(a, b));
}
