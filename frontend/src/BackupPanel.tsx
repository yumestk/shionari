import { useRef, useState } from "react";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { BackupChoice, RestorePreview } from "../bindings/github.com/yumestk/shionari/models";
import type { RestoreResult, Result } from "../bindings/github.com/yumestk/shionari/internal/backup";
import { problem } from "./WorkForm";

type DialogState =
  | { kind: "working"; text: string }
  | { kind: "overwrite"; choice: BackupChoice }
  | { kind: "preview"; preview: RestorePreview; error?: string }
  | { kind: "error"; message: string }
  | { kind: "restored"; result: RestoreResult; error?: string };

export function BackupPanel({ disabled, flushAppearance }: {
  disabled: boolean;
  flushAppearance: () => Promise<boolean>;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const trigger = useRef<HTMLButtonElement>();
  const busy = useRef(false);
  const [state, setState] = useState<DialogState>();
  const [backedUp, setBackedUp] = useState<Result>();
  const [locationError, setLocationError] = useState("");

  function close() {
    dialog.current?.close();
    setState(undefined);
    trigger.current?.focus();
  }

  async function run(text: string, operation: () => Promise<void>) {
    if (busy.current) return;
    busy.current = true;
    setState({ kind: "working", text });
    try {
      await operation();
    } catch (failure) {
      setState({ kind: "error", message: problem(failure, "操作失败，请检查文件后重试。").message });
    } finally {
      busy.current = false;
    }
  }

  async function save(choice: BackupChoice) {
    if (!await flushAppearance()) {
      setState({ kind: "error", message: "外观设置尚未保存。请重试保存后再创建备份。" });
      return;
    }
    setBackedUp(await Native.CreateBackup(choice.token, choice.exists));
    close();
  }

  function choose(mode: "backup" | "restore", button: HTMLButtonElement) {
    if (busy.current || dialog.current?.open) return;
    trigger.current = button;
    setLocationError("");
    dialog.current?.showModal();
    void run(mode === "backup" ? "请选择备份保存位置…" : "请选择 ZIP 备份，应用将验证文件…", async () => {
      if (mode === "backup") {
        setBackedUp(undefined);
        const choice = await Native.ChooseBackupDestination();
        if (!choice) { close(); return; }
        if (choice.exists) { setState({ kind: "overwrite", choice }); return; }
        setState({ kind: "working", text: "正在生成并验证备份…" });
        await save(choice);
      } else {
        const preview = await Native.PreviewRestore();
        if (preview) setState({ kind: "preview", preview });
        else close();
      }
    });
  }

  function cancel() {
    if (busy.current || state?.kind === "restored") return;
    if (state?.kind === "preview") {
      const token = state.preview.token;
      void run("正在清理恢复暂存…", async () => {
        await Native.CancelRestore(token);
        close();
      });
    } else close();
  }

  function restore(preview: RestorePreview) {
    void run("正在验证回退快照并恢复数据…", async () => {
      if (!await flushAppearance()) {
        setState({ kind: "preview", preview, error: "外观设置尚未保存。请重试，或取消恢复后检查保存错误。" });
        return;
      }
      setState({ kind: "restored", result: await Native.RestoreBackup(preview.token) });
    });
  }

  async function openLocation() {
    try {
      await Native.OpenBackupLocation();
    } catch (failure) {
      const message = problem(failure, "无法打开备份目录。").message;
      if (state?.kind === "restored") setState({ ...state, error: message });
      else setLocationError(message);
    }
  }

  return <section className="settings-block" aria-labelledby="data-backup">
    <h3 id="data-backup">备份与恢复</h3>
    <p>Windows 便携 Beta 请先退出潮鸣，再双击程序旁的「潮鸣备份.exe」。完整备份包含手记、图片与本机偏好，保存在 ShionariBackups。将日期文件夹拖到备份工具上，可恢复到独立目录。</p>
    <h4>游戏库 ZIP</h4>
    <p>游戏库 ZIP（v8）包含作品资料、启动配置、封面与自定义背景、游玩记录（含手动补录），以及背景模糊、亮度和动效设置。</p>
    <p><strong>ZIP 不含手记。</strong>手记保存在当前库的 journal.sqlite 中。要一并留存，请先退出潮鸣，再另行复制整个本地数据目录。</p>
    <p className="settings-muted">海岸主题、首页浏览模式和声音偏好只保存在本机。游戏本体和游戏存档也不在 ZIP 内。</p>
    <div className="row settings-actions">
      <button type="button" disabled={disabled} onClick={event => choose("backup", event.currentTarget)}>创建备份</button>
      <button type="button" disabled={disabled} onClick={event => choose("restore", event.currentTarget)}>从备份恢复</button>
    </div>
    {backedUp && <div className="backup-result">
      <p role="status">{backedUp.warning || "已创建并校验游戏库 ZIP。该文件不含手记。"}</p>
      <p className="settings-path">{backedUp.path}</p>
      <button type="button" onClick={() => void openLocation()}>打开备份所在目录</button>
    </div>}
    {locationError && <p role="alert">{locationError}</p>}
    <dialog ref={dialog} className="backup-dialog" aria-labelledby="backup-dialog-title"
      onKeyDown={event => {
        if (event.key !== "Tab") return;
        // WebKit can skip buttons in tab order according to the OS keyboard setting.
        const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>("button:not(:disabled)"));
        if (buttons.length === 0) return;
        const current = buttons.findIndex(button => button === document.activeElement);
        const next = current < 0 ? (event.shiftKey ? buttons.length - 1 : 0)
          : (current + (event.shiftKey ? -1 : 1) + buttons.length) % buttons.length;
        event.preventDefault();
        buttons[next].focus();
      }}
      onCancel={event => { event.preventDefault(); cancel(); }}>
      {state?.kind === "working" && <>
        <h2 id="backup-dialog-title">备份与恢复</h2><p role="status">{state.text}</p>
      </>}
      {state?.kind === "error" && <>
        <h2 id="backup-dialog-title">操作未完成</h2><p role="alert">{state.message}</p>
        <button autoFocus type="button" onClick={cancel}>关闭提示</button>
      </>}
      {state?.kind === "overwrite" && <>
        <h2 id="backup-dialog-title">覆盖已有备份？</h2>
        <p>此路径下的原文件将被替换。新 ZIP 不含手记、海岸主题、首页浏览模式或声音偏好。</p>
        <p className="settings-path">{state.choice.path}</p>
        <div className="row settings-actions">
          <button autoFocus type="button" onClick={cancel}>取消</button>
          <button type="button" onClick={() => void run("正在生成并验证备份…", () => save(state.choice))}>确认覆盖</button>
        </div>
      </>}
      {state?.kind === "preview" && <>
        <h2 id="backup-dialog-title">恢复预览</h2>
        <dl className="backup-preview">
          <dt>创建时间</dt><dd>{new Date(state.preview.manifest.createdAt).toLocaleString("zh-CN")}</dd>
          <dt>来源应用版本</dt><dd>{state.preview.manifest.appVersion}</dd>
          <dt>作品数量</dt><dd>当前 {state.preview.currentWorks} 部，备份 {state.preview.manifest.works} 部</dd>
          <dt>游玩会话</dt><dd>{state.preview.manifest.sessions} 条（不计手动补录）</dd>
          <dt>受管图片</dt><dd>封面 {state.preview.manifest.covers} 张，背景 {state.preview.manifest.backgrounds} 张</dd>
        </dl>
        <p><strong>恢复会切换到备份中的游戏库，不会合并。</strong>作品资料、启动配置、图片、游玩记录及背景与动效设置将以备份为准。</p>
        <p>若恢复的是 v7 旧备份，个人评分、通关日期、无日期历史累计和手动补录将为空。</p>
        <p><strong>恢复后看不到原手记。</strong>手记仍保留在旧库目录中。恢复前自动创建的回退 ZIP 也不含手记，回退后不会自动找回。</p>
        <p className="settings-muted">本机的海岸主题、首页浏览模式和声音偏好保持不变。游戏本体和存档不受影响。换电脑后可能需要手动重设启动路径。</p>
        {state.error && <p role="alert">{state.error}</p>}
        <div className="row settings-actions">
          <button autoFocus type="button" onClick={cancel}>取消恢复</button>
          <button type="button" className="danger" onClick={() => restore(state.preview)}>确认替换游戏库</button>
        </div>
      </>}
      {state?.kind === "restored" && <>
        <h2 id="backup-dialog-title">恢复已提交</h2>
        <p role="status">{state.result.warning || "退出并重新启动 Shionari，即可查看恢复后的数据。"}</p>
        <p>恢复前的游戏库回退 ZIP 不含手记。原手记仍保存在旧库目录的 journal.sqlite 中。</p>
        <p className="settings-path">{state.result.rollbackPath}</p>
        {state.error && <p role="alert">{state.error}</p>}
        <div className="row settings-actions">
          <button autoFocus type="button" onClick={() => void openLocation()}>打开回退备份所在目录</button>
          <button type="button" className="primary-button" onClick={() => void Native.FinishAppearanceClose()}>退出应用</button>
        </div>
      </>}
    </dialog>
  </section>;
}
