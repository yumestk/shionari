import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { Annotation, bridge, Candidate, Configuration, Line, Saved, Snapshot, Status } from "./bridge";
import { isNewerSnapshot, lookupIsCurrent, readingSync } from "./reading-sync";
import "./reader.css";

import dialogueText from "../../cmd/publisher/dialogue.txt?raw";

const sample=dialogueText.trim().split("\n");
const segmenter = typeof Intl.Segmenter === "function" ? new Intl.Segmenter("ja") : null;
const qaMode = new URLSearchParams(location.search).get("qa");
type Target = { offset: number; anchor: HTMLElement; started: number; keyboard: boolean; text: string; line?: Line; preferred?: Saved };
type Answer = Target & { candidates: Candidate[]; revision: number };
type Capture = { offset:number; lemma:string|null; fromEventMs:number; backendRoundTripMs:number };
const captures: Capture[] = [];
const streamQA = qaMode==="stream" || qaMode==="live";
type Painted = { id: number; seq: number; receivedUs: number; committedUs: number; paintedUs: number };
const painted: Painted[] = [];
const frontend = { snapshots:0, readerCommits:0, lineCommits:0, longTasks:0, maxLongTaskMs:0 };
const liveState: { snapshot?: Snapshot } = {};
if (streamQA && PerformanceObserver.supportedEntryTypes?.includes("longtask")) {
  new PerformanceObserver(list => {
    for (const entry of list.getEntries()) {
      frontend.longTasks++;
      frontend.maxLongTaskMs=Math.max(frontend.maxLongTaskMs,entry.duration);
    }
  }).observe({type:"longtask",buffered:true});
}
const workLabels: Record<string,string> = {rain:"雨夜来信",clock:"停摆的时钟"};
const sourceLabels: Record<string,string> = {manual:"手动",replay:"本地回放",ws:"实时 WebSocket"};
const statusLabels: Record<string,string> = {reading:"待接收",finished:"回放结束",connecting:"正在连接",connected:"接收中",reconnecting:"连接中断，正在重试",stopped:"已停止"};

function characters(text: string) {
  if (segmenter) return Array.from(segmenter.segment(text), ({ segment, index }) => ({ segment, index }));
  let index=0;
  return Array.from(text, segment => {
    const span={segment,index};
    index+=segment.length;
    return span;
  });
}

function terms(pos: string[] | null) {
  const labels=pos?.map(tag => {
    if (/^v[125ks]/.test(tag)) return "动词";
    if (tag.startsWith("adj-i")) return "い形容词";
    if (tag === "adj-na") return "な形容词";
    if (tag.startsWith("n")) return "名词";
    if (tag.startsWith("adv")) return "副词";
    if (tag === "prt") return "助词";
    if (tag === "int") return "感叹词";
    return "";
  }).filter(Boolean);
  return Array.from(new Set(labels)).join(" / ");
}

function Reader() {
  const [status,setStatus]=useState<Status>();
  const [snapshot,setSnapshot]=useState<Snapshot>();
  const latestState=useRef<Snapshot>();
  const [work,setWork]=useState("rain");
  const [kind,setKind]=useState("manual");
  const [url,setURL]=useState("ws://127.0.0.1:12345/api/ws/text/origin");
  const [setupBusy,setSetupBusy]=useState(false);
  const [holdLookup,setHoldLookup]=useState(true);
  const [historyOpen,setHistoryOpen]=useState(false);
  const [historyLine,setHistoryLine]=useState<Line>();
  const [held,setHeld]=useState<Line>();
  const [savedContext,setSavedContext]=useState<Saved>();
  const latest=snapshot?.lines.at(-1);
  const viewingHistory=historyLine?.generation===snapshot?.generation ? historyLine : undefined;
  const holdingLookup=held?.generation===snapshot?.generation ? held : undefined;
  const line=viewingHistory??holdingLookup??latest;
  const text=savedContext?.text??line?.text??"";
  const sentenceCurrent=useRef("");
  sentenceCurrent.current=text;
  const visible=useRef<Line>();
  visible.current=savedContext?undefined:line;
  const [replay,setReplay]=useState(sample);
  const [interval,setIntervalMS]=useState(2500);
  const unread=latest && line && latest.generation===line.generation ? Math.max(0,latest.seq-line.seq) : 0;
  const [draft,setDraft]=useState("");
  const [input,setInput]=useState(false);
  const [size,setSize]=useState(30);
  const [mode,setMode]=useState("delay");
  const [ruby,setRuby]=useState(false);
  const identity=savedContext?`saved:${savedContext.key}`:`${line?.generation??0}:${line?.seq??0}`;
  const [annotated,setAnnotated]=useState<{identity:string; values:Annotation[]}>();
  const annotations=ruby&&annotated?.identity===identity ? annotated.values : [];
  const [answer,setAnswer]=useState<Answer>();
  const [candidate,setCandidate]=useState(0);
  const [readingOption,setReadingOption]=useState(0);
  const [expanded,setExpanded]=useState(false);
  const [saved,setSaved]=useState<Saved[]>();
  const [message,setMessage]=useState("");
  const [busy,setBusy]=useState(false);
  const [focused,setFocused]=useState(-1);
  const [selectedSense,setSelectedSense]=useState<number>();
  const revision=useRef(0);
  const stamp=useRef<number>();
  const hover=useRef<number>();
  const closeTimer=useRef<number>();
  const running=useRef(false);
  const pending=useRef<Target>();
  const pinned=useRef(false);
  const panel=useRef<HTMLElement>(null);
  const sources=useRef<HTMLDetailsElement>(null);
  const reading=useRef<HTMLParagraphElement>(null);
  const typed=useRef<HTMLTextAreaElement>(null);
  const last=useRef<number>();
  const roundTrip=useRef(0);
  const chars=useMemo(() => characters(text),[text]);
  const active=answer?.candidates[candidate];
  const forms=active ? [active,...(active.variants??[])] : [];
  const selected=forms[readingOption] ?? active;
  const sense=selected?.senses.find(s => s.index===selectedSense) ?? selected?.senses[0];

  useEffect(() => { void bridge.status().then(setStatus).catch(() => setStatus({ready:false,message:"无法连接词典服务",entries:0})); },[]);
  const annotationWork=useRef<{ text:string; apply:(value:Annotation[])=>void }>();
  const annotating=useRef(false);
  useEffect(() => {
    let current=true;
    if (ruby && status?.ready && text) {
      annotationWork.current={text,apply:values=>{if(current)setAnnotated({identity,values});}};
      if (!annotating.current) {
        annotating.current=true;
        void (async()=>{
          try {
            while(annotationWork.current) {
              const task=annotationWork.current;
              annotationWork.current=undefined;
              try { task.apply(await bridge.annotate(task.text)??[]); }
              catch { task.apply([]); }
            }
          } finally {annotating.current=false;}
        })();
      }
    }
    return () => {current=false;annotationWork.current=undefined;};
  },[ruby,identity,text,status?.ready]);

  function hide() {
    clearTimeout(hover.current);
    clearTimeout(closeTimer.current);
    revision.current++;
    pending.current=undefined;
    pinned.current=false;
    last.current=undefined;
    setAnswer(undefined);
    setHeld(undefined);
  }

  function apply(next: Snapshot) {
    const old=latestState.current;
    if (!isNewerSnapshot(old,next)) return;
    latestState.current=next;
    if (streamQA) { liveState.snapshot=next; frontend.snapshots++; }
    if (old?.generation!==next.generation) {
      hide();
      setHistoryLine(undefined);
      setSavedContext(undefined);
    }
    setSnapshot(next);
  }

  useEffect(()=>readingSync({
    snapshot:bridge.snapshot,subscribe:bridge.readingChanged,
    applied:()=>latestState.current?.revision??-1,apply,
  }),[]);

  const previousIdentity=useRef("");
  useLayoutEffect(()=>{
    if(previousIdentity.current!==identity){
      previousIdentity.current=identity;
      hide();
      setFocused(-1);
    }
  },[identity]);

  useLayoutEffect(()=>{
    if (streamQA) frontend.readerCommits++;
  });
  useLayoutEffect(()=>{
    if(!streamQA || !line || savedContext)return;
    frontend.lineCommits++;
    const match=line.text.match(/〔(\d+)〕$/);
    if(!match)return;
    requestAnimationFrame(()=>requestAnimationFrame(()=>{
      if(visible.current?.generation!==line.generation || visible.current?.seq!==line.seq || painted.length>=12000)return;
      painted.push({id:Number(match[1]),seq:line.seq,receivedUs:line.receivedUs,committedUs:line.committedUs,
        paintedUs:Math.round((performance.timeOrigin+performance.now())*1000)});
    }));
  },[identity]);

  async function begin(config: Configuration) {
    if(setupBusy)return;
    setSetupBusy(true);
    try {
      apply(await bridge.start(config));
      if(sources.current)sources.current.open=false;
      setMessage("");
    }
    catch(error){setMessage(String(error));}
    finally {setSetupBusy(false);}
  }

  async function stop() {
    if(setupBusy)return;
    setSetupBusy(true);
    try {apply(await bridge.stop());}
    catch {setMessage("暂时无法停止来源。");}
    finally {setSetupBusy(false);}
  }

  async function submit() {
    if(setupBusy)return;
    setSetupBusy(true);
    try {
      apply(await bridge.paste(work,draft));
      setKind("manual");
      setInput(false);
      hide();
      setHistoryLine(undefined);
      setSavedContext(undefined);
      setMessage("");
    } catch(error) {setMessage(String(error));}
    finally {setSetupBusy(false);}
  }

  useEffect(() => { if (input) typed.current?.focus(); },[input]);

  async function drain() {
    if (running.current) return;
    running.current=true;
    try {
      while (pending.current) {
        const target=pending.current;
        pending.current=undefined;
        const ticket=revision.current;
        const started=performance.now();
        try {
          const reply=await bridge.lookup(target.text,target.offset,target.line);
          if (lookupIsCurrent(ticket,revision.current,target.text,sentenceCurrent.current,target.line,visible.current)) {
            roundTrip.current=performance.now()-started;
            const wanted=target.preferred;
            const result=reply.candidates.findIndex(c=>wanted?.id===c.id);
            const term=reply.candidates[result];
            const option=term ? [term,...(term.variants??[])].findIndex(v=>v.lemma===wanted?.lemma&&v.reading===wanted?.reading) : -1;
            setCandidate(Math.max(0,result));
            setReadingOption(Math.max(0,option));
            setSelectedSense(option>=0?wanted?.sense:undefined);
            setExpanded(option>0||Boolean(option>=0&&wanted&&wanted.sense>1));
            setAnswer({...target,candidates:reply.candidates,revision:ticket});
            setMessage("");
          }
        } catch {
          if (lookupIsCurrent(ticket,revision.current,target.text,sentenceCurrent.current,target.line,visible.current)) {
            setAnswer(undefined);setMessage("查词失败，可以返回最新对白后重试。");setHeld(undefined);
          }
        }
      }
    } finally {
      running.current=false;
    }
  }

  function point(anchor: HTMLElement,kind:"pointer"|"click"|"keyboard",sentence=text,preferred?: Saved) {
    const offset=Number(anchor.dataset.offset);
    const targetLine=visible.current;
    if (targetLine && targetLine.generation!==latestState.current?.generation) return;
    if (!status?.ready || (kind==="pointer" && (mode==="click"||pinned.current))) return;
    clearTimeout(closeTimer.current);
    if (kind==="pointer" && (last.current===offset || (active && offset>=active.start && offset<active.end && last.current===answer?.offset))) return;
    clearTimeout(hover.current);
    last.current=offset;
    pinned.current=kind!=="pointer";
    revision.current++;
    pending.current=undefined;
    if(holdLookup && targetLine && !preferred) setHeld(targetLine);
    const target={offset,anchor,started:performance.now(),keyboard:kind==="keyboard",text:sentence,line:targetLine,preferred};

    const enqueue=() => {pending.current=target; void drain();};
    if (kind==="pointer" && mode==="delay" && !answer) hover.current=window.setTimeout(enqueue,50);
    else enqueue();
  }

  function scheduleHide() {
    if(pinned.current) return;
    clearTimeout(hover.current);
    revision.current++;
    pending.current=undefined;
    last.current=undefined;
    clearTimeout(closeTimer.current);
    closeTimer.current=window.setTimeout(hide,190);
  }

  useLayoutEffect(() => {
    if (!answer || !panel.current) return;
    const el=panel.current;
    function place() {
      if (!answer || !reading.current || !answer.anchor.isConnected) return;
      const anchor=answer.anchor.getBoundingClientRect();
      const block=reading.current.getBoundingClientRect();
      const pad=10;
      const bottom=window.innerHeight;
      el.style.maxHeight="";
      const needed=el.offsetHeight;
      const belowBlock=bottom-block.bottom-pad*2;
      const aboveBlock=block.top-pad*2;
      const below=bottom-anchor.bottom-pad*2;
      const above=anchor.top-pad*2;
      const gap=6;
      let top: number;
      if (belowBlock>=needed) top=block.bottom+gap;
      else if (aboveBlock>=needed) top=block.top-needed-gap;
      else if (below>=above) {
        el.style.maxHeight=Math.max(100,below)+"px";
        top=anchor.bottom+gap;
      } else {
        el.style.maxHeight=Math.max(100,above)+"px";
        top=anchor.top-el.offsetHeight-gap;
      }
      el.style.left=Math.max(pad,Math.min(anchor.left,window.innerWidth-el.offsetWidth-pad))+"px";
      el.style.top=Math.max(pad,Math.min(top,bottom-el.offsetHeight-pad))+"px";
    }
    place();
    const observer=new ResizeObserver(place);
    observer.observe(el);
    observer.observe(answer.anchor);
    window.addEventListener("resize",place);
    return () => {observer.disconnect();window.removeEventListener("resize",place);};
  },[answer,candidate,readingOption,expanded,size]);

  useLayoutEffect(() => {
    if (!answer) return;
    if (answer.keyboard) panel.current?.focus();
    if (!qaMode || stamp.current===answer.revision) return;
    stamp.current=answer.revision;
    const backendRoundTripMs=roundTrip.current;
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (revision.current!==answer.revision || !panel.current?.isConnected) return;
      captures.push({
        offset:answer.offset,lemma:answer.candidates[0]?.lemma??null,
        fromEventMs:performance.now()-answer.started,backendRoundTripMs,
      });
    }));
  },[answer]);

  useEffect(() => {
    function escape(event: KeyboardEvent) {
      if (event.key!=="Escape") return;
      if (answer || pinned.current || last.current!==undefined) {
        if (panel.current?.contains(document.activeElement)) reading.current?.focus();
        hide();
      } else if (saved) setSaved(undefined);
      else setInput(false);
    }
    window.addEventListener("keydown",escape);
    return () => window.removeEventListener("keydown",escape);
  },[answer,saved]);

  async function openSaved() {
    try {setSaved(await bridge.saved());}
    catch {setMessage("暂时无法读取收藏。");}
  }

  async function saveWord() {
    if (!active || !selected || !answer || !sense || busy) return;
    setBusy(true);
    const generation=latestState.current?.generation;
    try {
      await bridge.save(answer.text,answer.offset,active.id,sense.index,selected.lemma,selected.reading,answer.line);
      if(generation===latestState.current?.generation)setMessage("已收藏 "+selected.lemma);
    } catch(error) {if(generation===latestState.current?.generation)setMessage("收藏失败。"+String(error));}
    finally {setBusy(false);}
  }

  function grapheme(part: typeof chars[number]) {
    const highlight=active && part.index<active.end && part.index+part.segment.length>active.start;
    return <span key={part.index} data-offset={part.index}
      className={(highlight?"hit ":"")+(chars[focused]?.index===part.index?"caret":"")}>{part.segment}</span>;
  }

  function decorate() {
    const nodes: React.ReactNode[]=[];
    let at=0;
    for (const a of annotations) {
      while (at<chars.length && chars[at].index<a.start) nodes.push(grapheme(chars[at++]));
      if (chars[at]?.index!==a.start) continue;
      const group: React.ReactNode[]=[];
      let to=at;
      while (to<chars.length && chars[to].index<a.end) group.push(grapheme(chars[to++]));
      if ((chars[to]?.index??text.length)!==a.end) continue;
      at=to;
      nodes.push(<ruby key={"ruby"+a.start}>{group}<rt>{a.reading}</rt></ruby>);
    }
    while (at<chars.length) nodes.push(grapheme(chars[at++]));
    return nodes;
  }

  return <>
    <header className="bar">
      <div><h1>Shionari <span>阅读窗</span></h1><span className="source">{workLabels[snapshot?.work??"rain"]} · {sourceLabels[snapshot?.kind??"manual"]}</span></div>
      <nav aria-label="阅读操作">
        <button type="button" onClick={() => {hide();setInput(!input);}}>粘贴</button>
        <button type="button" onClick={() => {
          void bridge.pickText().then(t => {
            if(!t)return;
            setReplay(t.split(/\r?\n|\r/).filter(line=>line.trim()));
            setKind("replay");
            if(sources.current)sources.current.open=true;
          }).catch(()=>setMessage("未能打开 UTF-8 文本。"));
        }}>打开文本</button>
        <button type="button" onClick={() => {hide();void openSaved();}}>收藏</button>
        <details className="settings"><summary>阅读设置</summary>
          <label>取词方式<select value={mode} onChange={event => {hide();setMode(event.target.value);}}>
            <option value="delay">短延迟悬停</option><option value="instant">即时悬停</option><option value="click">主动点击</option>
          </select></label>
          <label>字号 <output>{size}</output><input aria-label="字号" type="range" min="18" max="42" value={size} onChange={event=>setSize(+event.target.value)}/></label>
          <label className="check"><input id="hold-lookup" type="checkbox" checked={holdLookup} onChange={event=>{hide();setHoldLookup(event.target.checked);}}/> 查词时保留原句</label>
          <label className="check"><input type="checkbox" checked={ruby} onChange={event=>setRuby(event.target.checked)}/> 实验注音</label>
        </details>
      </nav>
    </header>

    <main>
      <details className="sources" ref={sources}><summary>文本来源</summary>
        <form onSubmit={event=>{event.preventDefault();void begin({work,kind,url:kind==="ws"?url:"",...(kind==="replay"?{replay,intervalMs:interval}:{})});}}>
          <label>作品<select id="work" value={work} onChange={e=>setWork(e.target.value)}>
            {Object.entries(workLabels).map(([value,label])=><option key={value} value={value}>{label}</option>)}
          </select></label>
          <label>来源<select id="kind" value={kind} onChange={e=>setKind(e.target.value)}>
            {Object.entries(sourceLabels).map(([value,label])=><option key={value} value={value}>{label}</option>)}
          </select></label>
          {kind==="ws"&&<label className="address">本机原文地址<input id="endpoint" value={url} onChange={e=>setURL(e.target.value)} required /></label>}
          {kind==="replay"&&<label>回放间隔（毫秒）<input type="number" min={50} max={60000} value={interval} onChange={e=>setIntervalMS(Number(e.target.value))}/></label>}
          <button type="submit" disabled={setupBusy}>启用来源</button>
          <button type="button" disabled={setupBusy || snapshot?.status==="stopped"} onClick={()=>void stop()}>停止接收</button>
        </form>
      </details>
      <div className="connection" role="status" data-state={snapshot?.status}>
        {snapshot?.kind==="ws" || snapshot?.kind==="replay" ? statusLabels[snapshot.status] : ""}
        {snapshot?.gap && <span>断线期间可能漏句</span>}
        {Boolean(snapshot?.counts.dropped) && <span>接收过快，已跳过部分对白</span>}
      </div>
      {input && <form onSubmit={event=>{event.preventDefault();void submit();}}>
        <label htmlFor="paste">粘贴日语原文</label>
        <textarea id="paste" ref={typed} rows={4} value={draft} onChange={event=>setDraft(event.target.value)}/>
        <button type="submit">开始阅读</button>
      </form>}
      <section className="current" aria-label="当前原句" onPointerLeave={event=>{if(!qaMode||!event.isTrusted)scheduleHide();}}>
        <p ref={reading} id="sentence" tabIndex={0} lang="ja" className="sentence"
          style={{fontSize:size}}
          aria-label={text}
          data-seq={visible.current?.seq}
          onPointerOver={event=>{
            if(qaMode&&event.isTrusted)return;
            const anchor=(event.target as HTMLElement).closest<HTMLElement>("[data-offset]");
            if(anchor)point(anchor,"pointer");
          }}
          onClick={event=>{
            const anchor=(event.target as HTMLElement).closest<HTMLElement>("[data-offset]");
            if(anchor&&!window.getSelection()?.toString())point(anchor,"click");
          }}
          onKeyDown={event=>{
            if (event.key==="ArrowLeft"||event.key==="ArrowRight") {
              event.preventDefault();
              const direction=event.key==="ArrowLeft"?-1:1;
              setFocused(i=>i<0?0:Math.max(0,Math.min(chars.length-1,i+direction)));
            }
            if (event.key==="Enter") {
              event.preventDefault();
              const part=chars[Math.max(0,focused)];
              const anchor=reading.current?.querySelector<HTMLElement>("[data-offset='"+part?.index+"']");
              if(anchor)point(anchor,"keyboard");
            }
          }}
          >{text?decorate():"等待原文"}</p>
      </section>

      <div className="session">
        <span className="dictionary" data-ready={status?.ready??false}>{status?.message??"读取词典…"}</span>
        <div>
          {latest && <button type="button" aria-expanded={historyOpen} onClick={()=>setHistoryOpen(!historyOpen)}>近期原句</button>}
          {(viewingHistory||holdingLookup||savedContext) && <button id="follow" type="button" onClick={()=>{
            hide();setHistoryLine(undefined);setSavedContext(undefined);
          }}>返回最新{unread>0?" · 有新对白":""}</button>}
        </div>
      </div>
      <div className="feedback" role="status">{message}</div>
      {historyOpen && !!snapshot?.lines.length && <section className="history" aria-label="近期原句">
        <ol>{snapshot.lines.slice().reverse().map(entry=><li key={entry.seq}>
          <button type="button" lang="ja" aria-current={!savedContext&&line?.seq===entry.seq} onClick={()=>{
            if(entry.generation!==latestState.current?.generation)return;
            hide();setSavedContext(undefined);setHistoryLine(entry);
          }}>{entry.text}</button>
        </li>)}</ol>
      </section>}

      {answer && <section className="definition" role="region" aria-label="查词释义" tabIndex={-1} ref={panel}
        onPointerEnter={()=>clearTimeout(closeTimer.current)}
        onPointerLeave={event=>{if(qaMode&&event.isTrusted)return;if(!reading.current?.contains(event.relatedTarget as Node|null))scheduleHide();}}>
        {active&&selected?<>
          <div className="word" lang="ja"><strong>{selected.lemma}</strong><span>{selected.reading}</span></div>
          <p className="context">{terms(selected.pos)}{active.surface!==selected.lemma ? "  ·  原文 "+active.surface : ""}</p>
          <ol className="senses" lang="en">
            {selected.senses.slice(0,expanded?selected.senses.length:2).map(item=>
              <li key={item.index}><button type="button" aria-pressed={sense?.index===item.index} onClick={()=>setSelectedSense(item.index)}>{item.gloss.join("; ")}</button>
                {expanded && item.notes?.length ? <small>{item.notes.join(" · ")}</small> : null}</li>)}
          </ol>
          {expanded && <div className="alternatives" aria-label="其他候选">
            {answer.candidates.map((choice,index)=><button key={choice.id} lang="ja" type="button" aria-pressed={index===candidate} onClick={()=>{setCandidate(index);setReadingOption(0);setSelectedSense(undefined);}}>{choice.lemma} <small>{choice.reading}</small></button>)}
          </div>}
          {expanded && forms.length>1 && <div className="alternatives" aria-label="写法与读音">
            {forms.map((form,index)=><button key={index} type="button" lang="ja" aria-pressed={readingOption===index}
              onClick={()=>{setReadingOption(index);setSelectedSense(undefined);}}>{form.lemma} <small>{form.reading}</small></button>)}
          </div>}
          <div className="definition-actions">
            <button type="button" onClick={hide}>关闭释义</button>
            {(answer.candidates.length>1||selected.senses.length>2||forms.length>1)&&<button type="button" aria-expanded={expanded} onClick={()=>setExpanded(!expanded)}>{expanded?"收起":"其他义项与候选"}</button>}
            <button type="button" disabled={busy} onClick={()=>void saveWord()}>{busy?"保存中…":"收藏词条"}</button>
          </div>
        </>:<div><p className="context no-match">没有匹配的词条</p><button type="button" onClick={hide}>关闭释义</button></div>}
      </section>}
    </main>

    {saved && <section className="saved" aria-label="词条收藏">
      <div className="saved-head"><h2>词条收藏</h2><button type="button" onClick={()=>setSaved(undefined)}>返回阅读</button></div>
      {saved.length===0&&<p className="context">查词时可以收藏词条和原句。</p>}
      {saved.map(item=><article key={item.key}>
        <div className="word" lang="ja"><strong>{item.lemma}</strong><span>{item.reading}</span></div>
        <p lang="en">{item.gloss}</p><blockquote lang="ja">{item.text}</blockquote>
        <div><button type="button" onClick={()=>{
          setSaved(undefined);hide();setHistoryLine(undefined);setSavedContext(item);
          requestAnimationFrame(()=>{
            const el=reading.current?.querySelector<HTMLElement>("[data-offset='"+item.position+"']");
            if(el)point(el,"click",item.text,item);
          });
        }}>重新查词</button>
        <button type="button" onClick={()=>void bridge.remove(item.key).then(openSaved).catch(()=>setMessage("删除收藏失败。"))}>删除</button></div>
      </article>)}
    </section>}
  </>;
}

createRoot(document.getElementById("root")!).render(<Reader/>);
if(streamQA) void import("./stream-qa").then(module=>module.exercise(qaMode!,{liveState,frontend,painted,captures}));
else if(qaMode) void import("./native-qa").then(module=>module.exercise(qaMode,captures));
