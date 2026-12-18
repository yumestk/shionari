import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { Events, Window } from "@wailsio/runtime";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { AppDetails } from "../bindings/github.com/yumestk/shionari/models";
import type { Appearance } from "../bindings/github.com/yumestk/shionari/internal/storage";
import { AppearanceWrites, type AppearanceStatus } from "./appearance";
import { BackupPanel } from "./BackupPanel";
import { Brand } from "./visual";
import { problem } from "./WorkForm";
import { preferences } from "./coast/preferences";

const sections = [
  { key: "appearance", label: "外观" },
  { key: "data", label: "数据管理" },
  { key: "about", label: "关于 Shionari" },
] as const;

const motionModes = [
  { value: "system", label: "跟随系统" },
  { value: "on", label: "开启" },
  { value: "off", label: "关闭" },
];

const sliders = [
  { key: "blur", label: "背景模糊程度", description: "调整首页与作品详情的背景模糊强度。", min: 0 },
  { key: "brightness", label: "背景亮度", description: "调整背景图像的明暗，保留文字和封面的对比度。", min: 20 },
] as const;

const closeMessages = {
  checking: ["正在准备关闭", "正在保存修改并检查游戏运行状态…"],
  active: ["还有作品正在启动或运行", "退出潮鸣不会关闭游戏，但此窗口将停止计时。重新打开后，可能无法继续记录这次运行。"],
  unknown: ["暂时无法确认运行状态", "如果游戏仍在运行，退出后可能无法继续计时。可以先最小化到任务栏。"],
  unsaved: ["外观设置尚未保存", "可以重试保存，或放弃这次外观修改。"],
  failed: ["未能完成关闭", "窗口已保留，请稍后重试。"],
  minimiseFailed: ["未能最小化窗口", "可以返回潮鸣，或重试最小化。"],
};
type CloseStep = keyof typeof closeMessages;
type CloseAction = "request" | "cancel" | "minimise" | "exit" | "retry" | "discard";

async function checkTracking(): Promise<"active" | "unknown" | undefined> {
  // Checking every installation can stall on unavailable drives. A timeout is
  // never treated as proof that no game is running.
  let timeout: number | undefined;
  try {
    const states = await Promise.race([
      Native.LaunchStatuses(),
      new Promise<undefined>(resolve => { timeout = window.setTimeout(resolve, 2500); }),
    ]);
    if (!states) return "unknown";
    if (states.some(item => item.state === "running" || item.state === "starting")) return "active";
    if (states.some(item => item.state !== "idle" && item.state !== "interrupted")) return "unknown";
  } catch {
    return "unknown";
  } finally {
    window.clearTimeout(timeout);
  }
}

function CloseDialog({ step, choose }: { step: CloseStep; choose: (action: CloseAction) => void }) {
  const modal = useRef<HTMLDialogElement>(null);
  const [title, detail] = closeMessages[step];
  const checking = step === "checking";
  const tracking = step === "active" || step === "unknown";
  useLayoutEffect(() => {
    const dialog = modal.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  useLayoutEffect(() => {
    if (!checking) modal.current?.querySelector("button")?.focus();
  }, [checking]);
  return <dialog ref={modal} className="coast coast-options close-tracking"
    data-style={preferences().amber ? "amber" : "surf"} aria-busy={checking}
    aria-labelledby="close-title" aria-describedby="close-detail"
    onKeyDown={event => event.stopPropagation()}
    onCancel={event => { event.preventDefault(); choose("cancel"); }}>
    <h2 id="close-title">{title}</h2>
    <p id="close-detail" role="status">{detail}</p>
    {!checking && <div>
      <button type="button" onClick={() => choose("cancel")}>取消</button>
      {tracking && <button type="button" onClick={() => choose("exit")}>仍然退出</button>}
      {step === "unsaved" && <button type="button" onClick={() => choose("discard")}>放弃外观修改并退出</button>}
      {step === "unknown" && <button type="button" onClick={() => choose("retry")}>重新检查</button>}
      {tracking || step === "minimiseFailed"
        ? <button className="coast-primary" type="button" onClick={() => choose("minimise")}>最小化到任务栏</button>
        : <button className="coast-primary" type="button" onClick={() => choose("retry")}>重试</button>}
    </div>}
  </dialog>;
}

export function useAppearance(beforeClose: () => Promise<boolean>) {
  const [value, setValue] = useState<Appearance>();
  const [defaults, setDefaults] = useState<Appearance>();
  const [loadError, setLoadError] = useState("");
  const [status, setStatus] = useState<AppearanceStatus>();
  const [closeStep, setCloseStep] = useState<CloseStep>();
  const closingNow = useRef<CloseStep>();
  const current = useRef<Appearance>();
  const [writes] = useState(() => new AppearanceWrites<Appearance>((next) => Native.SaveAppearance(next), setStatus));

  function load() {
    setLoadError("");
    void Native.GetAppearance().then((settings) => {
      current.current = settings.preferences;
      setValue(settings.preferences);
      setDefaults(settings.defaults);
    }).catch((error) => setLoadError(problem(error, "无法读取外观设置。").message));
  }

  const chooseClose = useCallback(async (action: CloseAction) => {
    if (closingNow.current === "checking" || (action === "request" && closingNow.current)) return;
    function show(step?: CloseStep) {
      closingNow.current = step;
      setCloseStep(step);
    }
    if (action === "cancel") return show();
    show("checking");
    try {
      if (action === "minimise") {
        await Window.Minimise();
        return show();
      }
      if (action !== "exit") {
        const [saved, ready] = await Promise.all([action === "discard" || writes.flush(), beforeClose()]);
        if (!ready) return show();
        if (!saved) return show("unsaved");
        const warning = await checkTracking();
        if (warning) return show(warning);
      }
      await Native.FinishAppearanceClose();
      show();
    } catch {
      show(action === "minimise" ? "minimiseFailed" : "failed");
    }
  }, [writes, beforeClose]);

  useEffect(() => {
    const off = Events.On("appearance:flush", () => { void chooseClose("request"); });
    load();
    return off;
  }, [chooseClose]);

  function change(patch: Partial<Appearance>) {
    if (closingNow.current || !current.current) return;
    const next = { ...current.current, ...patch };
    current.current = next;
    setValue(next);
    writes.change(next);
  }

  return {
    value, defaults, closing: !!closeStep, loadError, load, change, status,
    closeDialog: closeStep && <CloseDialog step={closeStep} choose={chooseClose} />,
    retry: () => { void writes.flush(); },
    flush: () => writes.flush(),
  };
}

export function Settings({ appearance }: { appearance: ReturnType<typeof useAppearance> }) {
  const [section, setSection] = useState<(typeof sections)[number]["key"]>("appearance");
  const [details, setDetails] = useState<AppDetails>();
  const [feedback, setFeedback] = useState<{ message: string; error: boolean }>();
  const [detailsError, setDetailsError] = useState(false);
  const { value, defaults, status } = appearance;

  useEffect(() => {
    let active = true;
    void Native.GetAppDetails().then((info) => { if (active) setDetails(info); })
      .catch(() => { if (active) setDetailsError(true); });
    return () => { active = false; };
  }, []);

  async function run(action: () => PromiseLike<void>, success = "") {
    setFeedback(undefined);
    try {
      await action();
      if (success) setFeedback({ message: success, error: false });
    } catch (error) {
      setFeedback({ message: problem(error, "操作失败，请重试。").message, error: true });
    }
  }

  return <section className="settings" aria-labelledby="settings-title">
    <h1 id="settings-title">设置</h1>
    <div className="settings-layout">
      <nav className="settings-nav" aria-label="设置分类">
        {sections.map(({ key, label }) => <button key={key} type="button" aria-current={key === section ? "page" : undefined}
          onClick={() => { setSection(key); setFeedback(undefined); }}>{label}</button>)}
      </nav>
      <section className="settings-panel" aria-labelledby="settings-section-title">
        <h2 id="settings-section-title">{sections.find(({ key }) => key === section)?.label}</h2>
        {section === "appearance" && <>
          <p className="settings-muted">调整背景与动效。</p>
          <figure className="settings-preview">
            <div className="settings-preview-image" aria-hidden="true" />
            <figcaption>背景效果预览</figcaption>
            <div className="settings-preview-brand"><Brand /><p>Some stories never leave us.</p></div>
          </figure>
          {value && defaults ? <>
            <fieldset className="settings-controls" disabled={appearance.closing} aria-label="外观偏好">
              {sliders.map(({ key, label, description, min }) => <div className="settings-row" key={key}>
                <div>
                  <label htmlFor={`appearance-${key}`}>{label}</label>
                  <p id={`appearance-${key}-help`} className="settings-muted">{description}</p>
                </div>
                <div className="settings-range">
                  <input id={`appearance-${key}`} type="range" min={min} max={100} step={5} value={value[key]}
                    aria-describedby={`appearance-${key}-help`} aria-valuetext={`${value[key]}%`}
                    style={{ "--range-progress": `${100 * (value[key] - min) / (100 - min)}%` } as CSSProperties}
                    onChange={(event) => appearance.change({ [key]: event.currentTarget.valueAsNumber })} />
                  <span aria-hidden="true">{value[key]}%</span>
                </div>
              </div>)}
              <div className="settings-row">
                <div><p className="settings-row-label" id="motion-name">界面动效</p>
                  <p className="settings-muted" id="motion-help">跟随系统时使用系统的「减少动态效果」偏好。</p></div>
                <div className="settings-motion" role="radiogroup" aria-labelledby="motion-name" aria-describedby="motion-help">
                  {motionModes.map(({ value: mode, label }) => <label key={mode}>
                    <input type="radio" name="appearance-motion" value={mode} checked={value.motion === mode}
                      onChange={() => appearance.change({ motion: mode })} />
                    <span>{label}</span>
                  </label>)}
                </div>
              </div>
            </fieldset>
            <div className="settings-footer">
              <button type="button" className="settings-reset" disabled={appearance.closing} onClick={() => appearance.change(defaults)}>恢复默认设置</button>
              <span role="status" className="settings-muted">{status?.kind === "pending" ? "正在保存…" : status?.kind === "saved" ? "已保存" : ""}</span>
            </div>
          </> : appearance.loadError ? <div className="settings-feedback">
            <p role="alert">{appearance.loadError}</p><button type="button" onClick={appearance.load}>重试</button>
          </div> : <p role="status">正在读取外观设置…</p>}
        </>}
        {section === "data" && <>
          <section className="settings-block" aria-labelledby="data-directory">
            <h3 id="data-directory">本地数据目录</h3>
            <p className="settings-muted">作品资料和应用设置保存在此目录。</p>
            <div className="settings-path">{details?.dataDir || (details || detailsError ? "无法取得当前数据目录。" : "正在读取…")}</div>
            <div className="row settings-actions">
              <button type="button" disabled={!details?.dataDir} onClick={() => void run(Native.OpenDataDirectory)}>打开数据目录</button>
              <button type="button" disabled={!details?.dataDir} onClick={() => void run(Native.CopyDataDirectory, "已复制目录路径。")}>复制目录路径</button>
            </div>
          </section>
          {details?.startupIssue && <p role="alert">{details.startupIssue}</p>}
          <BackupPanel disabled={!!details?.startupIssue || appearance.closing || !appearance.value} flushAppearance={appearance.flush} />
        </>}
        {section === "about" && <>
          <div className="settings-about">
            <Brand />
            <p className="settings-name">潮鳴り</p>
            <p className="settings-tagline">Some stories never leave us.</p>
            <p className="settings-muted">版本 {details?.version || (detailsError ? "读取失败" : "读取中…")}</p>
          </div>
          <section className="settings-block" aria-labelledby="about-project">
            <h3 id="about-project">开源项目</h3>
            <div className="row settings-actions">
              <button type="button" onClick={() => void run(() => Native.OpenAboutLink("repository"))}>GitHub 仓库</button>
              <button type="button" onClick={() => void run(() => Native.OpenAboutLink("license"))}>MIT 许可证</button>
            </div>
          </section>
          <section className="settings-block" aria-labelledby="about-third-party">
            <h3 id="about-third-party">第三方组件</h3>
            <p className="settings-muted">Wails 与 React 使用 MIT 许可。SQLite 上游采用公共领域声明，modernc.org/sqlite 与链接的 Go 运行库声明见完整清单。</p>
            <div className="row settings-actions">
              <button type="button" onClick={() => void run(() => Native.OpenAboutLink("notices"))}>查看组件声明</button>
            </div>
          </section>
        </>}
        {feedback?.message && <p className="settings-feedback" role={feedback.error ? "alert" : "status"}>{feedback.message}</p>}
      </section>
    </div>
  </section>;
}
