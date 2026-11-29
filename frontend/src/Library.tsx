import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { WorkInput, WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import { categories, progressLabels, selectWorks, type Category, type Sort } from "./catalog";

function problem(error: unknown, fallback: string) {
  const cause = error instanceof Error ? error.cause : undefined;
  if (cause && typeof cause === "object" && "message" in cause && typeof cause.message === "string") {
    const field = "field" in cause && typeof cause.field === "string" ? cause.field : undefined;
    return { message: cause.message, field };
  }
  return { message: fallback };
}

function Cover({ reference, lazy = false }: { reference: string | null; lazy?: boolean }) {
  const [broken, setBroken] = useState<string | null>(null);
  return (
    <span className="cover">
      {reference && reference !== broken ? (
        <img src={`/${reference}`} alt="" loading={lazy ? "lazy" : "eager"} onError={() => setBroken(reference)} />
      ) : <span>无封面</span>}
    </span>
  );
}

function WorkForm({ work, busy, error, save, cancel }: {
  work?: WorkSummary;
  busy: boolean;
  error?: { message: string; field?: string };
  save: (input: WorkInput) => void;
  cancel: () => void;
}) {
  const [form, setForm] = useState<WorkInput>({
    title: work?.title ?? "",
    synopsis: work?.synopsis ?? "",
    launchPath: work?.launchPath ?? null,
    progress: work?.progress ?? "unplayed",
    favorite: work?.favorite ?? false,
  });
  const [clearedError, setClearedError] = useState<typeof error>();
  const formRef = useRef<HTMLFormElement>(null);
  const activeError = error !== clearedError ? error : undefined;

  useEffect(() => {
    if (error?.field && !busy) {
      const control = formRef.current?.elements.namedItem(error.field);
      if (control instanceof HTMLElement) control.focus();
    }
  }, [error, busy]);

  function fieldProps(field: keyof WorkInput) {
    const invalid = activeError?.field === field;
    return { "aria-invalid": invalid, "aria-describedby": invalid ? "form-feedback" : undefined };
  }

  function change<K extends keyof WorkInput>(field: K, value: WorkInput[K]) {
    setForm((current) => ({ ...current, [field]: value }));
    if (activeError?.field === field) setClearedError(error);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    save(form);
  }

  return (
    <form className="work-form" ref={formRef} aria-labelledby="library-heading" onSubmit={submit} noValidate>
      <fieldset disabled={busy}>
        <legend>作品档案</legend>
        <div className="field">
          <label htmlFor="title">作品名称（必填）</label>
          <input id="title" name="title" required {...fieldProps("title")}
            value={form.title} onChange={(event) => change("title", event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="synopsis">简介</label>
          <textarea id="synopsis" name="synopsis" rows={3} {...fieldProps("synopsis")}
            value={form.synopsis} onChange={(event) => change("synopsis", event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="launchPath">启动路径（可选）</label>
          <input id="launchPath" name="launchPath" spellCheck={false} {...fieldProps("launchPath")}
            value={form.launchPath ?? ""} onChange={(event) => change("launchPath", event.target.value || null)} />
        </div>
        <div className="field">
          <label htmlFor="progress">游玩进度</label>
          <select id="progress" name="progress" {...fieldProps("progress")}
            value={form.progress} onChange={(event) => change("progress", event.target.value)}>
            {Object.entries(progressLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </div>
        <div className="row checkbox">
          <input id="favorite" name="favorite" type="checkbox" checked={form.favorite}
            onChange={(event) => change("favorite", event.target.checked)} />
          <label htmlFor="favorite">收藏</label>
        </div>
        <div className="row">
          <button type="submit">{busy ? "正在保存…" : "保存作品"}</button>
          <button type="button" onClick={cancel}>取消编辑</button>
        </div>
      </fieldset>
      <p role="alert" id="form-feedback">{activeError?.message}</p>
    </form>
  );
}

type View = { kind: "grid" | "add" } | { kind: "detail" | "edit"; id: string };

export function Library({ visible }: { visible: boolean }) {
  const [list, setList] = useState<WorkSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [readError, setReadError] = useState("");
  const [view, setView] = useState<View>({ kind: "grid" });
  const [category, setCategory] = useState<Category>("all");
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<Sort>("recent");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ message: string; field?: string }>();
  const [status, setStatus] = useState("");
  const [target, setTarget] = useState<WorkSummary>();
  const actionInFlight = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const confirmation = useRef<HTMLDialogElement>(null);
  const selected = "id" in view ? list.find((work) => work.id === view.id) : undefined;
  const results = selectWorks(list, query, category, sort);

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

  useEffect(() => { void reload(); }, [reload]);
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
      const work = selected ? await Native.UpdateWork(selected.id, input) : await Native.CreateWork(input);
      put(work);
      show({ kind: "detail", id: work.id });
      setStatus(selected ? "已保存作品。" : "已添加作品。");
    }, "保存结果未确认。请回到游戏库刷新后核对。");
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
    : view.kind === "detail" ? selected?.title ?? "作品详情" : "游戏库";

  return (
    <section hidden={!visible} aria-labelledby="library-heading">
      <div className="page-heading row">
        <h2 ref={heading} id="library-heading" tabIndex={-1}>{title}</h2>
        {view.kind === "grid" && <button type="button" disabled={loading || busy || Boolean(readError)}
          onClick={() => show({ kind: "add" })}>添加作品</button>}
        {view.kind !== "grid" && <button type="button" disabled={busy}
          onClick={backToGrid}>返回游戏库</button>}
      </div>
      <p role="status" className="feedback">{status}</p>
      {view.kind !== "add" && view.kind !== "edit" && <p role="alert" className="feedback">{error?.message}</p>}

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
                onChange={(event) => setSort(event.target.value === "title" ? "title" : "recent")}>
                <option value="recent">最近添加</option>
                <option value="title">作品名称</option>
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
                <div className="row card-actions">
                  <button type="button" aria-pressed={work.favorite} disabled={busy}
                    aria-label={`收藏 ${work.title}`} onClick={() => toggleFavorite(work)}>收藏</button>
                  <button type="button" aria-label={`编辑 ${work.title}`} disabled={busy}
                    onClick={() => open(work.id, "edit")}>编辑</button>
                  <details>
                    <summary aria-label={`${work.title} 的更多操作`}>更多</summary>
                    <button type="button" disabled={busy} onClick={() => confirmDelete(work)}>删除作品</button>
                  </details>
                </div>
              </li>)}
            </ul>}
          </>}
        </>
      )}

      {(view.kind === "add" || (view.kind === "edit" && selected)) && (
        <WorkForm key={selected?.id ?? "new"} work={selected} error={error} busy={busy} save={save}
          cancel={() => show(selected ? { kind: "detail", id: selected.id } : { kind: "grid" })} />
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
            </dl>
          </div>
          <div className="row detail-actions">
            <button type="button" disabled={busy} onClick={() => show({ kind: "edit", id: selected.id })}>编辑作品</button>
            <button type="button" disabled={busy} onClick={() => toggleFavorite(selected)}>
              {selected.favorite ? "取消收藏" : "收藏作品"}
            </button>
            <button type="button" disabled={busy} onClick={() => confirmDelete(selected)}>删除作品</button>
          </div>
        </>
      )}

      <dialog ref={confirmation} aria-labelledby="delete-title" aria-describedby="delete-description"
        onClose={deleteIfConfirmed}>
        <h1 id="delete-title">删除作品档案</h1>
        <p id="delete-description">确定删除「{target?.title}」？应用中的档案和受管封面将移除，游戏本体、原始图片和存档会保留。</p>
        <form method="dialog" className="row">
          <button value="cancel">保留作品</button>
          <button className="danger" value="delete">确认删除</button>
        </form>
      </dialog>
    </section>
  );
}
