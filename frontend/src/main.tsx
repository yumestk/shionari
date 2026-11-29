import { useCallback, useEffect, useState, type FormEvent } from "react";
import { createRoot } from "react-dom/client";
import { App as Native } from "../bindings/github.com/yumestk/shionari";
import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import "./style.css";

const pages = [
  { id: "home", label: "首页" },
  { id: "library", label: "游戏库" },
  { id: "settings", label: "设置" },
] as const;

function problem(error: unknown) {
  if (error instanceof Error && error.cause && typeof error.cause === "object") {
    const cause = error.cause;
    if ("code" in cause && typeof cause.code === "string" &&
        "message" in cause && typeof cause.message === "string") {
      return { code: cause.code, message: cause.message };
    }
  }
}

function newestFirst(a: WorkSummary, b: WorkSummary) {
  if (a.createdAtUtcMs !== b.createdAtUtcMs) {
    return b.createdAtUtcMs - a.createdAtUtcMs;
  }
  if (a.id === b.id) return 0;
  return BigInt(a.id) < BigInt(b.id) ? 1 : -1;
}

function Library({ visible }: { visible: boolean }) {
  const [works, setWorks] = useState<WorkSummary[]>([]);
  const [title, setTitle] = useState("");
  const [launchPath, setLaunchPath] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [readError, setReadError] = useState("");
  const [feedback, setFeedback] = useState("");
  const [fieldError, setFieldError] = useState<"title" | "launchPath">();

  const reload = useCallback(async () => {
    setLoading(true);
    setReadError("");
    try {
      setWorks((await Native.ListWorks()) ?? []);
    } catch (error) {
      setReadError(problem(error)?.message ?? "无法读取游戏库，请重试。");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  async function createWork(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (saving || loading || readError) return;
    setSaving(true);
    setFeedback("");
    setFieldError(undefined);
    try {
      const saved = await Native.CreateWork({ title, launchPath: launchPath || null });
      setWorks((current) => [...current, saved].sort(newestFirst));
      setTitle("");
      setLaunchPath("");
      setFeedback("已添加作品。");
    } catch (error) {
      const failure = problem(error);
      if (failure?.code === "INVALID_TITLE") {
        setFieldError("title");
        setFeedback("请输入有效的作品名称。");
      } else if (failure?.code === "INVALID_LAUNCH_PATH") {
        setFieldError("launchPath");
        setFeedback("请输入有效的启动路径。");
      } else if (failure?.code === "STORAGE_UNAVAILABLE") {
        setFeedback(failure.message);
      } else {
        setFeedback("保存结果未确认。请在列表刷新后确认作品是否已保存。");
        await reload();
      }
    } finally {
      setSaving(false);
    }
  }

  function clearFieldError(field: "title" | "launchPath") {
    if (fieldError === field) {
      setFieldError(undefined);
      setFeedback("");
    }
  }

  return (
    <section hidden={!visible} aria-labelledby="library-heading">
      <h2 id="library-heading">游戏库</h2>
      {loading && <p role="status">正在读取游戏库…</p>}
      {readError && (
        <div>
          <p role="alert">{readError}</p>
          <button type="button" onClick={() => void reload()}>重试读取</button>
        </div>
      )}
      <form onSubmit={(event) => void createWork(event)} aria-labelledby="add-heading">
        <h3 id="add-heading">添加作品</h3>
        <fieldset disabled={loading || saving || Boolean(readError)}>
          <label htmlFor="title">作品名称</label>
          <input id="title" value={title} aria-required="true"
            aria-invalid={fieldError === "title"}
            aria-describedby={fieldError === "title" ? "save-feedback" : undefined}
            onChange={(event) => { setTitle(event.target.value); clearFieldError("title"); }} />
          <label htmlFor="launch-path">启动路径（可选）</label>
          <input id="launch-path" value={launchPath} spellCheck={false}
            aria-invalid={fieldError === "launchPath"}
            aria-describedby={fieldError === "launchPath" ? "save-feedback" : undefined}
            onChange={(event) => { setLaunchPath(event.target.value); clearFieldError("launchPath"); }} />
          <button type="submit">{saving ? "正在保存…" : "添加作品"}</button>
        </fieldset>
        <p id="save-feedback" role="status">{feedback}</p>
      </form>
      {!loading && !readError && (works.length === 0 ? <p>游戏库暂无作品。</p> : (
        <ul>
          {works.map((work) => (
            <li key={work.id}>
              <strong>{work.title}</strong>
              {work.launchPath && <span className="path">{work.launchPath}</span>}
            </li>
          ))}
        </ul>
      ))}
    </section>
  );
}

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
