import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Events } from "@wailsio/runtime";
import { ProbeService } from "../bindings/galgame-spike";

function Probe() {
  const [value, setValue] = useState("");
  const [output, setOutput] = useState("");
  const [event, setEvent] = useState("等待事件");
  const [busy, setBusy] = useState(false);

  useEffect(() => Events.On("spike:go-event", (message) => setEvent(String(message.data))), []);

  async function run(action: () => Promise<unknown>) {
    setBusy(true);
    try {
      setOutput(JSON.stringify(await action(), null, 2));
    } catch (error) {
      if (error instanceof Error) {
        setOutput(JSON.stringify({ error: error.message, cause: error.cause }, null, 2));
      } else {
        setOutput(JSON.stringify({ error }, null, 2));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <main>
      <h1>Galgame Phase 0.5 Spike</h1>
      <form onSubmit={(event) => {
        event.preventDefault();
        void run(() => ProbeService.Save(value));
      }}>
        <fieldset disabled={busy}>
          <legend>Wails 与 SQLite 验证</legend>
          <label htmlFor="test-text">测试文本</label>
          <input id="test-text" value={value} onChange={(event) => setValue(event.target.value)} />
          <button type="submit">写入 SQLite</button>
          <button type="button" onClick={() => void run(ProbeService.Read)}>读取 SQLite</button>
          <button type="button" onClick={() => void run(() => ProbeService.Save(" "))}>触发 Go 错误</button>
          <button type="button" onClick={() => void run(ProbeService.PickFile)}>选择文件</button>
          <button type="button" onClick={() => {
            setEvent("等待事件");
            void run(async () => { await ProbeService.Emit(); return { emitted: true }; });
          }}>发送 Go 事件</button>
        </fieldset>
      </form>
      <p>前端收到的事件 <output>{event}</output></p>
      <h2>Go 调用结果</h2>
      <pre role="status" aria-live="polite">{output}</pre>
    </main>
  );
}

createRoot(document.getElementById("root")!).render(<Probe />);
