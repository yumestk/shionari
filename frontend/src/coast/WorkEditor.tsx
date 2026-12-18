import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native, type EXESelection } from "../../bindings/github.com/yumestk/shionari";
import type { WorkInput, WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { progressLabels } from "../catalog";
import { ImportView } from "../ImportView";
import { problem } from "../WorkForm";
import { Artwork } from "./Artwork";
import { preferences } from "./preferences";
import "./editor.css";

type Props = {
  work: WorkSummary;
  focusPath?: boolean;
  amber?: boolean;
  locked: boolean;
  launchError: string;
  removed: boolean;
  updated: (work: WorkSummary) => void;
  close: (work?: WorkSummary) => void;
  deleted: () => void;
};

function fields({title, synopsis, launchPath, favorite, progress}: WorkInput): WorkInput {
  return { title, synopsis, launchPath, favorite, progress };
}

let checkEditor: (() => boolean) | undefined;

export function editorReadyToClose() {
  return checkEditor?.() ?? true;
}

export function WorkEditor({ work, focusPath, amber, locked, removed, launchError, updated, close, deleted }: Props) {
  const modal = useRef<HTMLDialogElement>(null);
  const style = (amber ?? preferences().amber) ? "amber" : "surf";
  const [page, setPage] = useState<"edit" | "associate" | "delete">("edit");
  const [original, setOriginal] = useState(() => fields(work));
  const [draft, setDraft] = useState(original);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState<{message:string; field?:string}>();
  const [duplicate, setDuplicate] = useState("");
  const [allowDuplicate, setAllowDuplicate] = useState(false);
  const pending = useRef(false);
  const pathLocked = locked || !!launchError;
  const disabled = !!busy || removed;
  const path = draft.launchPath === original.launchPath ? original.launchPath :
    draft.launchPath?.trim().replace(/^"(.+)"$/, "$1") || null;
  const mediaBusy = page !== "edit" || disabled;

  useLayoutEffect(() => {
    const dialog = modal.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  useLayoutEffect(() => {
    if (removed) return;
    const selector = page === "delete" ? ".keep-work" : page === "associate" ? "input" :
      focusPath ? "[name=launchPath]" : "[name=title]";
    modal.current?.querySelector<HTMLElement>(selector)?.focus({preventScroll:true});
  }, [page, focusPath, removed]);
  useEffect(() => {
    if (error?.field && !busy) modal.current?.querySelector<HTMLElement>('[name="' + error.field + '"]')?.focus();
  }, [error, busy]);

  useLayoutEffect(() => {
    checkEditor = () => {
      if (pending.current || modal.current?.querySelector(".import-review fieldset:disabled")) return false;
      if ((Object.keys(original) as (keyof WorkInput)[]).some(key => draft[key] !== original[key])) {
        setError({message:"作品有未保存的修改，请先保存或取消编辑，再关闭窗口。"});
        return false;
      }
      return true;
    };
    return () => { checkEditor = undefined; };
  });

  function switchPage(next: typeof page) {
    setError(undefined);
    setNotice("");
    setPage(next);
  }

  function cancel() {
    if (pending.current || modal.current?.querySelector(".import-review fieldset:disabled")) return;
    if (page !== "edit" && !removed) switchPage("edit");
    else close();
  }

  async function run(label:string, action:() => Promise<void>) {
    if (pending.current || removed) return;
    pending.current = true;
    setBusy(label);
    setNotice("");
    setError(undefined);
    try { await action(); }
    catch (failure) { setError(problem(failure, "操作未完成，请重试。")); }
    finally { pending.current = false; setBusy(""); }
  }

  function change(patch: Partial<WorkInput>) {
    setDraft(prev => ({...prev, ...patch}));
    if ("launchPath" in patch) { setDuplicate(""); setAllowDuplicate(false); }
    setError(undefined);
    setNotice("");
  }

  function duplicateTitle(result:EXESelection) {
    return result.duplicates?.find(entry => entry.id !== work.id)?.title ?? "";
  }

  function choosePath(choose:() => PromiseLike<EXESelection | null>) {
    if (pathLocked || page !== "edit") return;
    void run("正在检查启动文件…", async () => {
      const result = await choose();
      if (!result) return;
      change({ launchPath: result.hints.path });
      setDuplicate(duplicateTitle(result));
    });
  }
  useEffect(() => {
    if (pathLocked || disabled || page !== "edit") return;
    return Events.On("import:exe-drop", ({data}) => {
      if (Array.isArray(data) && data.length === 1 && typeof data[0] === "string") {
        choosePath(() => Native.InspectEXE(data[0]));
      } else setError({field:"launchPath", message:"请一次拖入一个 EXE 文件。"});
    });
  });

  async function finish(next:WorkSummary) {
    const dialog = modal.current!;
    if (dialog.closest('[data-motion]')?.getAttribute("data-motion") !== "off" &&
        !matchMedia("(prefers-reduced-motion: reduce)").matches) {
      const motion = dialog.animate([{opacity:1}, {opacity:0,transform:"translateY(13px) scale(.986)"}],
        {duration:220, easing:"ease-in", fill:"forwards"});
      await motion.finished.catch(() => {});
    }
    close(next);
  }

  function save() {
    void run("正在保存…", async () => {
      if (pathLocked && path !== original.launchPath) {
        setError({field:"launchPath", message:"启动路径暂时只读，请等运行状态恢复后再保存。"});
        return;
      }
      if (path && path !== original.launchPath) {
        const other = duplicateTitle(await Native.InspectEXE(path));
        if (other && (!allowDuplicate || other !== duplicate)) {
          setDuplicate(other);
          setAllowDuplicate(false);
          return;
        }
      }
      const live = await Native.GetWork(work.id);
      const patch = {...draft, launchPath:path};
      const keys = (Object.keys(original) as (keyof WorkInput)[]).filter(key => patch[key] !== original[key]);
      if (live.createdAtUtcMs !== work.createdAtUtcMs || keys.some(key => live[key] !== original[key] && live[key] !== patch[key])) {
        setError({message:"另一窗口修改了同一项，请保留草稿并重新打开作品。"});
        return;
      }
      const changes = Object.fromEntries(keys.map(key => [key, patch[key]]));
      await finish(keys.length ? await Native.UpdateWork(work.id, {...fields(live), ...changes}) : live);
    });
  }

  function image(kind:"cover" | "background", remove = false) {
    const label = kind === "cover" ? "封面" : "背景";
    const action = kind === "cover" ? (remove ? Native.RemoveCover : Native.ChooseCover)
      : (remove ? Native.RemoveBackground : Native.ChooseBackground);
    void run("正在更新" + label + "…", async () => {
      const next = await action(work.id);
      if (next) {
        updated(next);
        setNotice(label + (remove ? "已移除。" : "已保存。"));
      }
    });
  }

  const preview = {...work, title:draft.title.trim() || work.title};
  return <dialog ref={modal} className="coast work-editor" data-style={style} aria-labelledby="edit-heading"
    onCancel={event => { event.preventDefault(); cancel(); }}>
    <div className="edit-leaf">
      <aside className="edit-jacket">
        {work.backgroundRef && <div className="jacket-back"><Artwork work={work} wide /></div>}
        <div className="jacket-mark">Shionari <span>✦　{work.id.padStart(3,"0")}</span></div>
        <div className="jacket-book"><Artwork work={preview} /></div>
        <fieldset className="jacket-art" disabled={mediaBusy}>
          <div>
            <button type="button" onClick={() => image("cover")}>{work.coverRef ? "更换封面" : "添加封面"}</button>
            {work.coverRef && <button className="remove-art" title="移除封面" aria-label="移除封面" onClick={() => image("cover",true)}>×</button>}
          </div>
          <div>
            <button type="button" onClick={() => image("background")}>{work.backgroundRef ? "更换背景" : "设置背景"}</button>
            {work.backgroundRef && <button className="remove-art" title="移除背景" aria-label="移除背景" onClick={() => image("background",true)}>×</button>}
          </div>
          <small>图片更改会立即保存</small>
        </fieldset>
      </aside>
      <div className="edit-paper">
        <header>
          <h2 id="edit-heading">{page === "delete" ? "删除作品档案" : page === "associate" ? "关联 VNDB 资料" :
            focusPath ? "设置启动路径" : "编辑作品"}</h2>
          <span className="edit-star" aria-hidden="true">✦</span>
          <button className="edit-x" type="button" aria-label="关闭编辑" disabled={!!busy} onClick={cancel}>×</button>
        </header>
        {removed && <div className="editor-missing">
          <span role="alert">这部作品已移除。</span><button onClick={() => close()}>返回游戏库</button>
        </div>}
        {page === "associate" && !removed ? <div className="edit-scroll edit-link import-popup">
          <ImportView work={work} onCancel={cancel} onOpen={cancel}
            onSaved={result => {
              if (!result.work) return;
              const next = result.work;
              setOriginal(prev => ({ ...prev, title:next.title, synopsis:next.synopsis }));
              setDraft(prev => ({ ...prev, title:next.title, synopsis:next.synopsis }));
              updated(next);
              switchPage("edit");
              setNotice(result.coverWarning || "已关联 VNDB 资料。");
            }}/>
        </div> : page === "delete" && !removed ? <div className="edit-scroll edit-remove">
          <h3>确定删除「{work.title}」？</h3>
          <p>这会移除档案、受管封面及背景、游玩历史和累计时长。游戏本体、原始图片、存档和独立手记文件会保留。</p>
          <div className="row">
            <button className="keep-work" onClick={cancel} disabled={disabled}>保留作品</button>
            <button className="danger" disabled={disabled || pathLocked}
              onClick={() => void run("正在移除…", async () => { await Native.DeleteWork(work.id); deleted(); })}>确认删除</button>
          </div>
        </div> : <form className="edit-form" noValidate onSubmit={event => { event.preventDefault(); save(); }}>
          <fieldset className="edit-scroll" disabled={disabled}>
            <div className="edit-fields">
              <div className="edit-path" id="exe-drop" data-file-drop-target>
                <label htmlFor="edit-path">启动文件 <small>可选</small></label>
                <div className="edit-file">
                  <input id="edit-path" name="launchPath" spellCheck={false} readOnly={pathLocked}
                    placeholder="拖入 .exe 文件或粘贴完整路径" value={draft.launchPath ?? ""}
                    aria-invalid={error?.field === "launchPath"} onChange={e => change({launchPath:e.target.value || null})}/>
                  <button type="button" className="browse-exe" disabled={pathLocked} onClick={() => choosePath(Native.ChooseEXE)}>
                    <svg width="18" height="18" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round"><path d="M3 17V5h7l2 3h9v4M2 19l3-8h17l-3 8Z"/></svg>选择 EXE
                  </button>
                </div>
                {pathLocked && <small>{launchError || "游戏启动或跟踪占位期间，启动路径只读。"}</small>}
                {duplicate && <label className="edit-duplicate">
                  <input type="checkbox" checked={allowDuplicate} onChange={e => setAllowDuplicate(e.target.checked)}/>
                  与「{duplicate}」使用同一启动文件，仍然保存
                </label>}
              </div>
              <div>
                <label htmlFor="edit-title">作品名称 <small>必填</small></label>
                <input id="edit-title" name="title" value={draft.title} required aria-invalid={error?.field === "title"}
                  onChange={e => change({title:e.target.value})}/>
              </div>
              <div>
                <label htmlFor="edit-synopsis">简介</label>
                <textarea id="edit-synopsis" name="synopsis" value={draft.synopsis} rows={3}
                  placeholder="写下故事的开端…" onChange={e => change({synopsis:e.target.value})}/>
              </div>
              <div className="edit-state">
                <div role="group" aria-label="游玩进度">
                  {Object.entries(progressLabels).map(([value,label]) => <button key={value} type="button"
                    aria-pressed={draft.progress === value} onClick={() => change({progress:value})}>{label}</button>)}
                </div>
                <button type="button" className="edit-heart" aria-pressed={draft.favorite}
                  onClick={() => change({favorite:!draft.favorite})}>{draft.favorite ? "♥ 已收藏" : "♡ 收藏"}</button>
              </div>
            </div>
          </fieldset>
          <footer>
            <button type="button" disabled={disabled} onClick={() => {
              if (draft.title !== original.title || draft.synopsis !== original.synopsis) {
                setError({message:"请先保存修改过的名称或简介，再关联 VNDB。"});
              } else switchPage("associate");
            }}>关联 VNDB</button>
            <button type="button" className="danger" disabled={disabled || pathLocked} onClick={() => switchPage("delete")}>删除作品</button>
            <button type="button" className="edit-cancel" aria-label="取消编辑" disabled={!!busy} onClick={cancel}>取消</button>
            <button className="coast-primary" type="submit" disabled={disabled}>保存作品</button>
          </footer>
        </form>}
        {error ? <div className="edit-feedback" role="alert">{error.message}</div> :
          (busy || notice) && <div className="edit-feedback" role="status">{busy || notice}</div>}
      </div>
    </div>
  </dialog>;
}
