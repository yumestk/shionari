import { useEffect, useState } from "react";
import { Call } from "@wailsio/runtime";
import type { WorkSummary } from "../../bindings/github.com/yumestk/shionari/internal/library";
import { summaryDuration } from "../playDisplay";

export function Duration({work}: {work: WorkSummary}) {
  const [label,setLabel] = useState("");
  useEffect(() => {
    let active = true;
    const timer = setTimeout(() => {
      void Call.ByName("main.App.GetPlayTotal", work.id).then((result:number) => {
        if (active) setLabel(summaryDuration(result));
      }, () => { if (active) setLabel("时长读取失败"); });
    }, 100);
    return () => { active = false; clearTimeout(timer); };
  }, [work]);
  return <>{label || "…"}</>;
}
