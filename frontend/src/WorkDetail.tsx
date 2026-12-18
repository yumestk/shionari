import { useRef, useState, type ReactNode, type Ref } from "react";
import type { WorkSummary } from "../bindings/github.com/yumestk/shionari/internal/library";
import { Backdrop } from "./Backdrop";
import { VNDBFields } from "./ImportView";
import { progressLabels } from "./catalog";
import { summaryDuration } from "./playDisplay";
import { PlayHistory, usePlayHistory } from "./PlayHistory";
import { EditArchive, PersonalArchive, type ArchiveEditor } from "./PersonalArchive";
import { Artwork } from "./coast/Artwork";

const tabs = [{ id: "summary", label: "作品简介" }, { id: "personal", label: "个人档案" }, { id: "history", label: "游玩记录" }] as const;

export function WorkDetail({ work, busy, running, clockUnavailable, back, edit, favorite, headingRef, saved, children }: {
  work: WorkSummary; busy: boolean; running: boolean; clockUnavailable: boolean;
  back: () => void; edit: () => void; favorite: () => void; headingRef: Ref<HTMLHeadingElement>; saved: (work: WorkSummary) => void; children: ReactNode;
}) {
  const [tab, setTab] = useState<(typeof tabs)[number]["id"]>("summary");
  const [editor, setEditor] = useState<ArchiveEditor>();
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const { history, error } = usePlayHistory(work.id, running);
  const studio = work.vndb?.developers?.join("、");
  const release = work.vndb?.released === "TBA" ? "待定" : work.vndb?.released;

  return <article className="detail-scene">
    <div className="detail-hero">
      <Backdrop cover={work.coverRef} background={work.backgroundRef} />
      <div className="detail-top">
        <button className="library-quiet" type="button" onClick={back}>‹ 返回游戏库</button>
        <button className="library-quiet" type="button" disabled={busy} onClick={edit}>编辑作品</button>
      </div>
      <div className="detail-intro">
        <div className="detail-poster"><span className="cover library-art"><Artwork work={work} /></span></div>
        <div className="detail-lede">
          <h2 ref={headingRef} id="detail-title" tabIndex={-1}>{work.title}</h2>
          {(studio || release) && <p className="detail-meta">{[studio, release].filter(Boolean).join("　·　")}</p>}
          {children}
          <div className="row detail-facts">
            <span>{progressLabels[work.progress as keyof typeof progressLabels]}</span>
            <button type="button" className="library-quiet" aria-pressed={work.favorite} disabled={busy} onClick={favorite}>
              {work.favorite ? "已收藏" : "收藏"}
            </button>
            <span>累计游玩 <strong>{history ? summaryDuration(history.totalMs) : error ? "读取失败" : "读取中"}</strong></span>
          </div>
        </div>
      </div>
    </div>
    <div className="detail-tabs">
      <div role="tablist" aria-label="作品详情" className="row">
        {tabs.map(({ id, label }, index) => <button type="button" role="tab" key={id}
          ref={(node) => { tabRefs.current[id] = node; }} id={`work-tab-${id}`}
          aria-controls={`work-panel-${id}`} aria-selected={tab === id} tabIndex={tab === id ? 0 : -1}
          onClick={() => setTab(id)} onKeyDown={(event) => {
            const next = event.key === "ArrowLeft" ? tabs[(index + tabs.length - 1) % tabs.length].id
              : event.key === "ArrowRight" ? tabs[(index + 1) % tabs.length].id
              : event.key === "Home" ? tabs[0].id : event.key === "End" ? tabs[tabs.length - 1].id : undefined;
            if (!next) return;
            event.preventDefault();
            setTab(next);
            tabRefs.current[next]?.focus();
          }}>{label}</button>)}
      </div>
      <section role="tabpanel" id="work-panel-summary" aria-labelledby="work-tab-summary" tabIndex={0} hidden={tab !== "summary"}>
        <div className="detail-summary">
          <p className="synopsis">{work.synopsis.trim() || "暂无简介。"}</p>
          <dl className="detail-metadata">
            <dt>启动路径</dt><dd>{work.launchPath ?? "未设置"}</dd>
            {work.vndb && <VNDBFields value={work.vndb} />}
          </dl>
        </div>
      </section>
      <section role="tabpanel" id="work-panel-personal" aria-labelledby="work-tab-personal" tabIndex={0} hidden={tab !== "personal"}>
        <PersonalArchive work={work} history={history} error={error} edit={() => setEditor({ kind: "personal" })} />
      </section>
      <section role="tabpanel" id="work-panel-history" aria-labelledby="work-tab-history" tabIndex={0} hidden={tab !== "history"}>
        <PlayHistory edit={(record) => setEditor({ kind: "manual", record })} remove={(record) => setEditor({ kind: "delete", record })} history={history} error={error} running={running} clockUnavailable={clockUnavailable} />
      </section>
    </div>
    {editor && <EditArchive work={work} editor={editor} saved={saved} close={() => setEditor(undefined)} />}
  </article>;
}
