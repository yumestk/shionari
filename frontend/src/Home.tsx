import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import { Backdrop } from "./Backdrop";
import { recentWorks } from "./catalog";
import type { LibraryRequest } from "./Library";
import { launchPresentation } from "./launchState";
import { civilLabel, latestManual } from "./personal";
import { recentPlayDate } from "./playFormat";
import { summaryDuration } from "./playDisplay";
import { useLaunchStatuses } from "./useLaunchStatuses";
import { Cover, PrimaryButton } from "./visual";
import { problem } from "./WorkForm";

function PlayFacts({ work }: { work: WorkSummary }) {
  const [total, setTotal] = useState<number>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    const request = Native.GetPlayHistory(work.id);
    void request.then((history) => {
      if (active) setTotal(history.totalMs);
    }, () => { if (active) setFailed(true); });
    return () => { active = false; void Promise.resolve(request.cancel()).catch(() => {}); };
  }, [work.id]);
  const manual = latestManual(work.lastPlayedAtUtcMs, work.lastManualDate);
  return <dl className="home-facts">
    <div><dt><span aria-hidden="true">◷</span> 累计游玩</dt><dd>{failed ? "读取失败" : total === undefined ? "读取中" : summaryDuration(total)}</dd></div>
    <div><dt>最近游玩</dt><dd>{manual ? civilLabel(manual) : work.lastPlayedAtUtcMs == null ? "暂无记录" : recentPlayDate(work.lastPlayedAtUtcMs)}</dd></div>
  </dl>;
}

export function Home({ openLibrary, importRevision }: {
  openLibrary: (request: LibraryRequest) => void; importRevision: number;
}) {
  const [works, setWorks] = useState<WorkSummary[]>();
  const [loadError, setLoadError] = useState("");
  const [loadAttempt, setLoadAttempt] = useState(0);
  const [selectedId, setSelectedId] = useState<string>();
  const [failure, setFailure] = useState<{ id: string; message: string }>();
  const [pending, setPending] = useState(false);
  const inFlight = useRef(false);
  const options = useRef(new Map<string, HTMLButtonElement>());
  const pointer = useRef<{ x: number; y: number } | undefined>(undefined);
  const settleKeyboardScrollUntil = useRef(0);
  const { launchStates, launchError, refreshLaunches } = useLaunchStatuses(true, true);
  useEffect(() => {
    let active = true;
    setLoadError("");
    const request = Native.ListWorks();
    void request.then((items) => {
      if (active) setWorks(items ?? []);
    }, (error) => {
      if (active) setLoadError(problem(error, "无法读取游戏库，请重试。").message);
    });
    return () => { active = false; void Promise.resolve(request.cancel()).catch(() => {}); };
  }, [loadAttempt, importRevision]);

  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const ranked = useMemo(() => recentWorks((works ?? []).map((work) => {
    const status = launchStates[work.id];
    return status ? { ...work, lastPlayedAtUtcMs: status.lastPlayedAtUtcMs } : work;
  })), [works, launchStates, zone]);
  const selected = ranked.find((work) => work.id === selectedId) ?? ranked[0];
  const state = selected ? launchStates[selected.id] : undefined;
  const presentation = launchPresentation(state);

  function select(work: WorkSummary, focus = false) {
    setSelectedId(work.id);
    if (focus) {
      const button = options.current.get(work.id);
      button?.focus({ preventScroll: true });
      button?.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }
  function arrow(event: KeyboardEvent<HTMLButtonElement>, work: WorkSummary) {
    const index = ranked.indexOf(work);
    const next = event.key === "ArrowRight" ? Math.min(index + 1, ranked.length - 1)
      : event.key === "ArrowLeft" ? Math.max(index - 1, 0)
      : event.key === "Home" ? 0 : event.key === "End" ? ranked.length - 1 : null;
    if (next !== null) {
      event.preventDefault();
      // WebView may deliver hover changes as scrollIntoView moves covers
      // under a stationary pointer. Keep the keyboard choice during that scroll.
      settleKeyboardScrollUntil.current = performance.now() + 420;
      select(ranked[next], true);
    }
  }

  async function launch() {
    if (!selected || !presentation.canStart || launchError || inFlight.current) return;
    inFlight.current = true;
    setPending(true);
    setFailure(undefined);
    try {
      await Native.StartGame(selected.id);
    } catch (error) {
      setFailure({ id: selected.id, message: problem(error, "无法启动游戏，请重试。").message });
    } finally {
      await refreshLaunches();
      inFlight.current = false;
      setPending(false);
    }
  }

  return <section className="home" aria-label="首页">
    <Backdrop cover={selected?.coverRef ?? null} background={selected?.backgroundRef} />
    <div className="home-hero">
      {selected ? <>
        <h1 className="home-title" title={selected.title}>{selected.title}</h1>
        <PlayFacts key={`${selected.id}:${selected.lastPlayedAtUtcMs ?? ""}`} work={selected} />
        <div className="home-actions">
          {presentation.canStart && !launchError ? <PrimaryButton disabled={pending} onClick={() => void launch()}>
            <span aria-hidden="true" className="play-icon" /> 继续故事
          </PrimaryButton> : <PrimaryButton onClick={() => openLibrary({ kind: "detail", id: selected.id })}>
            查看作品详情
          </PrimaryButton>}
          {selected.launchPath && state?.installation === "invalid" && !presentation.locked &&
            <button className="quiet-button" type="button" onClick={() => openLibrary({ kind: "edit", id: selected.id })}>配置启动路径</button>}
          {state?.state === "interrupted" &&
            <button className="quiet-button" type="button" onClick={() => openLibrary({ kind: "detail", id: selected.id })}>查看恢复选项</button>}
          {loadError && <button className="quiet-button" type="button" onClick={() => setLoadAttempt(loadAttempt + 1)}>重试</button>}
          {(launchError || state?.state === "interrupted") &&
            <button className="quiet-button" type="button" onClick={() => void refreshLaunches()}>重新检查</button>}
        </div>
        <p className="home-status" role="status">
          {!launchError && !presentation.canStart && (state?.state === "running"
            ? state.detail || (state.playClockUnavailable ? "游戏运行中。计时不可用，当前无法记录游玩时长。" : presentation.label)
            : presentation.label)}
        </p>
        <p className="home-status" role="alert">{loadError || launchError || (failure?.id === selected.id ? failure.message : "")}</p>
      </> : loadError ? <>
        <p role="alert">{loadError}</p>
        <PrimaryButton onClick={() => setLoadAttempt(loadAttempt + 1)}>重试</PrimaryButton>
      </> : works ? <>
        <h1 className="home-title">添加第一部作品</h1>
        <PrimaryButton onClick={() => openLibrary({ kind: "add" })}>添加作品</PrimaryButton>
      </> : <p role="status">正在读取游戏库…</p>}
    </div>
    {ranked.length > 0 && <div className="cover-rail" role="listbox" aria-label="近期作品" aria-orientation="horizontal">
      {ranked.map((work) => <button key={work.id} type="button" role="option"
        ref={(node) => { if (node) options.current.set(work.id, node); else options.current.delete(work.id); }}
        aria-label={work.title} title={work.title} aria-selected={work.id === selected?.id}
        tabIndex={work.id === selected?.id ? 0 : -1} className="rail-option"
        onPointerMove={(event) => {
          if (event.pointerType !== "mouse" || performance.now() < settleKeyboardScrollUntil.current) return;
          const { clientX: x, clientY: y } = event;
          if (pointer.current?.x === x && pointer.current.y === y) return;
          pointer.current = { x, y };
          if (selected?.id !== work.id) select(work);
        }}
        onClick={(event) => {
          pointer.current = { x: event.clientX, y: event.clientY };
          select(work, true);
        }} onKeyDown={(event) => arrow(event, work)}>
        <Cover reference={work.coverRef} reflection />
      </button>)}
    </div>}
  </section>;
}
