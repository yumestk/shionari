import { Cover, PrimaryButton } from "./visual";
import { useCallback, useEffect, useRef, useState } from "react";
import { useLaunchStatuses } from "./useLaunchStatuses";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { WorkInput, WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import type { ImportResult } from "../bindings/github.com/yumestk/shionari";
import { WorkDetail } from "./WorkDetail";
import { ImportView } from "./ImportView";
import { problem, WorkForm } from "./WorkForm";
import { categories, selectWorks, type Category, type Sort } from "./catalog";

import type { Status as LaunchStatus } from "../bindings/github.com/yumestk/shionari/internal/launch";
import { confirmedRecovery, launchPresentation, type RecoveryReview } from "./launchState";

function LaunchControl({ state, title, start, recheck, recover, busy, detailed = false }: {
  state?: LaunchStatus; title: string; start: () => void;
  recheck: () => void; recover: (review: RecoveryReview) => void;
  busy: boolean; detailed?: boolean;
}) {
  const display = launchPresentation(state);
  return <div className={detailed ? "launch-control launch-detail" : "launch-control"}>
    <PrimaryButton disabled={busy || !display.canStart} onClick={start} aria-label={`继续故事 ${title}`}>
      <span aria-hidden="true" className="play-icon" /> 继续故事
    </PrimaryButton>
    {!display.canStart && <span role="status" className="detail-launch-status">{display.label}</span>}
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

type View =
  | { kind: "grid" | "add" }
  | { kind: "detail" | "associate"; id: string }
  | { kind: "edit"; original: WorkSummary };

export type LibraryRequest = { kind: "add" } | { kind: "detail" | "edit"; id: string };

export function Library({ visible, request, onImportSaved }: {
  visible: boolean; request?: LibraryRequest; onImportSaved: (id?: string) => void;
}) {
  const [list, setList] = useState<WorkSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [readError, setReadError] = useState("");
  const [view, setView] = useState<View>({ kind: "grid" });
  const [category, setCategory] = useState<Category>("all");
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<Sort>("recent");
  const { launchStates, launchError, refreshLaunches } = useLaunchStatuses(visible, sort === "played" && view.kind === "grid");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ message: string; field?: string }>();
  const [status, setStatus] = useState("");
  const [review, setReview] = useState<RecoveryReview>();
  const [allExited, setAllExited] = useState(false);
  const [windowsRestarted, setWindowsRestarted] = useState(false);
  const recoveryDialog = useRef<HTMLDialogElement>(null);
  const [target, setTarget] = useState<WorkSummary>();
  const actionInFlight = useRef(false);
  const listRequest = useRef(0);
  const listRevision = useRef(0);
  const handledRequest = useRef<LibraryRequest | undefined>(undefined);
  const heading = useRef<HTMLHeadingElement>(null);
  const confirmation = useRef<HTMLDialogElement>(null);
  const selectedId = view.kind === "edit" ? view.original.id : "id" in view ? view.id : undefined;
  const current = selectedId === undefined ? undefined : list.find((work) => work.id === selectedId);
  const removed = selectedId !== undefined && !current;
  const selected = current ?? (view.kind === "edit" ? view.original : undefined);
  const sortable = sort === "played" ? list.map((work) => {
    const current = launchStates[work.id];
    return current ? { ...work, lastPlayedAtUtcMs: current.lastPlayedAtUtcMs } : work;
  }) : list;
  const results = selectWorks(sortable, query, category, sort);

  const reload = useCallback(async () => {
    const request = ++listRequest.current;
    setLoading(true);
    setReadError("");
    try {
      let revision: number;
      let works: WorkSummary[] | null;
      do {
        revision = listRevision.current;
        works = await Native.ListWorks();
        if (request !== listRequest.current) return;
      } while (revision !== listRevision.current);
      setList(works ?? []);
    } catch (failure) {
      if (request === listRequest.current) setReadError(problem(failure, "无法读取游戏库，请重试。").message);
    } finally {
      if (request === listRequest.current) setLoading(false);
    }
  }, []);

  useEffect(() => { void reload(); }, [reload]);
  useEffect(() => {
    if (visible) void refreshLaunches();
  }, [list, visible, refreshLaunches]);
  useEffect(() => {
    if (!visible || !request || request === handledRequest.current || busy) return;
    handledRequest.current = request;
    if (request.kind === "add") show(request);
    else open(request.id, request.kind);
  }, [request, visible, busy]);

  useEffect(() => {
    if (visible) {
      window.scrollTo(0, 0);
      heading.current?.focus({ preventScroll: true });
    }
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
    listRevision.current += 1;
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
      const work = await Native.GetWork(id);
      put(work);
      show(kind === "edit" ? { kind, original: work } : { kind, id });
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

  function imported(result: ImportResult, active: boolean) {
    if (!result.work) return;
    onImportSaved(active ? result.work.id : undefined);
    if (!active) {
      void reload();
      return;
    }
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

  function editImage(work: WorkSummary, kind: "cover" | "background", remove = false) {
    const label = kind === "cover" ? "封面" : "背景";
    void run(async () => {
      const action = kind === "cover"
        ? (remove ? Native.RemoveCover : Native.ChooseCover)
        : (remove ? Native.RemoveBackground : Native.ChooseBackground);
      const updated = await action(work.id);
      if (!updated) return;
      put(updated);
      setStatus(remove ? `已移除${label}。` : `已保存${label}。`);
    }, `无法更新${label}，请重试。`);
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
      listRevision.current += 1;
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
    <section hidden={!visible} className={`library-view library-${view.kind}`}
      aria-labelledby={view.kind === "detail" && selected ? "detail-title" : "library-heading"}>
      {view.kind === "grid" ? <div className="library-top">
        <div className="library-title">
          <h2 ref={heading} id="library-heading" tabIndex={-1}>游戏库</h2>
          {!loading && !readError && list.length > 0 && <span>{list.length} 部作品</span>}
        </div>
        <div className="row library-search" role="search" aria-label="查找作品">
          <input name="query" type="search" spellCheck={false} placeholder="搜索作品…" aria-label="按名称搜索"
            value={query} onChange={(event) => setQuery(event.target.value)} />
          <PrimaryButton disabled={loading || busy || Boolean(readError)} onClick={() => show({ kind: "add" })}>
            <span aria-hidden="true">＋</span> 添加作品
          </PrimaryButton>
        </div>
      </div> : (view.kind !== "detail" || removed) && <div className="page-heading">
        <h2 ref={heading} id="library-heading" tabIndex={-1}>{title}</h2>
      </div>}
      <p role="status" className="feedback">{status}</p>
      {launchError && (view.kind === "grid" || view.kind === "detail") && <div className="row">
        <p role="alert">{launchError}</p>
        <button type="button" onClick={() => void refreshLaunches()}>重试运行状态</button>
      </div>}
      {view.kind !== "edit" && <p role="alert" className="feedback">{error?.message}</p>}

      {removed && <div className="row">
        <p role="alert">这部作品已移除。</p>
        <button type="button" onClick={backToGrid}>返回游戏库</button>
      </div>}

      {view.kind === "grid" && (
        <>
          <div className="library-filters">
            <div className="row categories" role="group" aria-label="作品分类">
              {categories.map(([id, label]) => <button type="button" key={id} aria-pressed={category === id}
                onClick={() => setCategory(id)}>{label}</button>)}
            </div>
            <select className="compact-select" id="work-sort" aria-label="排序" name="sort" value={sort}
              onChange={(event) => {
                const order = event.target.value;
                setSort(order === "played" || order === "title" || order === "rating" ? order : "recent");
              }}>
              <option value="played">最近游玩</option><option value="recent">最近添加</option><option value="title">作品名称</option><option value="rating">个人评分</option>
            </select>
          </div>
          {loading ? <p role="status">正在读取游戏库…</p> : readError ? (
            <>
              <p role="alert">{readError}</p>
              <button type="button" onClick={() => void reload()}>重试读取</button>
            </>
          ) : <>
            {!results.length && <p role="status" className="result-count">
              {list.length === 0 ? "游戏库暂无作品。" : "没有符合条件的作品。"}
            </p>}
            {results.length > 0 && <ul className="work-grid" role="list">
              {results.map((work) => {
                const play = launchPresentation(launchStates[work.id]);
                const canStart = play.canStart && !busy && !launchError;
                return <li className="work-card" key={work.id}>
                  <button className="card-open" type="button" disabled={busy} onClick={() => open(work.id, "detail")}>
                    <Cover reference={work.coverRef} lazy />
                    <strong title={work.title}>{work.title}</strong>
                    {sort === "rating" && work.personalRating != null && <small className="archive-source" aria-label={`个人评分 ${(work.personalRating / 10).toFixed(1)}`}>{(work.personalRating / 10).toFixed(1)}</small>}
                  </button>
                  <div className="card-actions">
                    <button type="button" aria-disabled={!canStart} title={canStart ? "启动游戏" : play.label}
                      aria-label={canStart ? `启动游戏 ${work.title}` : `${work.title}：${play.label}`}
                      onClick={() => { if (canStart) start(work); }}>
                      <span className="play-icon" aria-hidden="true" />
                    </button>
                    <button type="button" aria-pressed={work.favorite} disabled={busy} title={work.favorite ? "取消收藏" : "收藏"}
                      aria-label={`${work.favorite ? "取消收藏" : "收藏"} ${work.title}`} onClick={() => toggleFavorite(work)}>
                      <span aria-hidden="true">{work.favorite ? "★" : "☆"}</span>
                    </button>
                  </div>
                </li>;
              })}
            </ul>}
          </>}
        </>
      )}

      {view.kind === "edit" && selected && (
        <WorkForm key={selected.id} work={selected} error={error} busy={busy} removed={removed} save={save}
          pathLocked={launchPresentation(launchStates[selected.id]).locked}
          cancel={() => show({ kind: "detail", id: selected.id })}>
          <fieldset className="edit-media">
            <legend>封面和背景</legend>
            <div className="edit-images">
              <Cover reference={selected.coverRef} />
              {selected.backgroundRef && <img src={`/${selected.backgroundRef}`} className="edit-background-preview"
                alt="自定义背景预览" onError={(event) => { event.currentTarget.hidden = true; }} key={selected.backgroundRef} />}
            </div>
            <div className="row">
              <button type="button" onClick={() => editImage(selected, "cover")}>{selected.coverRef ? "更换封面" : "添加封面"}</button>
              {selected.coverRef && <button type="button" onClick={() => editImage(selected, "cover", true)}>移除封面</button>}
              <button type="button" onClick={() => editImage(selected, "background")}>{selected.backgroundRef ? "更换高清背景" : "设置高清背景"}</button>
              {selected.backgroundRef && <button type="button" onClick={() => editImage(selected, "background", true)}>移除背景</button>}
            </div>
          </fieldset>
          <div className="row edit-secondary">
            <button type="button" onClick={() => show({ kind: "associate", id: selected.id })}>关联 VNDB</button>
            <button type="button" className="danger" disabled={launchPresentation(launchStates[selected.id]).locked || !!launchError}
              onClick={() => confirmDelete(selected)}>删除作品</button>
          </div>
        </WorkForm>
      )}

      {visible && (view.kind === "add" || (view.kind === "associate" && selected)) && (
        <ImportView key={selected?.id ?? "new"} work={selected} onSaved={imported}
          onOpen={(id) => open(id, "detail")}
          onCancel={() => selected ? show({ kind: "detail", id: selected.id }) : backToGrid()} />
      )}

      {visible && view.kind === "detail" && selected && (
        <WorkDetail key={selected.id} work={selected} busy={busy} headingRef={heading} saved={put}
          running={launchStates[selected.id]?.state === "running"}
          clockUnavailable={launchStates[selected.id]?.playClockUnavailable === true}
          back={backToGrid} edit={() => show({ kind: "edit", original: selected })} favorite={() => toggleFavorite(selected)}>
          <LaunchControl state={launchStates[selected.id]} title={selected.title} start={() => start(selected)}
            recheck={() => void refreshLaunches()} recover={showRecovery} busy={busy || Boolean(launchError)} detailed />
        </WorkDetail>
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
        <p id="delete-description">确定删除「{target?.title}」？应用中的档案、受管封面及背景、游玩历史和累计时长将移除。游戏本体、原始图片、存档和独立手记文件会保留。</p>
        <form method="dialog" className="row">
          <button value="cancel">保留作品</button>
          <button className="danger" value="delete">确认删除</button>
        </form>
      </dialog>
    </section>
  );
}
