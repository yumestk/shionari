import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Call, Events } from "@wailsio/runtime";
import { ImportView } from "../ImportView";
import { App as Native } from "../../bindings/github.com/yumestk/shionari";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { progressLabels, recentWorks } from "../catalog";
import { Duration } from "./Duration";
import { launchPresentation } from "../launchState";
import { useLaunchStatuses } from "../useLaunchStatuses";
import type { LibraryRequest } from "../Library";
import type { useAppearance } from "../Settings";
import { problem } from "../WorkForm";
import { Sea } from "./Sea";
import { MoonDeck, SurfDeck } from "./Deck";
import { Shelf } from "./Shelf";
import { WorkEditor } from "./WorkEditor";
import { defaults, preferences, preferenceKey, type Scene } from "./preferences";
import { Journal } from "./Journal";
import { Memories } from "./Memories";
import { CoastAudio, type Cue } from "./audio";
import "./coast.css";

const icons = {
  heart:"M12 21 3 12C-3 4 7 0 12 7 17 0 27 4 21 12Z",
  book:"M4 4H20V20H4ZM8 4V20",
  eye:"M1 12Q12 -4 23 12Q12 28 1 12ZM16 12A4 4 0 1 1 8 12A4 4 0 1 1 16 12",
  mute:"M3 9H7L12 4V20L7 15H3ZM16 10L21 15M21 10L16 15",
  sound:"M3 9H7L12 4V20L7 15H3ZM16 9Q19 12 16 15M19 5Q25 12 19 19",
  search:"M16 16L22 22M18 10A8 8 0 1 1 2 10A8 8 0 1 1 18 10",
  setting:"M2 7H7M13 7H22M2 17H12M18 17H22M13 7A3 3 0 1 1 7 7A3 3 0 1 1 13 7M18 17A3 3 0 1 1 12 17A3 3 0 1 1 18 17",
};

function Icon({name}: {name: keyof typeof icons}) {
  return <svg width="20" height="20" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"><path d={icons[name]}/></svg>;
}

function Crest() {
  return <svg width="31" height="24" viewBox="0 0 56 40" fill="currentColor" aria-hidden="true">
    <path d="M1 22L53 9 31 38 15 30 48 12 11 27Z M17 32L16 39 24 34Z M19 0Q19 9 28 10Q19 10 18 20Q18 11 9 10Q18 10 19 0"/>
  </svg>;
}

interface Props {
  appearance: ReturnType<typeof useAppearance>;
  manage: (request?:LibraryRequest) => void;
  settings: () => void;
  importRevision: number;
  focusId?: string;
  select: (id:string) => void;
}

export function Coast({appearance, manage, settings, focusId, select, importRevision}: Props) {
  const [prefs,setPrefs] = useState(preferences);
  const {amber,mode,sound,ambient,level,foam} = prefs;
  const [scene,setScene] = useState<Scene>(mode);
  const home = scene === "moon" || scene === "surf";
  const [quiet,setQuiet] = useState(false);
  const [search,setSearch] = useState(0);
  const [editing, setEditing] = useState<{ work: WorkSummary; path: boolean }>();
  const [adding, setAdding] = useState(false);
  const popup = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    if (adding) popup.current?.showModal();
    else popup.current?.close();
  }, [adding]);
  const panel = useRef<HTMLDialogElement>(null);
  const wave = useRef<HTMLDivElement>(null);
  const audio = useRef<CoastAudio>();
  const [reduced,setReduced] = useState(() => matchMedia("(prefers-reduced-motion: reduce)").matches);
  const motion = appearance.value?.motion ?? "system";
  const still = motion === "off" || (motion === "system" && reduced);
  const [catalog,setWorks] = useState<WorkSummary[]>();
  const [samples,setSamples] = useState<Set<string>>(new Set());
  const personal = samples.size > 0 && !prefs.showSamples;
  const works = useMemo(() => personal ? catalog?.filter(w => !samples.has(w.id) || w.launchPath || w.vndb) : catalog,
    [catalog, personal, samples]);
  const [revision,setRevision] = useState(0);
  const [error,setError] = useState("");
  const version = useRef(0);
  const [attempt,setAttempt] = useState(0);
  const [roaming,setRoaming] = useState<string[]>();
  const [pinned,setPinned] = useState(focusId);
  const [journal,setJournal] = useState<{work:WorkSummary; origin:DOMRect|null}>();
  const [message,setMessage] = useState("");
  const [busy,setBusy] = useState(false);
  const {launchStates,launchError,refreshLaunches} = useLaunchStatuses(true,home);
  const wheelTime = useRef(-Infinity);

  useEffect(() => {
    const query = matchMedia("(prefers-reduced-motion: reduce)");
    const change = () => setReduced(query.matches);
    query.addEventListener("change",change);
    return () => { query.removeEventListener("change",change); audio.current?.dispose(); };
  }, []);
  useEffect(() => {
    try { localStorage.setItem(preferenceKey, JSON.stringify(prefs)); }
    catch { setMessage("本次偏好只在当前窗口生效。"); }
    const sync = () => {
      if (sound || ambient) audio.current ??= new CoastAudio();
      audio.current?.mix(sound ? level : 0, ambient && !document.hidden ? foam : 0);
    };
    sync();
    document.addEventListener("visibilitychange",sync);
    return () => document.removeEventListener("visibilitychange",sync);
  }, [prefs]);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => setMessage(""),4000);
    return () => clearTimeout(timer);
  }, [message]);
  useEffect(() => {
    let active = true;
    async function reload() {
      try {
        let stamp, items, ids;
        do {
          stamp = version.current;
          [items, ids] = await Promise.all([Native.ListWorks(), Call.ByName("main.App.CoastSamples").catch(() => null)]);
          if (!active) return;
        } while (version.current !== stamp);
        setSamples(new Set(Array.isArray(ids) ? ids : []));
        if (ids === null) setMessage("无法区分体验作品，已显示全部藏书。");
        setWorks(items ?? []);
        setError("");
      } catch (failure) {
        if (active) setError(problem(failure, "无法读取游戏库。").message);
      }
    }
    void reload();
    return () => { active = false; };
  }, [attempt, importRevision]);
  useEffect(() => Events.On("profile:changed", () => setAttempt(n => n + 1)), []);

  const ranked = useMemo(() => recentWorks((works ?? []).map(work => {
    const status = launchStates[work.id];
    return status && status.lastPlayedAtUtcMs !== work.lastPlayedAtUtcMs
      ? {...work,lastPlayedAtUtcMs:status.lastPlayedAtUtcMs} : work;
  })), [works,launchStates]);
  const extra = pinned && !ranked.some(w => w.id === pinned) ? works?.find(w => w.id === pinned) : undefined;
  const recent = extra ? [extra, ...ranked.slice(0, 9)] : ranked;
  const sampled = useMemo(() => {
    if (!roaming) return [];
    const byId = new Map(works?.map(work => [work.id, work]));
    return roaming.map(id => byId.get(id)).filter((work): work is WorkSummary => !!work);
  }, [roaming, works]);
  const books = sampled.length ? sampled : recent;
  const index = Math.max(0,books.findIndex(work => work.id === focusId));
  const current = books[index];
  const book = journal && (catalog?.find(w => w.id === journal.work.id && w.createdAtUtcMs === journal.work.createdAtUtcMs) ?? journal.work);
  const editingWork = editing && catalog?.find(w => w.id === editing.work.id && w.createdAtUtcMs === editing.work.createdAtUtcMs);
  function editWork(work:WorkSummary, path:boolean) {
    setEditing({work,path});
    cue("open");
    void refreshLaunches();
  }
  function needsPath(work:WorkSummary) {
    const status = launchStates[work.id];
    return !launchPresentation(status).locked && (!work.launchPath || status?.installation === "invalid");
  }
  const state = current && launchStates[current.id];
  const play = launchPresentation(state);
  function playLabel(work:WorkSummary) {
    const status = launchStates[work.id];
    const presentation = launchPresentation(status);
    if (presentation.locked) return presentation.label;
    if (needsPath(work)) return "设置启动路径";
    if (launchError || !presentation.canStart) return "查看作品详情";
    return work.progress === "unplayed" ? "开始故事" : "继续故事";
  }
  const pick = (i:number) => {
    if (!books.length) return;
    const next = (i + books.length) % books.length;
    const focused = document.activeElement;
    if (focused instanceof HTMLElement && focused.closest(".coast-actions")) focused.blur();
    select(books[next].id);
    cue("drop",next);
  };

  useLayoutEffect(() => {
    if (still) return;
    const element = wave.current!;
    element.getAnimations().forEach(animation => animation.cancel());
    element.animate([{transform:"translateX(-105%) skew(-16deg)"},{transform:"translateX(115%) skew(-16deg)"}],
      { duration:amber ? 660 : 435, easing:"cubic-bezier(.22,.74,.19,1)" });
  }, [scene,amber]);

  function patch(change:Partial<typeof defaults>) { setPrefs(old => ({...old,...change})); }
  function cue(kind:Cue, n=index) {
    if (sound) audio.current?.cue(kind,n,amber);
  }
  function go(next:Scene) {
    cue("navigate");
    setScene(next);
    setQuiet(false);
    if (next === "surf" || next === "moon") patch({mode:next});
  }
  function switchCollection() {
    patch({showSamples:personal});
    setRoaming(undefined);
    setPinned(undefined);
    cue("navigate");
    setMessage(personal ? "已显示全部藏书，含体验作品" : "已收起体验作品，所有资料仍在库中");
  }
  function find() { go("library"); setSearch(n => n + 1); }
  function open(work:WorkSummary) {
    if (quiet || busy) return;
    const selector = `[data-origin="${work.id}"]`;
    const origin = document.activeElement?.closest("button")?.querySelector(selector) ?? document.querySelector(selector);
    setJournal({work,origin:origin?.getBoundingClientRect() ?? null});
  }
  function saved(next:WorkSummary) {
    version.current++;
    setWorks(old => old?.some(item => item.id === next.id)
      ? old.map(item => next.id === item.id ? next : item)
      : [next, ...(old ?? [])]);
    setRevision(n => n + 1);
  }
  async function favorite() {
    if (busy) return;
    setBusy(true);
    try { saved(await Native.SetFavorite(current.id,!current.favorite)); cue("save"); }
    catch (e) { setMessage(problem(e,"更新收藏失败").message); }
    finally { setBusy(false); }
  }
  async function launch(work:WorkSummary) {
    if (busy) return;
    if (needsPath(work)) return editWork(work,true);
    setJournal(undefined);
    const status = launchStates[work.id];
    if (status && status.state !== "idle") return manage({kind:"detail",id:work.id});
    if (!launchPresentation(status).canStart || launchError) return manage({kind:"detail",id:work.id});
    setBusy(true);
    try { await Native.StartGame(work.id); cue("launch"); }
    catch (e) { setMessage(problem(e,"无法启动作品。").message); }
    finally { await refreshLaunches(); setBusy(false); }
  }
  function random() {
    if (!works?.length) return;
    const ids = works.map(work => work.id);
    if (roaming) {
      setRoaming(undefined);
      select(recent[0].id);
    } else {
      for (let i = 0; i < Math.min(ids.length,10); i++) {
        const j = i + Math.floor(Math.random() * (ids.length - i));
        [ids[i],ids[j]] = [ids[j],ids[i]];
      }
      setRoaming(ids.slice(0,10));
      select(ids[0]);
    }
    cue("drop",0);
  }

  useEffect(() => {
    function key(event:KeyboardEvent) {
      if (adding || editing || journal || panel.current?.open || event.isComposing || event.defaultPrevented || event.altKey ||
        (event.target instanceof HTMLElement && event.target.matches("input,select,textarea,[contenteditable=true]"))) return;
      const k = event.key.toLowerCase();
      if (event.ctrlKey && k === "k") { event.preventDefault(); find(); return; }
      if (event.ctrlKey || event.metaKey) return;
      if (k === "v" && !event.repeat) { patch({amber: !amber}); cue("navigate"); return; }
      if (!home || !current) return;
      if (k === "escape") { setQuiet(false); return; }
      if (k === " " || event.code === "Space") {
        event.preventDefault(); if (!event.repeat) setQuiet(!quiet);
      } else if (k.startsWith("arrow") || k === "home" || k === "end") {
        event.preventDefault();
        pick(k === "home" ? 0 : k === "end" ? books.length - 1 : index + (["arrowright","arrowdown"].includes(k) ? 1 : -1));
        requestAnimationFrame(() =>
          document.querySelector<HTMLElement>('.showcase [aria-selected=true]')?.focus({preventScroll:true}));
      } else if (k === "enter" && !event.repeat && !(event.target instanceof HTMLButtonElement)) open(current);
    }
    window.addEventListener("keydown",key);
    return () => window.removeEventListener("keydown",key);
  });

  const Deck = scene === "moon" ? MoonDeck : SurfDeck;
  return <div className="coast" data-style={amber ? "amber" : "surf"} data-scene={scene}
    data-motion={still ? "off" : "on"} data-quiet={quiet}
    onClickCapture={event => { if (quiet) { event.stopPropagation(); setQuiet(false); } }}
    onWheel={event => {
      if (adding || editing || journal || !home || panel.current?.open || event.ctrlKey || !current) return;
      const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
      if (Math.abs(delta) < 3 || performance.now() - wheelTime.current < 148) return;
      wheelTime.current = performance.now();
      pick(index + Math.sign(delta));
    }}>
    <Sea scene={scene} amber={amber} still={still} rippleKey={current?.id}/>
    <div ref={wave} className="coast-wave" />
    <header className="coast-header">
      <div className="coast-brand">
        <svg viewBox="0 0 46 36" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" aria-hidden="true">
          <path d="M2 25Q11 27 19 13Q26 1 35 10Q29 7 26 16Q20 31 8 30M20 30Q25 30 31 21Q36 14 44 19Q39 18 35 25Q31 32 25 33"/>
          <circle cx="9" cy="12" r="3" fill="currentColor" stroke="none"/>
        </svg>Shionari
      </div>
      <nav aria-label="主导航">
        <button aria-pressed={home} onClick={() => go(mode)}>首页</button>
        <button aria-pressed={scene === "library"} onClick={() => go("library")}>游戏库</button>
        <button aria-pressed={scene === "memories"} onClick={() => go("memories")}>足迹</button>
      </nav>
      <div className="coast-tools">
        {samples.size > 0 && <button className="collection-scope" onClick={switchCollection}
          title={personal ? "显示全部藏书，含 " + samples.size + " 部体验作品" : "收起体验作品"}
          aria-pressed={!personal}>{personal ? "个人" : "全部"}<span aria-hidden="true">⌄</span></button>}
        <button title="查找作品 · Ctrl K" onClick={find}><Icon name="search"/></button>
        <button title="添加作品" aria-label="添加作品" className="add-work" onClick={() => setAdding(true)}>＋</button>
        <button title="偏好设置" onClick={() => panel.current?.showModal()}><Icon name="setting"/></button>
      </div>
    </header>
    {error ? <div className="first-work" role="alert">{error}
      <button className="coast-primary" onClick={() => setAttempt(n => n+1)}>重试</button>
      <button onClick={settings}>数据管理</button></div>
    : !works ? <p className="first-work">正在打开藏书…</p>
    : home ? current ? <main key={scene} className="showcase">
      <Deck books={books} index={index} pick={pick} open={open} still={still}/>
      <div className="coast-caption">
        <div className="caption-copy" key={current.id}>
          <h1 title={current.title}>{current.title}</h1>
          <div className="meta">{[current.vndb?.developers?.join("、"),current.vndb?.released?.slice(0,4),
            progressLabels[current.progress as keyof typeof progressLabels]].filter(Boolean).join("　/　")}　/　<Duration key={current.id} work={current}/></div>
        </div>
        {(state?.playClockUnavailable || launchError) && <button className="clock-notice" onClick={() => void refreshLaunches()}>
          {launchError || "计时不可用，当前无法记录时长。"}　重新检查
        </button>}
        <div className="coast-actions">
          <button className="heart" disabled={busy} aria-label="收藏" aria-pressed={current.favorite} onClick={favorite}><Icon name="heart"/></button>
          <button className="journal-link" disabled={busy} onClick={() => open(current)}><Icon name="book"/>翻开手记</button>
          <button className="coast-primary" disabled={busy} onClick={event => { if (event.detail < 2) void launch(current); }}>
            {play.canStart && !needsPath(current) && !launchError && "▶　"}{playLabel(current)}
          </button>
        </div>
      </div>
    </main> : <div className="first-work">
      <h1>添加第一部作品</h1>
      <button className="coast-primary" onClick={() => setAdding(true)}>＋　添加作品</button>
    </div> : scene === "library" ?
      <Shelf works={works} selected={focusId} open={open} focusSearch={search} reading={!!journal || !!editing} amber={amber} still={still}/> :
      <Memories key={String(personal)} personal={personal} works={works} open={open} revision={revision}/>}
    <footer className="coast-footer">
      <button className="edition" onClick={() => { patch({amber:!amber}); cue("navigate"); }}><Crest/>{amber?"余晖":"潮线"} <kbd>V</kbd></button>
      {home && current && <>
        <div className="modes">
          <button aria-pressed={scene === "moon"} onClick={() => go("moon")}>月汐</button>
          <button aria-pressed={scene === "surf"} onClick={() => go("surf")}>破浪</button>
        </div>
        <span className="book-count">{String(index+1).padStart(2,"0")}　/　{String(books.length).padStart(2,"0")}</span>
        {(roaming || books.length > 1) && <button className="roam" onClick={random}>✧　{roaming ? "回到近期" : "随机漫游"}</button>}
      </>}
      <div className="coast-tools">
        <button title="交互音效" aria-pressed={sound} onClick={() => {
          patch({sound:!sound});
          if (!sound) {
            audio.current ??= new CoastAudio();
            audio.current.mix(level,ambient ? foam : 0);
            audio.current.cue("navigate",2,amber);
          }
        }}><Icon name={sound?"sound":"mute"}/></button>
        {home && current && <button title="欣赏模式 · 空格" onClick={() => setQuiet(true)}><Icon name="eye"/></button>}
      </div>
    </footer>
    {message && <div className="coast-notice" role="alert">{message}</div>}
    {journal && book && <Journal key={"journal-" + book.id} work={book} origin={journal.origin} saved={saved} windowClosing={appearance.closing}
      playLabel={playLabel(book)} playBusy={busy} clockUnavailable={!!launchStates[book.id]?.playClockUnavailable}
      close={() => setJournal(undefined)} manage={() => editWork(book,false)} settingPath={needsPath(book)}
      play={() => launch(book)} sound={cue}/>}
    {editing && <WorkEditor key={"edit-" + editing.work.id} work={editingWork ?? editing.work} removed={!editingWork}
      focusPath={editing.path} amber={amber} locked={launchPresentation(launchStates[editing.work.id]).locked}
      launchError={launchError} updated={saved}
      close={updated => {
        setEditing(undefined);
        if (updated) {
          saved(updated);
          cue("save");
          setBusy(true);
          void refreshLaunches().finally(() => setBusy(false));
          if (!journal) setMessage("已保存　" + updated.title);
        } else cue("close");
      }}
      deleted={() => {
        version.current++;
        setWorks(list => list?.filter(item => item.id !== editing.work.id));
        setRevision(n => n+1);
        setEditing(undefined);
        setJournal(undefined);
        void refreshLaunches();
        setMessage("作品已移出游戏库。");
      }} />}
    <dialog className="coast-options import-popup" ref={popup} aria-labelledby="library-heading"
      onCancel={event => { event.preventDefault(); if (!popup.current?.querySelector("fieldset:disabled")) setAdding(false); }}>
      {adding && <>
        <div className="pref-art"><Crest/>Shionari</div>
        <div className="pref-body">
          <h2 id="library-heading">添加作品</h2>
          <ImportView onCancel={() => setAdding(false)}
            onOpen={id => { setAdding(false); manage({kind:"detail",id}); }}
            onSaved={(result,active) => {
              if (!active || !result.work) { setAttempt(n => n+1); return; }
              saved(result.work);
              setAdding(false);
              setRoaming(undefined);
              setPinned(result.work.id);
              select(result.work.id);
              go(mode);
              setMessage(result.coverWarning || "已入藏　" + result.work.title);
              void refreshLaunches();
            }}/>
        </div>
      </>}
    </dialog>
    <dialog ref={panel} className="coast-options" aria-label="偏好设置"
      onClick={event => { if (event.target === panel.current) panel.current.close(); }}>
      <div className="pref-art"><Crest/>Shionari</div>
      <div className="pref-body">
        <button className="pref-close" aria-label="关闭" onClick={() => panel.current?.close()}>×</button>
        <h2>偏好设置</h2><h3>美术方向</h3>
        <div className="pref-row">{["潮线","余晖"].map((name,i) => <button key={name} aria-pressed={amber === !!i}
          onClick={() => patch({amber:!!i})}>{name}</button>)}
          <button aria-pressed={still} onClick={() => appearance.change({motion: still?"on":"off"})}>减弱动态</button></div>
        <h3>聆听</h3>
        <div className="pref-row">
          <button aria-pressed={sound} onClick={() => patch({sound:!sound})}>交互音效</button>
          <button aria-pressed={ambient} onClick={() => patch({ambient:!ambient})}>海浪环境声</button>
        </div>
        <label>音效<input type="range" value={level} onChange={event => patch({level:Number(event.target.value)})}/>{level}</label>
        <label>海浪<input type="range" value={foam} onChange={event => patch({foam:Number(event.target.value)})}/>{foam}</label>
        <div className="pref-row">{(["drop","open","save","launch"] as const).map((kind,i) =>
          <button key={kind} onClick={() => {
            audio.current ??= new CoastAudio();
            audio.current.mix(level,ambient ? foam : 0);
            audio.current.cue(kind,i,amber);
          }}>▷ {["水滴","翻书","邮戳","启程"][i]}</button>)}</div>
        <h3>资料与设置</h3>
        {samples.size > 0 && <div className="pref-row collection-pref">
          <button onClick={switchCollection} aria-pressed={!personal}>{personal ? "显示" : "收起"} {samples.size} 部体验作品</button>
        </div>}
        <div className="pref-row"><button onClick={() => manage()}>管理作品</button><button onClick={settings}>外观与备份</button></div>
      </div>
    </dialog>
  </div>;
}
