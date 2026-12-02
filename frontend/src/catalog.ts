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
export type Sort = "recent" | "title" | "played";

const collator = new Intl.Collator("zh-Hans", { numeric: true, sensitivity: "base" });

function newestFirst(a: WorkSummary, b: WorkSummary) {
  if (a.createdAtUtcMs !== b.createdAtUtcMs) return b.createdAtUtcMs - a.createdAtUtcMs;
  if (a.id === b.id) return 0;
  return BigInt(a.id) < BigInt(b.id) ? 1 : -1;
}

function normalize(text: string) {
  return text.normalize("NFKC").toLowerCase();
}

function playedFirst(a: WorkSummary, b: WorkSummary) {
  const first = a.lastPlayedAtUtcMs;
  const second = b.lastPlayedAtUtcMs;
  if (first == null) return second == null ? 0 : 1;
  if (second == null) return -1;
  return second - first;
}

export function selectWorks(works: readonly WorkSummary[], query: string, category: Category, sort: Sort) {
  const needle = normalize(query.trim());
  return works.filter((work) => {
    if (needle && !normalize(work.title).includes(needle)) return false;
    if (category === "favorite") return work.favorite;
    return category === "all" || category === work.progress;
  }).sort((a, b) => {
    const order = sort === "title" ? collator.compare(a.title, b.title) : sort === "played" ? playedFirst(a, b) : 0;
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
