import { useState, type CSSProperties } from "react";
import { createRoot } from "react-dom/client";
import { Home } from "./Home";
import { Profile } from "./Profile";
import { Library, type LibraryRequest } from "./Library";
import { Settings, useAppearance } from "./Settings";
import { backgroundStyle } from "./appearance";
import { problem } from "./WorkForm";
import { Brand } from "./visual";
import "./tokens.css";
import "./style.css";
import "./home.css";
import "./library.css";
import "./profile.css";
import "./settings.css";

const pages = [
  { id: "home", label: "首页" },
  { id: "library", label: "游戏库" },
  { id: "profile", label: "个人档案" },
  { id: "settings", label: "设置" },
] as const;

function Shionari() {
  const [page, setPage] = useState<(typeof pages)[number]["id"]>("home");
  const [request, setRequest] = useState<LibraryRequest>();
  const [importRevision, setImportRevision] = useState(0);
  const appearance = useAppearance();
  const failure = appearance.status?.kind === "error"
    ? problem(appearance.status.error, "无法保存外观设置，请重试。").message : "";

  function openLibrary(next: LibraryRequest) {
    setRequest(next);
    setPage("library");
  }

  return <div className={`app-shell app-shell-${page}`} data-motion={appearance.value?.motion ?? "system"}
    style={appearance.value && backgroundStyle(appearance.value) as CSSProperties}>
    <header className="app-header">
      <Brand />
      <nav aria-label="主导航">
        {pages.map(({ id, label }) => <button key={id} type="button" aria-current={page === id ? "page" : undefined}
          onClick={() => { setRequest(undefined); setPage(id); }}>{label}</button>)}
      </nav>
    </header>
    <main className={page === "home" ? "home-main" : page === "library" ? "library-main" : page === "profile" ? "profile-main" : "settings-main"}>
      {page === "home" && <Home openLibrary={openLibrary} importRevision={importRevision} />}
      <Library visible={page === "library"} request={request}
        onImportSaved={() => setImportRevision((revision) => revision + 1)} />
      {page === "profile" && <Profile openWork={(id) => openLibrary({ kind: "detail", id })} />}
      {page === "settings" && <Settings appearance={appearance} />}
    </main>
    {appearance.windowError && !failure && !appearance.failedTicket && <aside className="appearance-feedback" aria-label="窗口操作">
      <p role="alert">{appearance.windowError}</p>
      <button type="button" onClick={appearance.dismissWindowError}>知道了</button>
    </aside>}
    {(failure || appearance.closeFailed || appearance.failedTicket) && <aside className="appearance-feedback" aria-label="设置保存">
      <p role="alert">{appearance.windowError || failure || "无法完成关闭，请重试。"}</p>
      <div className="row">
        <button type="button" onClick={appearance.retry}>重试保存</button>
        {appearance.failedTicket && <button type="button" onClick={appearance.skipSave}>跳过本次保存并继续</button>}
        {appearance.closeFailed && <button type="button" onClick={appearance.discardAndClose}>放弃未保存更改并退出</button>}
      </div>
    </aside>}
  </div>;
}

createRoot(document.getElementById("root")!).render(<Shionari />);
