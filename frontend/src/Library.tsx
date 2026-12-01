import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { WorkInput, WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import type { ImportResult } from "../bindings/github.com/yumestk/shionari";
import { PlayHistory } from "./PlayHistory";
import { ImportView, VNDBFields } from "./ImportView";
import { Cover, problem, WorkForm } from "./WorkForm";
import { categories, progressLabels, selectWorks, type Category, type Sort } from "./catalog";

import type { Status as LaunchStatus } from "../bindings/github.com/yumestk/shionari/internal/launch";
import { confirmedRecovery, launchPresentation, type RecoveryReview } from "./launchState";

function LaunchControl({ state, title, start, recheck, recover, busy, detailed = false }: {
  state?: LaunchStatus; title: string; start: () => void;
  recheck: () => void; recover: (review: RecoveryReview) => void;
  busy: boolean; detailed?: boolean;
}) {
  const display = launchPresentation(state);
  return <div className={detailed ? "launch-control launch-detail" : "launch-control"}>
    {display.canStart ? (
      <button type="button" disabled={busy} onClick={start} aria-label={`启动游戏 ${title}`}>启动游戏</button>
    ) : <span role="status">{display.label}</span>}
    <div role="status">
      {state?.playClockUnavailable && <p>计时不可用，当前无法记录游玩时长。</p>}
    </div>
    {detailed && state?.detail && <p>{state.detail}</p>}
    {state?.state === "interrupted" && <div className="row recovery-actions">
      <button type="button" disabled={busy} onClick={recheck}>重新检查</button>
      {state.recoveryKey && <button type="button" disabled={busy} onClick={() => recover({
        workId: state.workId, title, expected: state.recoveryKey, requiresRestart: state.recoveryRequiresRestart,
      })}>解除占位</button>}
    </div>}
  </div>;
}

type View = { kind: "grid" | "add" } | { kind: "detail" | "edit" | "associate"; id: string };

export function Library({ visible }: { visible: boolean }) {
  const [list, setList] = useState<WorkSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [readError, setReadError] = useState("");
  const [view, setView] = useState<View>({ kind: "grid" });
  const [category, setCategory] = useState<Category>("all");
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<Sort>("recent");
  const [launchStates, setLaunchStates] = useState<Record<string, LaunchStatus>>({});
  const [launchError, setLaunchError] = useState("");
  const launchRevision = useRef(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ message: string; field?: string }>();
  const [status, setStatus] = useState("");
  const [review, setReview] = useState<RecoveryReview>();
  const [allExited, setAllExited] = useState(false);
  const [windowsRestarted, setWindowsRestarted] = useState(false);
  const recoveryDialog = useRef<HTMLDialogElement>(null);
  const [target, setTarget] = useState<WorkSummary>();
  const actionInFlight = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const confirmation = useRef<HTMLDialogElement>(null);
  const selected = "id" in view ? list.find((work) => work.id === view.id) : undefined;
  const sortable = sort === "played" ? list.map((work) => {
    const current = launchStates[work.id];
    return current ? { ...work, lastPlayedAtUtcMs: current.lastPlayedAtUtcMs } : work;
  }) : list;
  const results = selectWorks(sortable, query, category, sort);

  const reload = useCallback(async () => {
    setLoading(true);
    setReadError("");
    try {
      setList((await Native.ListWorks()) ?? []);
    } catch (failure) {
      setReadError(problem(failure, "无法读取游戏库，请重试。").message);
    } finally {
      setLoading(false);
    }
  }, []);

  const refreshLaunches = useCallback(async () => {
    const revision = ++launchRevision.current;
    try {
      const states = await Native.LaunchStatuses();
      if (revision !== launchRevision.current) return;
      setLaunchStates(Object.fromEntries((states ?? []).map((state) => [state.workId, state])));
      setLaunchError("");
    } catch (failure) {
      if (revision !== launchRevision.current) return;
      setLaunchError(problem(failure, "无法读取游戏运行状态，请重试。").message);
    }
  }, []);

  useEffect(() => { void reload(); }, [reload]);
  useEffect(() => {
    const off = Events.On("launch:changed", () => void refreshLaunches());
    return () => { off(); launchRevision.current += 1; };
  }, [refreshLaunches]);
  useEffect(() => {
    if (visible) void refreshLaunches();
  }, [list, visible, refreshLaunches]);
  useEffect(() => {
    if (!visible || view.kind !== "grid" || sort !== "played") return;
    void refreshLaunches();
    const timer = window.setInterval(() => void refreshLaunches(), 5000);
    return () => window.clearInterval(timer);
  }, [visible, view.kind, sort, refreshLaunches]);
  useEffect(() => {
    if (visible) heading.current?.focus();
  }, [view.kind, selected?.id, visible]);

  function show(next: View) {
    setError(undefined);
    setStatus("");
    setView(next);
  }

  function backToGrid() {
    show({ kind: "grid" });
    void reload();
  }

  function put(work: WorkSummary) {
    setList((current) => [...current.filter((item) => item.id !== work.id), work]);
  }

  async function run(task: () => Promise<void>, fallback: string) {
    if (actionInFlight.current) return;
    actionInFlight.current = true;
    setBusy(true);
    setError(undefined);
    setStatus("");
    try {
      await task();
    } catch (failure) {
      setError(problem(failure, fallback));
    } finally {
      actionInFlight.current = false;
      setBusy(false);
    }
  }

  function open(id: string, kind: "detail" | "edit") {
    void run(async () => {
      put(await Native.GetWork(id));
      show({ kind, id });
    }, "无法读取作品，请重试。");
  }

  function save(input: WorkInput) {
    void run(async () => {
      if (!selected) return;
      const work = await Native.UpdateWork(selected.id, input);
      put(work);
      show({ kind: "detail", id: work.id });
      setStatus("已保存作品。");
    }, "保存结果未确认。请回到游戏库刷新后核对。");
  }

  function imported(result: ImportResult) {
    if (!result.work) return;
    put(result.work);
    show({ kind: "detail", id: result.work.id });
    setStatus(result.coverWarning || (view.kind === "associate" ? "已关联 VNDB 资料。" : "已添加作品。"));
  }

  function toggleFavorite(work: WorkSummary) {
    void run(async () => {
      put(await Native.SetFavorite(work.id, !work.favorite));
      setStatus(work.favorite ? "已取消收藏。" : "已收藏作品。");
      if (work.favorite && category === "favorite" && view.kind === "grid") heading.current?.focus();
    }, "无法更新收藏，请重试。");
  }

  function editCover(work: WorkSummary, remove = false) {
    void run(async () => {
      const updated = remove ? await Native.RemoveCover(work.id) : await Native.ChooseCover(work.id);
      if (!updated) return;
      put(updated);
      setStatus(remove ? "已移除封面。" : "已保存封面。");
    }, "无法更新封面，请重试。");
  }

  function start(work: WorkSummary) {
    void run(async () => {
      try {
        await Native.StartGame(work.id);
      } finally {
        void refreshLaunches();
      }
    }, "启动失败，请检查作品路径和运行状态。");
  }

  function showRecovery(next: RecoveryReview) {
    setReview(next);
    setAllExited(false);
    setWindowsRestarted(false);
    const dialog = recoveryDialog.current!;
    dialog.returnValue = "";
    dialog.showModal();
    dialog.querySelector("button")?.focus();
  }

  function finishRecovery() {
    const dialog = recoveryDialog.current!;
    const request = confirmedRecovery(review, dialog.returnValue, allExited, windowsRestarted);
    dialog.returnValue = "";
    setReview(undefined);
    if (!request) return;
    void run(async () => {
      try {
        const reason = await Native.RecoverLaunch(request.workId, request.expected, true, request.restarted);
        setStatus(reason === "job_empty" ? "已确认原 Job 没有活动成员，占位已解除。"
          : "已按你的确认解除占位。");
      } finally {
        void refreshLaunches();
      }
    }, "无法解除占位，请重新检查。");
  }

  function confirmDelete(work: WorkSummary) {
    setTarget(work);
    const dialog = confirmation.current!;
    dialog.returnValue = "";
    dialog.showModal();
    dialog.querySelector("button")?.focus();
  }

  function deleteIfConfirmed() {
    const confirmed = confirmation.current?.returnValue === "delete";
    if (!confirmed || !target) return;
    void run(async () => {
      await Native.DeleteWork(target.id);
      setList((current) => current.filter((work) => work.id !== target.id));
      show({ kind: "grid" });
      heading.current?.focus();
      setStatus("已删除作品档案。");
    }, "无法删除作品，请重试。");
  }

  const title = view.kind === "add" ? "添加作品"
    : view.kind === "edit" ? "编辑作品"
    : view.kind === "associate" ? "关联 VNDB 资料"
    : view.kind === "detail" ? selected?.title ?? "作品详情" : "游戏库";

  return (
    <section hidden={!visible} aria-labelledby="library-heading">
      <div className="page-heading row">
        <h2 ref={heading} id="library-heading" tabIndex={-1}>{title}</h2>
        {view.kind === "grid" && <button type="button" disabled={loading || busy || Boolean(readError)}
          onClick={() => show({ kind: "add" })}>添加作品</button>}
        {view.kind !== "grid" && view.kind !== "add" && view.kind !== "associate" && <button type="button" disabled={busy}
          onClick={backToGrid}>返回游戏库</button>}
      </div>
      <p role="status" className="feedback">{status}</p>
      {launchError && (view.kind === "grid" || view.kind === "detail") && <div className="row">
        <p role="alert">{launchError}</p>
        <button type="button" onClick={() => void refreshLaunches()}>重试运行状态</button>
      </div>}
      {view.kind !== "edit" && <p role="alert" className="feedback">{error?.message}</p>}

      {view.kind === "grid" && (
        <>
          <div className="library-tools" role="search" aria-label="查找作品">
            <div className="field">
              <label htmlFor="work-search">按名称搜索</label>
              <input id="work-search" name="query" type="search" spellCheck={false}
                value={query} onChange={(event) => setQuery(event.target.value)} />
            </div>
            <div className="field">
              <label htmlFor="work-sort">排序</label>
              <select id="work-sort" name="sort" value={sort}
                onChange={(event) => {
                  const order = event.target.value;
                  setSort(order === "played" || order === "title" ? order : "recent");
                }}>
                <option value="recent">最近添加</option>
                <option value="title">作品名称</option>
                <option value="played">最近游玩</option>
              </select>
            </div>
          </div>
          <div className="row categories" role="group" aria-label="作品分类">
            {categories.map(([id, label]) => <button type="button" key={id} aria-pressed={category === id}
              onClick={() => setCategory(id)}>{label}</button>)}
          </div>
          {loading ? <p role="status">正在读取游戏库…</p> : readError ? (
            <>
              <p role="alert">{readError}</p>
              <button type="button" onClick={() => void reload()}>重试读取</button>
            </>
          ) : <>
            <p role="status" className="result-count">{list.length === 0 ? "游戏库暂无作品。"
              : results.length === 0 ? "没有符合条件的作品。" : `${results.length} 部作品`}</p>
            {results.length > 0 && <ul className="work-grid" role="list">
              {results.map((work) => <li className="work-card" key={work.id}>
                <button className="card-open" type="button" disabled={busy} onClick={() => open(work.id, "detail")}>
                  <Cover reference={work.coverRef} lazy />
                  <strong>{work.title}</strong>
                  <span>{progressLabels[work.progress as keyof typeof progressLabels]}</span>
                </button>
                <LaunchControl state={launchStates[work.id]} title={work.title} start={() => start(work)}
                  recheck={() => void refreshLaunches()} recover={showRecovery} busy={busy || Boolean(launchError)} />
                <div className="row card-actions">
                  <button type="button" aria-pressed={work.favorite} disabled={busy}
                    aria-label={`收藏 ${work.title}`} onClick={() => toggleFavorite(work)}>收藏</button>
                  <button type="button" aria-label={`编辑 ${work.title}`} disabled={busy}
                    onClick={() => open(work.id, "edit")}>编辑</button>
                  <details>
                    <summary aria-label={`${work.title} 的更多操作`}>更多</summary>
                    <button type="button" disabled={busy || launchPresentation(launchStates[work.id]).locked} onClick={() => confirmDelete(work)}>删除作品</button>
                  </details>
                </div>
              </li>)}
            </ul>}
          </>}
        </>
      )}

      {view.kind === "edit" && selected && (
        <WorkForm key={selected.id} work={selected} error={error} busy={busy} save={save}
          pathLocked={launchPresentation(launchStates[selected.id]).locked}
          cancel={() => show({ kind: "detail", id: selected.id })} />
      )}

      {visible && (view.kind === "add" || (view.kind === "associate" && selected)) && (
        <ImportView key={selected?.id ?? "new"} work={selected} onSaved={imported}
          onOpen={(id) => open(id, "detail")}
          onCancel={() => selected ? show({ kind: "detail", id: selected.id }) : backToGrid()} />
      )}

      {view.kind === "detail" && selected && (
        <>
          <div className="work-detail">
            <div>
              <Cover reference={selected.coverRef} />
              <div className="row cover-actions">
                <button type="button" disabled={busy}
                  onClick={() => editCover(selected)}>{selected.coverRef ? "更换封面" : "添加封面"}</button>
                {selected.coverRef && <button type="button" disabled={busy}
                  onClick={() => editCover(selected, true)}>移除封面</button>}
              </div>
            </div>
            <dl>
              <dt>简介</dt><dd className="synopsis">{selected.synopsis.trim() ? selected.synopsis : "暂无简介"}</dd>
              <dt>启动路径</dt><dd>{selected.launchPath ?? "未设置"}</dd>
              <dt>游玩进度</dt><dd>{progressLabels[selected.progress as keyof typeof progressLabels]}</dd>
              <dt>收藏状态</dt><dd>{selected.favorite ? "已收藏" : "未收藏"}</dd>
              {selected.vndb && <VNDBFields value={selected.vndb} />}
            </dl>
          </div>
          <LaunchControl state={launchStates[selected.id]} title={selected.title} start={() => start(selected)}
            recheck={() => void refreshLaunches()} recover={showRecovery} busy={busy || Boolean(launchError)} detailed />
          {visible && <PlayHistory key={selected.id} workId={selected.id} running={launchStates[selected.id]?.state === "running"}
            clockUnavailable={launchStates[selected.id]?.playClockUnavailable === true} />}
          <div className="row detail-actions">
            <button type="button" disabled={busy} onClick={() => show({ kind: "edit", id: selected.id })}>编辑作品</button>
            <button type="button" disabled={busy}
              onClick={() => show({ kind: "associate", id: selected.id })}>关联 VNDB</button>
            <button type="button" disabled={busy} onClick={() => toggleFavorite(selected)}>
              {selected.favorite ? "取消收藏" : "收藏作品"}
            </button>
            <button type="button" disabled={busy || launchPresentation(launchStates[selected.id]).locked} onClick={() => confirmDelete(selected)}>删除作品</button>
          </div>
        </>
      )}

      <dialog ref={recoveryDialog} aria-labelledby="recovery-title" aria-describedby="recovery-warning"
        onClose={finishRecovery}>
        <h1 id="recovery-title">解除「{review?.title}」的启动占位</h1>
        <p id="recovery-warning">
          解除占位不会关闭任何进程，也不代表应用已经确认游戏退出。如果仍有未被跟踪的游戏进程，后续启动可能产生重复实例。
        </p>
        <form method="dialog">
          {review?.requiresRestart && <label className="import-option">
            <input type="checkbox" checked={windowsRestarted} onChange={(e) => setWindowsRestarted(e.target.checked)} />
            我已重启 Windows
          </label>}
          <label className="import-option">
            <input type="checkbox" checked={allExited} onChange={(e) => setAllExited(e.target.checked)} />
            我确认游戏及启动器均已退出
          </label>
          <div className="row">
            <button value="cancel">保留占位</button>
            <button className="danger" value="release"
              disabled={!allExited || (review?.requiresRestart && !windowsRestarted)}>确认解除占位</button>
          </div>
        </form>
      </dialog>

      <dialog ref={confirmation} aria-labelledby="delete-title" aria-describedby="delete-description"
        onClose={deleteIfConfirmed}>
        <h1 id="delete-title">删除作品档案</h1>
        <p id="delete-description">确定删除「{target?.title}」？应用中的档案、受管封面、游玩历史和累计时长将移除。游戏本体、原始图片和存档会保留。</p>
        <form method="dialog" className="row">
          <button value="cancel">保留作品</button>
          <button className="danger" value="delete">确认删除</button>
        </form>
      </dialog>
    </section>
  );
}
