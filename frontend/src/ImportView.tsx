import { Cover } from "./visual";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native, type DuplicateWork, type EXESelection, type ImportResult } from "../bindings/github.com/yumestk/shionari";
import type { VNDBMetadata, WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import type { Candidate, Detail } from "../bindings/github.com/yumestk/shionari/internal/vndb";
import { LatestRequest } from "./latest";
import { problem, WorkForm } from "./WorkForm";

export function VNDBFields({ value }: { value: VNDBMetadata }) {
  return <>
    <dt>资料来源</dt><dd>VNDB · {value.id}</dd>
    <dt>原文标题</dt><dd>{value.originalTitle || "未收录"}</dd>
    <dt>别名</dt><dd>{value.aliases?.join("、") || "未收录"}</dd>
    <dt>开发商</dt><dd>{value.developers?.join("、") || "未收录"}</dd>
    <dt>发行日期</dt><dd>{value.released === "TBA" ? "待定" : value.released || "未收录"}</dd>
  </>;
}

function DuplicateWarning({ matches, onOpen }: { matches: DuplicateWork[]; onOpen: (id: string) => void }) {
  if (matches.length === 0) return null;
  return <aside className="import-warning" aria-label="可能重复的启动路径">
    <p>此启动路径可能已添加。可以打开已有作品，或在保存时确认继续添加。</p>
    <ul>
      {matches.map((entry) => <li key={entry.id}>
        <button type="button" onClick={() => onOpen(entry.id)}>打开已有作品「{entry.title}」</button>
      </li>)}
    </ul>
  </aside>;
}

export function ImportView({ work, onSaved, onOpen, onCancel }: {
  work?: WorkSummary;
  onSaved: (result: ImportResult, active: boolean) => void;
  onOpen: (id: string) => void;
  onCancel: () => void;
}) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Candidate[]>();
  const [selection, setSelection] = useState<EXESelection>();
  const [detail, setDetail] = useState<Detail>();
  const [editing, setEditing] = useState(false);
  const [cover, setCover] = useState(false);
  const [useTitle, setUseTitle] = useState(false);
  const [useSynopsis, setUseSynopsis] = useState(false);
  const [pending, setPending] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<{ message: string; field?: string }>();
  const [duplicates, setDuplicates] = useState<DuplicateWork[]>([]);
  const [allowDuplicate, setAllowDuplicate] = useState(false);
  const network = useRef(new LatestRequest());
  const picking = useRef(false);
  const committing = useRef(false);
  const mounted = useRef(true);
  const review = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    mounted.current = true;
    const active = network.current;
    return () => { mounted.current = false; active.cancel(); };
  }, []);

  useEffect(() => {
    if (editing) review.current?.focus();
  }, [editing]);

  function changeQuery(next: string) {
    network.current.cancel();
    setQuery(next);
    setResults(undefined);
    setPending("");
    setError(undefined);
  }

  async function search(term: string) {
    setError(undefined);
    setResults(undefined);
    setPending("正在查询 VNDB…");
    const request = Native.SearchVNDB(term);
    const current = network.current.track(request);
    try {
      const candidates = await request;
      if (current()) setResults(candidates ?? []);
    } catch (failure) {
      if (current()) setError(problem(failure, "无法查询 VNDB。可继续手动添加。"));
    } finally {
      if (current()) setPending("");
    }
  }

  async function chooseCandidate(id: string) {
    setError(undefined);
    setPending("正在读取候选资料…");
    const request = Native.LookupVNDB(id);
    const current = network.current.track(request);
    try {
      const value = await request;
      if (!current()) return;
      setDetail(value);
      setCover(!work && value.hasCover);
      setUseTitle(false);
      setUseSynopsis(false);
      setEditing(true);
    } catch (failure) {
      if (current()) setError(problem(failure, "无法读取候选资料。可选择其他候选。"));
    } finally {
      if (current()) setPending("");
    }
  }

  async function inspect(choose: () => PromiseLike<EXESelection | null>) {
    if (picking.current) return;
    picking.current = true;
    setError(undefined);
    try {
      const value = await choose();
      if (!value || !mounted.current) return;
      setSelection(value);
      setDuplicates(value.duplicates ?? []);
      setAllowDuplicate(false);
      changeQuery(value.hints.query);
      if (value.hints.query) void search(value.hints.query);
    } catch (failure) {
      if (mounted.current) setError(problem(failure, "无法读取所选 EXE。"));
    } finally {
      picking.current = false;
    }
  }

  useEffect(() => {
    if (work || editing) return;
    return Events.On("import:exe-drop", ({ data }) => {
      if (!Array.isArray(data) || data.length !== 1 || typeof data[0] !== "string") {
        setError({ message: "请一次拖入一个 EXE 文件。" });
        return;
      }
      void inspect(() => Native.InspectEXE(data[0]));
    });
  }, [work, editing]);

  function openManual() {
    network.current.cancel();
    setDetail(undefined);
    setError(undefined);
    setPending("");
    setEditing(true);
  }

  function backToSearch() {
    setEditing(false);
    setError(undefined);
    setAllowDuplicate(false);
  }

  async function persist(save: () => PromiseLike<ImportResult>) {
    if (committing.current) return;
    committing.current = true;
    setSaving(true);
    setError(undefined);
    try {
      const result = await save();
      if (result.work) {
        onSaved(result, mounted.current);
      } else if (mounted.current) {
        setDuplicates(result.duplicates ?? []);
        setError({ message: "请先选择打开已有作品，或勾选仍然添加后再保存。", field: "launchPath" });
      }
    } catch (failure) {
      if (mounted.current) setError(problem(failure, "保存结果未确认。请返回游戏库核对。"));
    } finally {
      committing.current = false;
      setSaving(false);
    }
  }

  function submitSearch(event: FormEvent) {
    event.preventDefault();
    void search(query);
  }

  if (editing && work && detail) {
    return <section className="import-review" aria-labelledby="import-review">
      <h3 ref={review} id="import-review" tabIndex={-1}>确认关联资料</h3>
      <dl><VNDBFields value={detail.metadata} /></dl>
      <p>可勾选要替换的字段。游玩进度、收藏和启动路径会保留。</p>
      <form onSubmit={(event) => {
        event.preventDefault();
        void persist(() => Native.LinkVNDB(work.id, detail.ticket, useTitle, useSynopsis, cover));
      }}>
        <fieldset disabled={saving}>
          <legend>应用到「{work.title}」</legend>
          <div className="import-option">
            <label><input type="checkbox" checked={useTitle} onChange={(e) => setUseTitle(e.target.checked)} /> 替换标题</label>
            <p>当前：{work.title}</p><p>来自 VNDB：{detail.title}</p>
          </div>
          <div className="import-option">
            <label><input type="checkbox" checked={useSynopsis} onChange={(e) => setUseSynopsis(e.target.checked)} /> 替换简介</label>
            <p className="synopsis">当前：{work.synopsis || "无"}</p>
            <p className="synopsis">来自 VNDB：{detail.synopsis || "无"}</p>
          </div>
          {detail.hasCover && <label className="import-option">
            <input type="checkbox" checked={cover} onChange={(e) => setCover(e.target.checked)} /> {work.coverRef ? "替换现有封面" : "下载封面"}
          </label>}
          <div className="row">
            <button type="submit">{saving ? "正在保存…" : "确认关联"}</button>
            <button type="button" onClick={backToSearch}>返回匹配</button>
            <button type="button" onClick={onCancel}>取消关联</button>
          </div>
        </fieldset>
      </form>
      <p role="alert">{error?.message}</p>
    </section>;
  }

  if (editing) {
    return <section className="import-review" aria-labelledby="import-review">
      <h3 ref={review} id="import-review" tabIndex={-1}>{detail ? "确认导入资料" : "手动添加"}</h3>
      {detail && <dl><VNDBFields value={detail.metadata} /></dl>}
      <DuplicateWarning matches={duplicates} onOpen={onOpen} />
      <WorkForm work={{ title: detail?.title ?? selection?.hints.query, synopsis: detail?.synopsis, launchPath: selection?.hints.path }}
        busy={saving} error={error} saveLabel={detail ? "确认导入" : "保存作品"} cancelLabel="返回匹配"
        pathChanged={() => { setAllowDuplicate(false); setDuplicates([]); }} cancel={backToSearch}
        save={(input) => void persist(() => Native.SaveImport(input, detail?.ticket ?? "", cover, allowDuplicate))}>
        {detail?.hasCover && <label className="import-option">
          <input type="checkbox" checked={cover} onChange={(e) => setCover(e.target.checked)} /> 下载 VNDB 封面
        </label>}
        {duplicates.length > 0 && <label className="import-option">
          <input type="checkbox" checked={allowDuplicate} onChange={(e) => setAllowDuplicate(e.target.checked)} /> 仍然添加独立记录
        </label>}
      </WorkForm>
      <button type="button" disabled={saving} onClick={onCancel}>取消导入</button>
    </section>;
  }

  return <div className="import-view">
    {!work && <>
      <div id="exe-drop" data-file-drop-target className="exe-drop">
        <p>选择或拖入一个 EXE 文件。应用会用目录名或文件名线索查询 VNDB，仅发送搜索词。</p>
        <button type="button" onClick={() => void inspect(Native.ChooseEXE)}>选择本地 EXE</button>
        {selection && <div className="row">
          <span>当前路径：{selection.hints.path}</span>
          <button type="button" onClick={() => {
            setSelection(undefined);
            setDuplicates([]);
            setAllowDuplicate(false);
            changeQuery("");
          }}>清除路径</button>
        </div>}
        {selection && !selection.hints.query && <p>没有可用的名称线索，可以手动搜索。</p>}
      </div>
      <DuplicateWarning matches={duplicates} onOpen={onOpen} />
    </>}

    <form className="import-search" role="search" aria-label="搜索 VNDB" onSubmit={submitSearch}>
      <label htmlFor="vndb-search">作品名称或 VNDB ID</label>
      <div className="row">
        <input id="vndb-search" name="vndb-search" type="search" required maxLength={160}
          spellCheck={false} value={query} onChange={(e) => changeQuery(e.target.value)} />
        <button type="submit">搜索 VNDB</button>
        {pending && <button type="button" onClick={() => {
          network.current.cancel();
          setPending("");
        }}>取消查询</button>}
      </div>
    </form>
    <p role="status">{pending || (results?.length === 0 ? "暂无匹配。可修改搜索词或手动添加。" : "")}</p>
    <p role="alert">{error?.message}</p>
    {!!results?.length && <ul className="vndb-candidates" aria-label="VNDB 候选">
      {results.map((item) => <li key={item.id}>
        <Cover reference={item.preview ? item.preview.slice(1) : null} lazy />
        <div>
          <strong>{item.title}</strong>
          {item.originalTitle && item.originalTitle !== item.title && <div>{item.originalTitle}</div>}
          <p>{[item.developers?.join("、"), item.year].filter(Boolean).join(" · ") || "开发商和年份未收录"}</p>
          <button type="button" onClick={() => void chooseCandidate(item.id)} aria-label={`选择 ${item.title}`}>选择此作品</button>
        </div>
      </li>)}
    </ul>}
    <div className="row">
      {!work && <button type="button" onClick={openManual}>手动添加</button>}
      <button type="button" onClick={onCancel}>{work ? "取消关联" : "取消导入"}</button>
    </div>
  </div>;
}
