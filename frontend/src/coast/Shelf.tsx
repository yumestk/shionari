import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { progressLabels, selectWorks, type Sort } from "../catalog";
import { Call } from "@wailsio/runtime";
import { summaryDuration } from "../playDisplay";
import { Artwork } from "./Artwork";
import "./shelf.css";

interface ShelfProps {
  works: WorkSummary[];
  selected?: string;
  open: (work: WorkSummary) => void;
  focusSearch: number;
  reading: boolean;
  amber: boolean;
  still: boolean;
}

const progress = { all: "全部", ...progressLabels };
type Order = Sort | "total";
const orders: Record<Order, string> = {
  recent: "最近添加", played: "最近游玩", rating: "个人评分", title: "作品名称", total: "累计时长",
};
const normalize = (text: string) => text.normalize("NFKC").toLowerCase().trim();

function searchText({ title, vndb }: WorkSummary) {
  return normalize([title, vndb?.id, vndb?.originalTitle, vndb?.developers?.join(" "),
    vndb?.aliases?.join(" "), vndb?.released].join(" "));
}

function useShelfWindow(count: number, amber: boolean, compact: boolean) {
  const pane = useRef<HTMLDivElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const [layout, setLayout] = useState({ columns: 1, stride: 1, visible: 0 });
  const [row, setRow] = useState(0);
  const offset = useRef(0);
  const current = useRef(layout);

  useLayoutEffect(() => {
    const host = pane.current!;
    const measure = () => {
      if (!host.clientWidth) return;
      const css = getComputedStyle(grid.current!);
      const widths = css.gridTemplateColumns.split(" ");
      const columns = widths.length;
      const stride = parseFloat(widths[0]) * 1.5 + parseFloat(css.getPropertyValue("--shelf-caption")) + parseFloat(css.rowGap);
      if (!Number.isFinite(stride)) return;
      const visible = Math.ceil(host.clientHeight / stride);
      const old = current.current;
      if (old.columns === columns && old.stride === stride && old.visible === visible) return;
      const top = offset.current / old.stride;
      const anchor = Math.floor(top) * old.columns;
      offset.current = (Math.floor(anchor / columns) + top % 1) * stride;
      current.current = { columns, stride, visible };
      setRow(Math.floor(offset.current / stride));
      setLayout(current.current);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(host);
    return () => observer.disconnect();
  }, [amber, compact]);

  useLayoutEffect(() => {
    const host = pane.current!;
    host.scrollTop = offset.current;
    offset.current = host.scrollTop;
    setRow(Math.floor(offset.current / layout.stride));
  }, [layout, count]);

  function scroll(top: number) {
    const host = pane.current!;
    if (host.scrollTop !== top) host.scrollTop = top;
    offset.current = host.scrollTop;
    setRow(Math.floor(offset.current / layout.stride));
  }

  const { columns, stride, visible } = layout;
  const start = Math.max(0, row - 2) * columns;
  const end = Math.min(count, (row + visible + 3) * columns);
  return { pane, grid, layout, scroll, start, end, height: Math.ceil(count / columns) * stride };
}

type Matches = Record<string, string[]>;
function useNoteMatches(query: string, reading: boolean) {
  const [result, setResult] = useState<{ query:string; matches?:Matches; failed?:boolean }>();
  useEffect(() => {
    if (!query || reading) return;
    let active = true;
    const timer = setTimeout(() => {
      void Call.ByName("main.App.SearchNotes", query).then((matches:Matches) => {
        if (active) setResult({query, matches});
      }, () => { if (active) setResult({query, failed:true}); });
    }, 135);
    return () => { active = false; clearTimeout(timer); };
  }, [query, reading]);
  return result?.query === query ? result : undefined;
}

export function Shelf({ works, selected, open, focusSearch, reading, amber, still }: ShelfProps) {
  const search = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("all");
  const [liked, setLiked] = useState(false);
  const [sort, setSort] = useState<Order>("recent");
  const [totals, setTotals] = useState<Record<string,number>>();
  const [unavailable, setUnavailable] = useState(false);
  useEffect(() => {
    if (sort !== "total") { setUnavailable(false); return; }
    let active = true;
    void Call.ByName("main.App.GetPlayTotals").then((values:Record<string,number>) => {
      if (active) { setTotals(values); setUnavailable(false); }
    }, () => { if (active) { setUnavailable(true); setTotals(undefined); } });
    return () => { active = false; };
  }, [sort, works]);
  const needle = normalize(query);
  const notes = useNoteMatches(needle, reading);
  const [compact, setCompact] = useState(false);
  const [cursor, setCursor] = useState<string>();
  const focusTarget = useRef<number>();
  const sorted = useMemo(() => {
    const list = selectWorks(works, "", "all", sort === "total" ? "recent" : sort);
    if (sort === "total" && totals) list.sort((a,b) => (totals[b.id] ?? 0) - (totals[a.id] ?? 0));
    return list;
  }, [works, sort, totals]);
  const index = useMemo(() => new Map(works.map(work => [work.id, searchText(work)])), [works]);
  const results = useMemo(() => {
    const terms = needle.split(/\s+/);
    return sorted.filter(work => (!liked || work.favorite) && (filter === "all" || filter === work.progress)
      && terms.every(term => index.get(work.id)!.includes(term) ||
        notes?.matches?.[work.id + ":" + work.createdAtUtcMs]?.includes(term)));
  }, [sorted, needle, filter, liked, index, notes]);

  const { pane, grid, layout, scroll, start, end, height } = useShelfWindow(results.length, amber, compact);
  const { columns, stride, visible } = layout;
  const active = useMemo(() => results.findIndex(work => work.id === (cursor ?? selected)), [results, cursor, selected]);

  useLayoutEffect(() => {
    if (!focusSearch) return;
    search.current?.focus();
    search.current?.select();
  }, [focusSearch]);

  useLayoutEffect(() => {
    scroll(0);
    setCursor(undefined);
  }, [query, filter, liked, sort]);

  useLayoutEffect(() => {
    if (still || !visible) return;
    const tiles = Array.from(grid.current!.querySelectorAll("button")).slice(0, 32);
    const motion = tiles.map((tile, i) => tile.animate([
      { opacity: .1, transform: amber ? "translateY(14px)" : "translate(24px,16px) rotate(2deg)" },
      { opacity: 1, transform: "none" },
    ], { duration: amber ? 475 : 345, delay: Math.min(i, 10) * 16, easing: "cubic-bezier(.14,.73,.14,1)", fill: "backwards" }));
    return () => motion.forEach(animation => animation.cancel());
  }, [amber, compact, still, filter, sort, liked, !!visible]);

  function focus(index: number) {
    if (!results.length) return;
    const next = Math.max(0, Math.min(index, results.length - 1));
    const host = pane.current!;
    const y = Math.floor(next / columns) * stride;
    if (y < host.scrollTop) scroll(y);
    else if (y + stride > host.scrollTop + host.clientHeight) scroll(y + stride - host.clientHeight);
    const tile = grid.current!.querySelector<HTMLButtonElement>(`[data-tile="${next}"]`);
    if (tile) tile.focus({ preventScroll: true });
    else focusTarget.current = next;
    setCursor(results[next].id);
  }

  useLayoutEffect(() => {
    if (focusTarget.current == null) return;
    grid.current!.querySelector<HTMLButtonElement>(`[data-tile="${focusTarget.current}"]`)?.focus({ preventScroll: true });
    focusTarget.current = undefined;
  });

  useEffect(() => {
    function move(event: KeyboardEvent) {
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.isComposing ||
        !results.length || !pane.current?.clientWidth || pane.current.closest("[inert]") || document.querySelector("dialog[open]")) return;
      const coast = pane.current.closest(".coast");
      if (event.target instanceof Node && event.target !== document.body && !coast?.contains(event.target)) return;
      if (event.target instanceof Element && event.target.closest("input, select, textarea, [contenteditable]")) return;
      if (event.key === "Enter" && event.target === document.body && !event.repeat) {
        event.preventDefault();
        open(results[Math.max(0, active)]);
        return;
      }
      const step: Record<string, number> = {
        ArrowRight: 1, ArrowLeft: -1, ArrowDown: columns, ArrowUp: -columns,
        PageDown: visible * columns, PageUp: -visible * columns,
      };
      const next = event.key === "Home" ? 0 : event.key === "End" ? results.length - 1
        : step[event.key] == null ? undefined : active < 0 ? 0 : active + step[event.key];
      if (next === undefined) return;
      event.preventDefault();
      focus(next);
    }
    window.addEventListener("keydown", move);
    return () => window.removeEventListener("keydown", move);
  });

  const tiles = results.slice(start, end).map((_, offset) => start + offset);
  if (active >= 0 && (active < start || active >= end)) tiles.push(active);
  const tabStop = active >= start && active < end ? active : Math.min(results.length - 1, start + (start ? columns * 2 : 0));

  return <div className="coast-shelf" data-compact={compact} data-still={still}>
    <div className="masthead">
      <strong>海笺</strong><em>Collection</em>
      <span aria-live="polite">{results.length} 部{results.length === works.length ? "藏书" : ` / 共 ${works.length} 部`}</span>
    </div>
    <div className="shelf-frame">
      <div className="shelf-bar">
        {notes?.failed && <span role="alert">暂时无法检索手记，以下仅按作品资料匹配。</span>}
        {unavailable && <span role="alert">暂时无法获取时长，以下按最近添加排列。</span>}
        <div className="shelf-head">
          <label>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M16 16L22 22M18 10A8 8 0 1 1 2 10A8 8 0 1 1 18 10"/></svg>
            <input ref={search} type="search" placeholder="作品、会社、别名、手记…" spellCheck={false}
              aria-label="查找作品、会社、别名、手记" value={query} onChange={event => setQuery(event.target.value)}
              onKeyDown={event => {
                if (event.nativeEvent.isComposing || event.ctrlKey) return;
                if (event.key === "Escape") event.currentTarget.blur();
                if (event.key === "ArrowDown") { event.preventDefault(); focus(0); }
                if (event.key === "Enter" && !event.repeat && results.length) {
                  event.preventDefault();
                  scroll(0);
                  setCursor(results[0].id);
                  open(results[0]);
                }
              }} />
          </label>
          <select aria-label="排序" value={sort} onChange={event => setSort(event.target.value as Order)}>
            {Object.entries(orders).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </div>
        <div className="shelf-filters">
          {Object.entries(progress).map(([key, label]) => <button key={key} aria-pressed={filter === key}
            onClick={() => setFilter(key)}>{label}</button>)}
          <button aria-pressed={liked} onClick={() => setLiked(!liked)}>
            <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M12 21 3 12C-2 6 6 -1 12 6 18 -1 26 6 21 12Z" /></svg>收藏
          </button>
          <button aria-pressed={compact} onClick={() => setCompact(!compact)}>{compact ? "大封面" : "紧凑排列"}</button>
        </div>
      </div>
      <div ref={pane} className="shelf-pane" onScroll={event => scroll(event.currentTarget.scrollTop)}>
        <div ref={grid} className="shelf-grid" style={{ height }}>
          {tiles.map(i => {
            const work = results[i];
            const meta = sort === "total" && totals?.[work.id] != null ? summaryDuration(totals[work.id])
              : work.personalRating != null ? "★ " + (work.personalRating / 10).toFixed(1)
              : work.vndb?.developers?.join("、") || work.vndb?.released?.slice(0, 4);
            return <button key={work.id} data-tile={i} className="shelf-tile" title={work.title}
              tabIndex={i === tabStop ? 0 : -1} aria-current={active === i}
              onFocus={() => setCursor(work.id)} onClick={() => open(work)}
              style={{ gridColumn: `${i % columns + 1} / span 1`, top: Math.floor(i / columns) * stride }}>
              <figure data-origin={work.id}>
                <Artwork work={work} lazy />
                {work.favorite && <span className="shelf-ribbon" aria-label="已收藏">♥</span>}
              </figure>
              <strong>{work.title}</strong>
              <small>{progressLabels[work.progress as keyof typeof progressLabels]}　{meta}</small>
            </button>;
          })}
        </div>
        {!results.length && <div className="shelf-empty">
          {needle && !notes ? "正在检索手记…" : works.length ? <>这里没有匹配的藏书。
            <button onClick={() => { setLiked(false); setFilter("all"); setQuery(""); search.current?.focus(); }}>清除筛选</button>
          </> : "还没有入藏作品。点击右上角的 ＋，添加第一部作品。"}
        </div>}
      </div>
    </div>
  </div>;
}
