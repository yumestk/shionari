import { useState } from "react";
import { createRoot } from "react-dom/client";
import { Library } from "./Library";
import "./style.css";

const pages = [
  { id: "home", label: "首页" },
  { id: "library", label: "游戏库" },
  { id: "settings", label: "设置" },
] as const;

function Shionari() {
  const [page, setPage] = useState<(typeof pages)[number]["id"]>("library");
  return (
    <>
      <header>
        <h1>Shionari（潮鳴り）</h1>
        <nav aria-label="主导航">
          {pages.map(({ id, label }) => (
            <button key={id} type="button" aria-current={page === id ? "page" : undefined}
              onClick={() => setPage(id)}>{label}</button>
          ))}
        </nav>
      </header>
      <main>
        {page === "home" && <section><h2>首页</h2><button type="button" onClick={() => setPage("library")}>打开游戏库</button></section>}
        <Library visible={page === "library"} />
        {page === "settings" && <section><h2>设置</h2><p>暂无可用设置。</p></section>}
      </main>
    </>
  );
}

createRoot(document.getElementById("root")!).render(<Shionari />);
