import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { WorkInput } from "../bindings/github.com/yumestk/shionari/internal/library";
import { progressLabels } from "./catalog";

export function problem(error: unknown, fallback: string) {
  const cause = error instanceof Error ? error.cause : undefined;
  if (cause && typeof cause === "object" && "message" in cause && typeof cause.message === "string") {
    const field = "field" in cause && typeof cause.field === "string" ? cause.field : undefined;
    return { message: cause.message, field };
  }
  return { message: fallback };
}

export function Cover({ reference, lazy = false }: { reference: string | null; lazy?: boolean }) {
  const [broken, setBroken] = useState<string | null>(null);
  return (
    <span className="cover">
      {reference && reference !== broken ? (
        <img src={`/${reference}`} alt="" loading={lazy ? "lazy" : "eager"} onError={() => setBroken(reference)} />
      ) : <span>无封面</span>}
    </span>
  );
}

export function WorkForm({ work, busy, error, save, cancel, children, saveLabel, cancelLabel, pathChanged, pathLocked }: {
  work?: Partial<WorkInput>;
  children?: ReactNode;
  saveLabel?: string;
  cancelLabel?: string;
  pathChanged?: () => void;
  pathLocked?: boolean;
  busy: boolean;
  error?: { message: string; field?: string };
  save: (input: WorkInput) => void;
  cancel: () => void;
}) {
  const [form, setForm] = useState<WorkInput>({
    title: work?.title ?? "",
    synopsis: work?.synopsis ?? "",
    launchPath: work?.launchPath ?? null,
    progress: work?.progress ?? "unplayed",
    favorite: work?.favorite ?? false,
  });
  const [clearedError, setClearedError] = useState<typeof error>();
  const formRef = useRef<HTMLFormElement>(null);
  const activeError = error !== clearedError ? error : undefined;

  useEffect(() => {
    if (error?.field && !busy) {
      const control = formRef.current?.elements.namedItem(error.field);
      if (control instanceof HTMLElement) control.focus();
    }
  }, [error, busy]);

  function fieldProps(field: keyof WorkInput) {
    const invalid = activeError?.field === field;
    return { "aria-invalid": invalid, "aria-describedby": invalid ? "form-feedback" : undefined };
  }

  function change<K extends keyof WorkInput>(field: K, value: WorkInput[K]) {
    if (field === "launchPath") pathChanged?.();
    setForm((current) => ({ ...current, [field]: value }));
    if (activeError?.field === field) setClearedError(error);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    save(pathLocked ? { ...form, launchPath: work?.launchPath ?? null } : form);
  }

  return (
    <form className="work-form" ref={formRef} aria-labelledby="library-heading" onSubmit={submit} noValidate>
      <fieldset disabled={busy}>
        <legend>作品档案</legend>
        <div className="field">
          <label htmlFor="title">作品名称（必填）</label>
          <input id="title" name="title" required {...fieldProps("title")}
            value={form.title} onChange={(event) => change("title", event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="synopsis">简介</label>
          <textarea id="synopsis" name="synopsis" rows={3} {...fieldProps("synopsis")}
            value={form.synopsis} onChange={(event) => change("synopsis", event.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="launchPath">启动路径（可选）</label>
          <input id="launchPath" name="launchPath" spellCheck={false} readOnly={pathLocked} {...fieldProps("launchPath")}
            value={(pathLocked ? work?.launchPath : form.launchPath) ?? ""} onChange={(event) => change("launchPath", event.target.value || null)} />
          {pathLocked && <small>游戏启动或跟踪占位期间，启动路径只读。</small>}
        </div>
        <div className="field">
          <label htmlFor="progress">游玩进度</label>
          <select id="progress" name="progress" {...fieldProps("progress")}
            value={form.progress} onChange={(event) => change("progress", event.target.value)}>
            {Object.entries(progressLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </div>
        <div className="row checkbox">
          <input id="favorite" name="favorite" type="checkbox" checked={form.favorite}
            onChange={(event) => change("favorite", event.target.checked)} />
          <label htmlFor="favorite">收藏</label>
        </div>
        {children}
        <div className="row">
          <button type="submit">{busy ? "正在保存…" : saveLabel ?? "保存作品"}</button>
          <button type="button" onClick={cancel}>{cancelLabel ?? "取消编辑"}</button>
        </div>
      </fieldset>
      <p role="alert" id="form-feedback">{activeError?.message}</p>
    </form>
  );
}
