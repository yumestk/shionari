import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { ManualPlay, PlayHistory as History } from "../bindings/github.com/yumestk/shionari/internal/library";
import { LatestRequest } from "./latest";
import { civilLabel, latestManual, localDate } from "./personal";
import { problem } from "./WorkForm";
import { duration, playDate, recentPlayDate } from "./playFormat";

export const automaticTimeNote = "自动计时记录关联进程的运行时间，可能包含启动、标题画面、错误提示和后台助手的等待时间。";

export const playEndings: Record<string, string> = {
  job_empty: "关联进程已结束",
  manager_closed: "管理器关闭",
  interrupted: "跟踪中断",
  user_confirmed: "跟踪中断 · 人工解除",
};

export function usePlayHistory(workId: string, live: boolean) {
  const [history, setHistory] = useState<History>();
  const [error, setError] = useState("");

  useEffect(() => {
    const latest = new LatestRequest();
    let pending = false;
    async function load(force = false) {
      if (pending && !force) return;
      pending = true;
      const request = Native.GetPlayHistory(workId);
      const current = latest.track(request);
      try {
        const next = await request;
        if (current()) {
          setHistory(next);
          setError("");
        }
      } catch (failure) {
        if (current()) setError(problem(failure, "无法读取游玩记录。").message);
      } finally {
        if (current()) pending = false;
      }
    }
    void load();
    const off = Events.On("profile:changed", () => void load(true));
    const refresh = window.setInterval(() => void load(), live ? 1000 : 5000);
    return () => { off(); latest.cancel(); window.clearInterval(refresh); };
  }, [workId, live]);
  return { history, error };
}

export function PlayHistory({ history, error, running, clockUnavailable, edit, remove }: {
  history?: History; error: string; running: boolean; clockUnavailable: boolean;
  edit: (record?: ManualPlay) => void; remove: (record: ManualPlay) => void;
}) {
  const manual = history?.manual ?? [];
  const automatic = history?.history ?? [];
  const rows = [
    ...automatic.map(session => ({ kind: "automatic" as const, date: localDate(session.startedAtUtcMs), session })),
    ...manual.map(record => ({ kind: "manual" as const, date: record.date, record })),
  ].sort((a,b) => a.date === b.date ? 0 : a.date > b.date ? -1 : 1);
  const latestAuto = history?.lastPlayedAtUtcMs ?? null;
  const recent = latestManual(latestAuto, manual[0]?.date);
  const firstAuto = history?.firstPlayedAtUtcMs ?? null;
  const oldest = manual.at(-1)?.date;
  const first = oldest && (firstAuto == null || oldest < localDate(firstAuto)) ? oldest : undefined;

  return <>
    <button type="button" onClick={() => edit()}>补录游玩</button>
    {error && <p role="alert">{error}</p>}
    {!history && !error && <p>正在读取游玩记录…</p>}
    {history && <>
      <dl className="history-facts">
        {!clockUnavailable && (history.current || running) && <>
          <dt>当前会话（已确认）</dt><dd>{history.current?.creditedMs ? duration(history.current.creditedMs) : "等待首次检查点"}</dd>
        </>}
        <dt>累计游玩</dt><dd>{duration(history.totalMs)}</dd>
        <dt>首次游玩</dt><dd>{first ? civilLabel(first) : firstAuto == null ? "暂无" : playDate(firstAuto)}</dd>
        <dt>最近游玩</dt><dd>{recent ? civilLabel(recent) : latestAuto == null ? "暂无" : recentPlayDate(latestAuto)}</dd>
      </dl>
      {(running || history.current || automatic.length > 0) && <p className="settings-muted">{automaticTimeNote}</p>}
      {rows.length === 0 ? <p>暂无带日期的游玩记录。</p> :
        <ul className="history-list">{rows.map(row => row.kind === "automatic"
          ? <li key={`auto:${row.session.id}`}>
            {playDate(row.session.startedAtUtcMs)} · {duration(row.session.creditedMs)} · 自动计时 · {playEndings[row.session.endReason ?? ""] ?? "已结算"}
          </li>
          : <li className="archive-record" key={`manual:${row.record.id}`}>
            <span>{civilLabel(row.date)} · {duration(row.record.creditedMs)} · 手动补录</span>
            <div className="row">
              <button type="button" onClick={() => edit(row.record)}>编辑</button>
              <button type="button" onClick={() => remove(row.record)}>删除</button>
            </div>
          </li>)}</ul>}
    </>}
  </>;
}
