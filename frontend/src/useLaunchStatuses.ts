import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { Status } from "../bindings/github.com/yumestk/shionari/internal/launch";
import { problem } from "./WorkForm";

export function useLaunchStatuses(visible: boolean, poll = false) {
  const [launchStates, setLaunchStates] = useState<Record<string, Status>>({});
  const [launchError, setLaunchError] = useState("");
  const revision = useRef(0);
  const refreshLaunches = useCallback(async () => {
    const current = ++revision.current;
    try {
      const states = await Native.LaunchStatuses();
      if (current !== revision.current) return;
      setLaunchStates(Object.fromEntries((states ?? []).map((item) => [item.workId, item])));
      setLaunchError("");
    } catch (failure) {
      if (current !== revision.current) return;
      setLaunchError(problem(failure, "无法读取游戏运行状态，请重试。").message);
    }
  }, []);
  useEffect(() => {
    if (!visible) return;
    void refreshLaunches();
    const off = Events.On("launch:changed", () => void refreshLaunches());
    const timer = poll ? window.setInterval(() => void refreshLaunches(), 5000) : undefined;
    return () => {
      off();
      window.clearInterval(timer);
      revision.current++;
    };
  }, [visible, poll, refreshLaunches]);
  return { launchStates, launchError, refreshLaunches };
}
