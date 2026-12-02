import { useState } from "react";
import { createRoot } from "react-dom/client";
import { Home } from "./Home";
import { Profile } from "./Profile";
import { Library, type LibraryRequest } from "./Library";
import { Brand } from "./visual";
import "./tokens.css";
import "./style.css";
import "./home.css";
import "./library.css";
import "./profile.css";

const pages = [
  { id: "home", label: "首页" },
  { id: "library", label: "游戏库" },
  { id: "profile", label: "个人档案" },
  { id: "settings", label: "设置" },
] as const;

function Shionari() {
  const [page, setPage] = useState<(typeof pages)[number]["id"]>("home");
  const [request, setRequest] = useState<LibraryRequest>();

  function openLibrary(next: LibraryRequest) {
    setRequest(next);
    setPage("library");
  }

  return <div className={page === "profile" ? "app-shell app-shell-profile" : "app-shell"}>
    <header className="app-header">
      <Brand />
      <nav aria-label="主导航">
        {pages.map(({ id, label }) => <button key={id} type="button" aria-current={page === id ? "page" : undefined}
          onClick={() => { setRequest(undefined); setPage(id); }}>{label}</button>)}
      </nav>
    </header>
    <main className={page === "home" ? "home-main" : page === "library" ? "library-main" : page === "profile" ? "profile-main" : "content-main"}>
      {page === "home" && <Home openLibrary={openLibrary} />}
      <Library visible={page === "library"} request={request} />
      {page === "profile" && <Profile openWork={(id) => openLibrary({ kind: "detail", id })} />}
      {page === "settings" && <section><h2>设置</h2><p>暂无可用设置。</p></section>}
    </main>
  </div>;
}

createRoot(document.getElementById("root")!).render(<Shionari />);
