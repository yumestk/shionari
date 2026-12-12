import { useEffect, useRef, useState, type FormEvent } from "react";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { ManualPlay, PlayHistory, WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import { civilLabel, durationMinutes, localDate, ratingTenths } from "./personal";
import { duration } from "./playFormat";
import { problem } from "./WorkForm";

export function PersonalArchive({ work, history, error, edit }: {
  work: WorkSummary; history?: PlayHistory; error: string; edit: () => void;
}) {
  return <>
    <dl className="history-facts">
      <dt>个人评分</dt><dd>{work.personalRating == null ? "未评分" : (work.personalRating / 10).toFixed(1)}</dd>
      <dt>通关日期</dt><dd>{work.completedDate ? civilLabel(work.completedDate) : "未填写"}</dd>
      <dt>累计游玩</dt><dd>{history ? history.totalMs ? duration(history.totalMs) : "暂无记录" : error ? "读取失败" : "读取中"}</dd>
      <dt>自动计时（已结算）</dt><dd>{history?.settledMs ? duration(history.settledMs) : history ? "暂无记录" : "—"}</dd>
      <dt>按日期手动补录</dt><dd>{history?.manualMs ? duration(history.manualMs) : history ? "暂无记录" : "—"}</dd>
      <dt>无日期历史累计</dt><dd>{work.historicalMs == null ? "未填写" : duration(work.historicalMs)}</dd>
    </dl>
    <button type="button" onClick={edit}>编辑档案</button>
    {error && <p role="alert">{error}</p>}
  </>;
}

export type ArchiveEditor =
  | { kind: "personal" }
  | { kind: "manual"; record?: ManualPlay }
  | { kind: "delete"; record: ManualPlay };

export function EditArchive({ work, editor, close, saved }: {
  work: WorkSummary; editor: ArchiveEditor; close: () => void; saved: (updated: WorkSummary) => void;
}) {
  const record = editor.kind === "personal" ? undefined : editor.record;
  const credit = editor.kind === "personal" ? work.historicalMs : record?.creditedMs;
  const [hours, setHours] = useState(credit ? String(Math.floor(credit / 3_600_000)) : "");
  const [minutes, setMinutes] = useState(credit ? String(Math.floor(credit / 60_000) % 60) : "");
  const [date, setDate] = useState(editor.kind === "personal" ? work.completedDate ?? "" : record?.date ?? localDate());
  const [precision, setPrecision] = useState(editor.kind === "personal" ? String(date.length) : "10");
  const [rating, setRating] = useState(work.personalRating == null ? "" : (work.personalRating / 10).toFixed(1));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef(false);
  const dialog = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const modal = dialog.current!;
    const trigger = document.activeElement;
    modal.showModal();
    return () => {
      modal.close();
      if (trigger instanceof HTMLElement && trigger.isConnected) trigger.focus();
    };
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setError("");
    try {
      if (editor.kind === "delete") {
        await Native.DeleteManualPlay(work.id, editor.record.id);
      } else {
        const time = durationMinutes(hours, minutes);
        if (time !== null && (!Number.isSafeInteger(time) || time <= 0 || time > (editor.kind === "personal" ? 60_000_000 : 1440))) {
          setError(editor.kind === "personal" ? "历史补录需大于零，且最多 100 万小时。" : "单条补录的时长须在 1 分钟至 24 小时之间。");
          return;
        }
        if (editor.kind === "personal") {
          const value = ratingTenths(rating);
          if (value !== null && (!Number.isInteger(value) || value > 100)) {
            setError("评分范围为 0.0–10.0，最多一位小数。");
            return;
          }
          saved(await Native.SavePersonal(work.id, { rating: value, completedDate: precision === "0" ? null : date, historicalMinutes: time }));
          close();
          return;
        }
        if (time === null) { setError("请输入游玩时长。"); return; }
        await Native.SaveManualPlay(work.id, editor.record?.id ?? "", { date, minutes: time });
      }
      close();
    } catch (failure) {
      setError(problem(failure, "无法保存变更，请重试。").message);
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  const personal = editor.kind === "personal";
  const title = personal ? "编辑个人档案" : editor.kind === "delete" ? "删除手动记录" : record ? "编辑游玩补录" : "补录游玩";
  return <dialog ref={dialog} className="archive-dialog" aria-labelledby="archive-dialog-title" onCancel={(event) => {
    event.preventDefault();
    if (!pending.current) close();
  }}>
    <h2 id="archive-dialog-title">{title}</h2>
    <form onSubmit={event => void submit(event)}>
      <fieldset disabled={busy}>
        {editor.kind === "delete" ? <p>删除 {civilLabel(editor.record.date)} 的 {duration(editor.record.creditedMs)}手动记录？自动计时历史会保留。</p> : <>
          {personal ? <>
            <label>个人评分 <input value={rating} onChange={e => setRating(e.target.value)} type="number" min="0" max="10" step="0.1" placeholder="未评分" /></label>
            <label>通关日期精度
              <select value={precision} onChange={e => {
                const next = e.target.value;
                setPrecision(next);
                setDate(current => current.slice(0, Number(next)));
              }}>
                <option value="0">未填写</option><option value="4">年份</option><option value="7">年月</option><option value="10">完整日期</option>
              </select>
            </label>
            {precision !== "0" && <label>通关日期
              <input required value={date} onChange={e => setDate(e.target.value)}
                pattern={precision === "4" ? "[0-9]{4}" : precision === "7" ? "[0-9]{4}-[0-9]{2}" : "[0-9]{4}-[0-9]{2}-[0-9]{2}"}
                placeholder={precision === "4" ? "YYYY" : precision === "7" ? "YYYY-MM" : "YYYY-MM-DD"} maxLength={Number(precision)} />
            </label>}
            <p className="settings-muted">清空评分或时长可移除它们。历史累计只填写尚未自动计时或按日记录的时长。</p>
          </> : <>
            <label>游玩日期 <input required type="date" min="0001-01-01" max={localDate()} value={date} onChange={e => setDate(e.target.value)} /></label>
            <p className="settings-muted">补录时长由你填写。请避免重复记录已有游玩时长。</p>
          </>}
          <div role="group" aria-label={personal ? "无日期历史累计时长" : "本次游玩时长"} className="archive-duration">
            <label>{personal ? "历史累计小时" : "小时"} <input type="number" min="0" max={personal ? 1000000 : 24} step="1" value={hours} onChange={e => setHours(e.target.value)} /></label>
            <label>分钟 <input type="number" min="0" max="59" step="1" value={minutes} onChange={e => setMinutes(e.target.value)} /></label>
          </div>
        </>}
        {error && <p role="alert">{error}</p>}
        <div className="row">
          <button type="button" autoFocus={editor.kind === "delete"} onClick={close}>取消</button>
          <button type="submit" className={editor.kind === "delete" ? "danger" : undefined}>
            {busy ? "正在保存…" : editor.kind === "delete" ? "确认删除" : "保存"}
          </button>
        </div>
      </fieldset>
    </form>
  </dialog>;
}
