import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { App as Native } from "../../bindings/github.com/yumestk/shionari";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { AppearanceWrites, type AppearanceStatus } from "../appearance";
import { progressLabels } from "../catalog";
import { EditArchive, type ArchiveEditor } from "../PersonalArchive";
import { usePlayHistory } from "../PlayHistory";
import { civilLabel, localDate } from "../personal";
import { summaryDuration } from "../playDisplay";
import { duration, playDate } from "../playFormat";
import { problem } from "../WorkForm";
import { Duration } from "./Duration";
import { Artwork } from "./Artwork";
import { Stamp } from "./Memories";
import { readNote, saveNote, setProgress } from "./journalApi";
import "./journal.css";

type JournalProps = {
  work: WorkSummary;
  origin: DOMRect | null;
  windowClosing?: boolean;
  playLabel: string;
  playBusy: boolean;
  settingPath: boolean;
  clockUnavailable: boolean;
  saved: (work: WorkSummary) => void;
  close: () => void;
  manage: () => void;
  play: () => void;
  sound: (name: "open" | "close" | "tap" | "save") => void;
};

let activeFlush: (() => Promise<boolean>) | undefined;

export async function flushJournal() {
  return activeFlush ? activeFlush() : true;
}

function useNote(work: WorkSummary) {
  const [draft, setDraft] = useState<string>();
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [status, setStatus] = useState<AppearanceStatus>();
  const expected = useRef("");
  const composing = useRef(false);
  const [writes] = useState(() => new AppearanceWrites<string>(async value => {
    await saveNote(work, expected.current, value);
    expected.current = value;
  }, setStatus));

  useEffect(() => {
    let active = true;
    setError("");
    void readNote(work).then(value => {
      if (!active) return;
      expected.current = value;
      setDraft(value);
    }, failure => {
      if (active) setError(problem(failure, "无法读取手记。").message);
    });
    return () => { active = false; };
  }, [work.id, attempt]);

  function input(value: string) {
    setDraft(value);
    if (!composing.current) writes.change(value);
  }

  async function flush() {
    if (composing.current) return false;
    return writes.flush();
  }

  return { draft, error, status, input, flush, composing, retry: () => setAttempt(a => a + 1) };
}

function slide(element: HTMLElement, frames: Keyframe[], duration: number, fill: FillMode = "none") {
  const still = element.closest('[data-motion="off"]');
  return element.animate(frames, { duration: still ? 0 : duration, easing: "cubic-bezier(.18,.82,.24,1)", fill });
}

function flight(source: DOMRect | null, target: DOMRect) {
  if (!source || !source.width || !source.height || !target.width || !target.height ||
    source.bottom < 0 || source.top > innerHeight || source.left > innerWidth || source.right < 0) return;
  return `translate(${source.x - target.x}px,${source.y - target.y}px) scale(${source.width / target.width},${source.height / target.height})`;
}

function useBookMotion({ origin, sound, close, work }: JournalProps) {
  const modal = useRef<HTMLDialogElement>(null);
  const cover = useRef<HTMLDivElement>(null);
  const paper = useRef<HTMLElement>(null);
  const page = useRef<HTMLDivElement>(null);
  const [tab, setTab] = useState(0);
  const previous = useRef(0);

  useLayoutEffect(() => {
    const sheet = modal.current!;
    const book = cover.current!;
    sheet.showModal();
    const from = flight(origin, book.getBoundingClientRect());
    slide(book, [{ transform: from ?? "translate(34vw,-9vh) rotate(14deg)", opacity: from ? 1 : .1 }, {}], 490);
    const shelf = sheet.closest('[data-scene="library"]');
    slide(paper.current!, [{ opacity: 0, transform: shelf ? "perspective(1200px) rotateY(-78deg)" : "translateX(48px)" }, {}], 500);
    sound("open");
    return () => sheet.close();
  }, []);

  useLayoutEffect(() => {
    const body = page.current!;
    const dir = tab > previous.current ? 1 : -1;
    previous.current = tab;
    const paper = body.closest('[data-style="amber"], [data-scene="library"]');
    const transform = paper ? `perspective(780px) rotateY(${dir * 13}deg) translateX(${dir * 14}px)` : `translateX(${dir * 32}px)`;
    slide(body, [{ opacity: 0, transform }, {}], paper ? 440 : 315);
  }, [tab]);

  function fold() {
    const sheet = modal.current!;
    const book = cover.current!;
    const start = (element: HTMLElement) => {
      const { transform, opacity } = getComputedStyle(element);
      element.getAnimations().forEach(animation => animation.cancel());
      return { transform, opacity };
    };
    const current = start(book);
    const scene = sheet.closest('[data-scene="library"], [data-scene="moon"]');
    const anchor = scene?.querySelector(`[data-origin="${work.id}"]`);
    const to = flight(scene ? anchor?.getBoundingClientRect() ?? null : origin, book.getBoundingClientRect());
    sound("close");
    sheet.classList.add("folding");
    slide(paper.current!, [start(paper.current!), { transform: "translateX(28px)", opacity: 0 }], 340, "forwards");
    const motion = slide(book, [current, {
      transform: to ?? "translateX(36vw) rotate(13deg)", opacity: to ? 1 : 0,
    }], 350, "forwards");
    motion.onfinish = () => close();
  }

  return { modal, cover, paper, page, tab, setTab, fold };
}

export function Journal(props: JournalProps) {
  const { work, saved, sound, manage, play, windowClosing, playLabel, clockUnavailable } = props;
  const { modal, cover, paper, page, tab, setTab, fold } = useBookMotion(props);
  const note = useNote(work);
  const [editor, setEditor] = useState<ArchiveEditor>();
  const [failure, setFailure] = useState("");
  const [discarding, setDiscarding] = useState(false);
  const [busy, setBusy] = useState(false);
  const updating = useRef<Promise<boolean>>();
  const exiting = useRef(false);
  const [leaving, setLeaving] = useState(false);
  const backdrop = useRef(false);
  const byline = [work.vndb?.developers?.join("、"), work.vndb?.released?.slice(0, 4)].filter(Boolean).join("　/　");

  async function flush(discard = false) {
    if (editor) return false;
    if (updating.current && !await updating.current) return false;
    return discard || note.flush();
  }

  useLayoutEffect(() => {
    activeFlush = async () => {
      const ok = await flush();
      if (!ok && editor) setFailure("请先完成或取消档案编辑，再关闭窗口。");
      if (!ok && note.composing.current) setFailure("请先完成文字输入，再关闭窗口。");
      return ok;
    };
    return () => { activeFlush = undefined; };
  });

  async function leave(next: () => void, discard = false, overlay = false) {
    if (windowClosing || editor || exiting.current) return;
    exiting.current = true;
    setLeaving(true);
    if (!await flush(discard)) {
      exiting.current = false;
      setLeaving(false);
      return;
    }
    next();
    if (overlay) {
      exiting.current = false;
      setLeaving(false);
    }
  }

  function update(change: () => PromiseLike<WorkSummary>) {
    if (updating.current || exiting.current) return;
    setBusy(true);
    setFailure("");
    updating.current = Promise.resolve().then(change).then(next => {
      saved(next);
      sound("save");
      return true;
    }).catch(failure => {
      setFailure(problem(failure, "无法更新作品，请重试。").message);
      return false;
    }).finally(() => {
      updating.current = undefined;
      setBusy(false);
    });
  }

  const edit = (value: ArchiveEditor) => { sound("tap"); setEditor(value); };
  const personal = () => edit({ kind: "personal" });
  const locked = leaving || !!windowClosing;
  const blocked = busy || locked;
  return <dialog ref={modal} className="journal-sheet" aria-labelledby="journal-title"
    onCancel={event => {
      if (event.target !== event.currentTarget) return;
      event.preventDefault();
      void leave(fold);
    }}
    onPointerDown={event => { backdrop.current = event.target === event.currentTarget; }}
    onClick={event => { if (backdrop.current && event.target === event.currentTarget) void leave(fold); }}>
    <div className="journal-spread">
      <div className="journal-cover" ref={cover} aria-hidden="true"><Artwork work={work} /></div>
      <article className="journal-paper" ref={paper}>
        <div className="journal-inner">
          <button className="j-round j-close" aria-label="合上手记" disabled={locked} onClick={() => void leave(fold)}>×</button>
          <div className="j-tabs">
            {["手记", "游玩记录", "作品资料"].map((label, index) =>
              <button key={label} aria-pressed={tab === index} disabled={locked} onClick={() => {
                if (tab !== index) { sound("tap"); setTab(index); }
              }}>{label}</button>)}
          </div>
          <h2 title={work.title} id="journal-title">{work.title}</h2>
          <div className="j-by">{clockUnavailable && "计时不可用，当前无法记录时长。　"}{byline && byline + "　/　"}<Duration work={work}/></div>
          <div key={tab} ref={page} className="journal-page">
            {tab === 0 && <>
              <div className="j-progress" role="group" aria-label="游玩进度">
                {Object.entries(progressLabels).map(([value, label]) =>
                  <button key={value} aria-pressed={work.progress === value} disabled={blocked} onClick={() => {
                    if (value !== work.progress) update(() => setProgress(work.id, value));
                  }}>{label}</button>)}
              </div>
              {note.error
                ? <div role="alert">{note.error} <button className="j-ghost" onClick={note.retry}>重新读取</button></div>
                : <textarea value={note.draft ?? ""} aria-label="我的手记" disabled={note.draft === undefined} readOnly={locked}
                  placeholder={note.draft === undefined ? "正在读取手记…" : "把此刻想记住的事写下来…"}
                  onCompositionStart={() => { note.composing.current = true; }}
                  onCompositionEnd={event => { note.composing.current = false; note.input(event.currentTarget.value); }}
                  onChange={event => { setDiscarding(false); note.input(event.currentTarget.value); }}
                  onKeyDown={event => {
                    if (event.nativeEvent.isComposing) return;
                    if (event.ctrlKey && event.key.toLowerCase() === "s") {
                      event.preventDefault();
                      void note.flush();
                    }
                  }} />}
              <div className="j-status">
                <button disabled={blocked} onClick={personal}>
                  {work.personalRating == null ? "☆ 评分" : `★ ${(work.personalRating / 10).toFixed(1)} / 10`}
                  {work.completedDate && `　${work.completedDate} 通关`}
                </button>
                <small role="status">
                  {note.status?.kind === "pending" ? "正在保存…" : note.status?.kind === "saved" ? "已保存 · " : ""}
                  手记单独保存在本机，不含在 v8 备份中
                </small>
              </div>
            </>}
            {tab === 1 && <Records work={work} edit={edit} disabled={blocked} />}
            {tab === 2 && <div className="j-detail">
              <small>{[work.vndb?.originalTitle || work.title, work.vndb?.id].filter(Boolean).join("　")}</small>
              <p>{work.synopsis.trim() || "尚未填写简介。"}</p>
              <small>启动位置</small>
              <p>{work.launchPath || "未关联"}</p>
              <button disabled={blocked} className="j-ghost" onClick={() => void leave(manage, false, true)}>编辑作品</button>
            </div>}
          </div>
          {note.status?.kind === "error" && <div className="j-error" role="alert">
            <span>{problem(note.status.error, "手记未保存，请重试。").message}</span>
            {discarding ? <>
              <button onClick={() => setDiscarding(false)}>继续编辑</button>
              <button disabled={blocked} onClick={() => void leave(fold, true)}>确认放弃未保存的手记</button>
            </> : <>
              <button disabled={blocked} onClick={() => void note.flush()}>重试保存</button>
              <button disabled={blocked} onClick={() => setDiscarding(true)}>放弃修改并合上</button>
            </>}
          </div>}
          {failure && <div className="j-error" role="alert">{failure}</div>}
          <div className="j-end">
            <button className="j-round j-favorite" disabled={blocked} aria-pressed={work.favorite} aria-label="收藏"
              onClick={() => update(() => Native.SetFavorite(work.id, !work.favorite))}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 21C9 18 2 13.5 2 8a5.5 5.5 0 0 1 10-3 5.5 5.5 0 0 1 10 3c0 5.5-7 10-10 13Z" /></svg>
            </button>
            <button className="j-ghost" disabled={blocked} onClick={personal}>个人档案</button>
            <button className="j-play" disabled={blocked || props.playBusy} onClick={event => { if (event.detail < 2) void leave(play, false, props.settingPath); }}>
              {work.launchPath && !props.settingPath && <svg viewBox="0 0 20 20" aria-hidden="true"><path fill="currentColor" d="M4 3 17 10 4 17Z" /></svg>}
              {playLabel}
            </button>
          </div>
        </div>
      </article>
    </div>
    {editor && <EditArchive work={work} editor={editor} saved={next => { saved(next); sound("save"); }} close={() => setEditor(undefined)} />}
  </dialog>;
}

const ending: Record<string, string> = {
  manager_closed: "管理器关闭",
  interrupted: "跟踪中断",
  user_confirmed: "跟踪中断 · 人工解除",
};

function Records({ work, edit, disabled }: {
  work: WorkSummary; edit: (editor: ArchiveEditor) => void; disabled: boolean;
}) {
  const { history, error } = usePlayHistory(work.id, false);
  const [limit, setLimit] = useState(30);
  const entries = useMemo(() => [
    ...(history?.history ?? []).map(session => ({ kind: "auto" as const, date: localDate(session.startedAtUtcMs), session })),
    ...(history?.manual ?? []).map(record => ({ kind: "manual" as const, date: record.date, record })),
  ].sort((a, b) => b.date.localeCompare(a.date)), [history]);
  return <>
    <div className="j-status">
      <button className="j-ghost" disabled={disabled} onClick={() => edit({ kind: "manual" })}>＋ 补录游玩</button>
      <button disabled={disabled} onClick={() => edit({ kind: "personal" })}>历史累计 {summaryDuration(work.historicalMs ?? 0)}</button>
    </div>
    {error && <div role="alert">{error}</div>}
    <div className="j-records">
      {history?.current && <p>本次已确认　{duration(history.current.creditedMs)}</p>}
      {!entries.length && !error && <p>{history ? "暂无带日期的游玩记录。" : "正在读取游玩记录…"}</p>}
      {entries.slice(0, limit).map((row, index) => {
        const record = row.kind === "manual" ? row.record : undefined;
        const credit = row.kind === "manual" ? row.record : row.session;
        const key = row.kind + ":" + credit.id;
        const reason = row.kind === "auto" && ending[row.session.endReason ?? ""];
        const controls = record && <>
          <button disabled={disabled} onClick={() => edit({ kind: "manual", record })}>编辑</button>
          <button disabled={disabled} onClick={() => edit({ kind: "delete", record })}>删除</button>
        </>;
        return index === 0 ? <div key={key} className="j-card">
          <div className="j-print"><Artwork work={work} wide /></div>
          <div>
            <small>{row.date.replaceAll("-", " . ")}　{summaryDuration(credit.creditedMs)}</small>
            <strong>{work.title}</strong>
            <p>{record ? "手动补录" : "自动计时 · " + (reason || "这一页，留给下一次相遇。")}{controls}</p>
          </div>
          <Stamp />
        </div> : <div className="j-record" key={key}>
          <small>{row.kind === "manual" ? civilLabel(row.date) + "　手动补录" :
            playDate(row.session.startedAtUtcMs) + "　自动计时" + (reason ? " · " + reason : "")}</small>
          <span>{duration(credit.creditedMs)}</span>
          {controls}
        </div>;
      })}
      {entries.length > limit && <button className="j-ghost" onClick={() => setLimit(limit + 30)}>查看更早的记录</button>}
    </div>
  </>;
}
