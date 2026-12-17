import type { Status } from "../bindings/github.com/yumestk/shionari/internal/launch/models";

export function launchPresentation(status?: Status) {
  const unavailable = (label: string, locked = false) => ({ label, locked, canStart: false });
  if (!status) return unavailable("正在读取运行状态");
  switch (status.state) {
    case "starting": return unavailable("启动中", true);
    case "running": return unavailable(status.detail ? "仍有启动任务" : "游戏运行中", true);
    case "interrupted": return unavailable("跟踪中断", true);
    case "idle": break;
    default: return unavailable("运行状态未知", true);
  }
  switch (status.installation) {
    case "unsupported": return unavailable("当前平台不支持启动");
    case "unconfigured": return unavailable("未配置启动路径");
    case "invalid": return unavailable("启动路径失效");
    case "ready": return { label: "未运行", locked: false, canStart: true };
    default: return unavailable("运行状态未知", true);
  }
}

export type RecoveryReview = {
  workId: string;
  title: string;
  expected: string;
  requiresRestart: boolean;
};

export function confirmedRecovery(review: RecoveryReview | undefined, action: string, confirmed: boolean, restarted: boolean) {
  if (!review || action !== "release" || !confirmed || (review.requiresRestart && !restarted)) return null;
  return { workId: review.workId, expected: review.expected, restarted };
}
