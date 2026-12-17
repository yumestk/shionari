import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Events } from "@wailsio/runtime";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { AppDetails } from "../bindings/github.com/yumestk/shionari/models";
import type { Appearance } from "../bindings/github.com/yumestk/shionari/internal/storage";
import { AppearanceWrites, type AppearanceStatus } from "./appearance";
import { BackupPanel } from "./BackupPanel";
import { Brand } from "./visual";
import { problem } from "./WorkForm";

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

export function useAppearance() {
  const [value, setValue] = useState<Appearance>();
  const [defaults, setDefaults] = useState<Appearance>();
  const [loadError, setLoadError] = useState("");
  const [status, setStatus] = useState<AppearanceStatus>();
  const [closing, setClosing] = useState(false);
  const [closeFailed, setCloseFailed] = useState(false);
  const [failedTicket, setFailedTicket] = useState<string>();
  const [windowError, setWindowError] = useState("");
  const closingNow = useRef(false);
  const current = useRef<Appearance>();
  const [writes] = useState(() => new AppearanceWrites((next) => Native.SaveAppearance(next), setStatus));

  function load() {
    setLoadError("");
    void Native.GetAppearance().then((settings) => {
      current.current = settings.preferences;
      setValue(settings.preferences);
      setDefaults(settings.defaults);
    }).catch((error) => setLoadError(problem(error, "无法读取外观设置。").message));
  }

  useEffect(() => {
    const off = Events.On("appearance:flush", () => {
      if (closingNow.current) return;
      closingNow.current = true;
      setClosing(true);
      setCloseFailed(false);
      void writes.flush().then(async (saved) => {
        if (saved) await Native.FinishAppearanceClose();
        else throw new Error("外观设置未保存");
      }).catch(() => {
        closingNow.current = false;
        setClosing(false);
        setCloseFailed(true);
      });
    });
    let latest = 0n;
    const offError = Events.On("window:error", ({ data }) => setWindowError(data));
    const offTicket = Events.On("window:flush", ({ data: ticket }) => {
      const id = BigInt(ticket);
      if (id <= latest) return;
      latest = id;
      setFailedTicket(undefined);
      closingNow.current = true;
      setClosing(true);
      setWindowError("");
      let timer: ReturnType<typeof setTimeout>;
      const timeout = new Promise<boolean>(resolve => {
        timer = setTimeout(() => resolve(false), 8000);
      });
      void Promise.race([writes.flush(), timeout]).then(async saved => {
        if (id !== latest) return;
        await Native.FinishWindowSave(ticket, saved);
        if (id === latest && !saved) setFailedTicket(ticket);
      }).catch(() => {
        if (id === latest) setWindowError("无法确认窗口操作，请重试。");
      }).finally(() => {
        clearTimeout(timer);
        if (id !== latest) return;
        closingNow.current = false;
        setClosing(false);
      });
    });
    load();
    return () => { off(); offError(); offTicket(); };
  }, [writes]);

  function change(patch: Partial<Appearance>) {
    if (closingNow.current || !current.current) return;
    const next = { ...current.current, ...patch };
    current.current = next;
    setValue(next);
    setFailedTicket(undefined);
    writes.change(next);
  }

  return {
    value, defaults, closing, loadError, load, change, status, closeFailed,
    windowError, dismissWindowError: () => setWindowError(""),
    failedTicket,
    skipSave: () => {
      if (!failedTicket) return;
      setWindowError("");
      setFailedTicket(undefined);
      void Native.SkipWindowSave(failedTicket).catch(() => setWindowError("无法继续，请重新尝试窗口操作。"));
    },
    retry: async () => {
      if (await writes.flush()) {
        setWindowError("");
        setFailedTicket(undefined);
      }
    },
    flush: () => writes.flush(),
    discardAndClose: () => { void Native.FinishAppearanceClose(); },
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
        {details?.trayEnabled && <section className="settings-block" aria-label="游戏计时">
          <p className="settings-muted">跟踪游戏时，关闭窗口会隐藏到托盘。单击托盘图标或再次启动可显示窗口。</p>
          <button type="button" disabled={appearance.closing}
            onClick={() => void run(Native.RequestStopAndQuit)}>退出并停止本库当前计时</button>
        </section>}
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
