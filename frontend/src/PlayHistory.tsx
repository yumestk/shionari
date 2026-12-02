import { useEffect, useState } from "react";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { PlayHistory as History } from "../bindings/github.com/yumestk/shionari/internal/library";
import { problem } from "./WorkForm";

import { duration, playDate, recentPlayDate } from "./playFormat";

const endings: Record<string, string> = {
  job_empty: "正常退出",
  manager_closed: "管理器关闭",
  interrupted: "跟踪中断",
  user_confirmed: "跟踪中断 · 人工解除",
};

export function usePlayHistory(workId: string, live: boolean) {
  const [history, setHistory] = useState<History>();
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    let pending = false;
    async function load() {
      if (pending) return;
      pending = true;
      try {
        const next = await Native.GetPlayHistory(workId);
        if (active) {
          setHistory(next);
          setError("");
        }
      } catch (failure) {
        if (active) setError(problem(failure, "无法读取游玩记录。").message);
      } finally {
        pending = false;
      }
    }
    void load();
    const refresh = window.setInterval(() => void load(), live ? 1000 : 5000);
    return () => { active = false; window.clearInterval(refresh); };
  }, [workId, live]);
  return { history, error };
}

export function PlayHistory({ history, error, running, clockUnavailable }: {
  history?: History; error: string; running: boolean; clockUnavailable: boolean;
}) {

  const settled = history?.history ?? [];
  return <>
    {error && <p role="alert">{error}</p>}
    {!history && !error && <p>正在读取游玩记录…</p>}
    {history && <>
      <dl className="history-facts">
        {!clockUnavailable && (history.current || running) && <>
          <dt>当前会话（已确认）</dt><dd>{history.current?.creditedMs ? duration(history.current.creditedMs) : "等待首次检查点"}</dd>
        </>}
        <dt>累计已结算</dt><dd>{duration(history.settledMs)}</dd>
        <dt>首次游玩</dt><dd>{history.firstPlayedAtUtcMs == null ? "暂无" : playDate(history.firstPlayedAtUtcMs)}</dd>
        <dt>最近游玩</dt><dd>{history.lastPlayedAtUtcMs == null ? "暂无" : recentPlayDate(history.lastPlayedAtUtcMs)}</dd>
      </dl>
      {settled.length === 0 ? <p>暂无已结算会话。</p> :
        <ul className="history-list">{settled.map((session) => <li key={session.id}>
          {playDate(session.startedAtUtcMs)} · {duration(session.creditedMs)} · {endings[session.endReason ?? ""] ?? "已结算"}
        </li>)}</ul>}
    </>}
  </>;
}
