import { useEffect, useState } from "react";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { PlayHistory as History } from "../bindings/github.com/yumestk/shionari/internal/library";
import { problem } from "./WorkForm";

import { duration, playDate } from "./playFormat";

const endings: Record<string, string> = {
  job_empty: "正常退出",
  manager_closed: "管理器关闭",
  interrupted: "跟踪中断",
  user_confirmed: "跟踪中断 · 人工解除",
};

export function PlayHistory({ workId, running, clockUnavailable }: {
  workId: string; running: boolean; clockUnavailable: boolean;
}) {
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
    const refresh = window.setInterval(() => void load(), 1000);
    return () => { active = false; window.clearInterval(refresh); };
  }, [workId]);

  const settled = history?.history ?? [];
  return <section aria-labelledby="play-history-heading">
    <h2 id="play-history-heading">游玩记录</h2>
    {error && <p role="alert">{error}</p>}
    {!history && !error && <p>正在读取游玩记录…</p>}
    {history && <>
      <dl>
        {!clockUnavailable && (history.current || running) && <>
          <dt>当前会话（已确认）</dt><dd>{history.current?.creditedMs ? duration(history.current.creditedMs) : "等待首次检查点"}</dd>
        </>}
        <dt>累计已结算</dt><dd>{duration(history.settledMs)}</dd>
        <dt>最近游玩</dt><dd>{history.lastPlayedAtUtcMs == null ? "暂无" : playDate(history.lastPlayedAtUtcMs)}</dd>
      </dl>
      {settled.length === 0 ? <p>暂无已结算会话。</p> :
        <ul>{settled.map((session) => <li key={session.id}>
          {playDate(session.startedAtUtcMs)} · {duration(session.creditedMs)} · {endings[session.endReason ?? ""] ?? "已结算"}
        </li>)}</ul>}
    </>}
  </section>;
}
