import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { Annotation, bridge, Candidate, Saved, Status } from "./bridge";
import "./reader.css";

const sample = [
  "雨音に紛れて、扉が開いた。窓の向こうでは古い街灯が揺れている。",
  "誰にも見せるつもりのない絵を見られてしまった。秘密にしてくれる？",
  "その時計、見た目よりずっと重い。針が止まったのは昨日の夜だった。",
  "鞄から写真を取り出す。裏には小さな字で、忘れないで、と書いてあった。",
];
const segmenter = typeof Intl.Segmenter === "function" ? new Intl.Segmenter("ja") : null;
const qaMode = new URLSearchParams(location.search).get("qa");
type Target = { offset: number; anchor: HTMLElement; started: number; keyboard: boolean; text: string; preferred?: Saved };
type Answer = Target & { candidates: Candidate[]; revision: number };
type Capture = { offset:number; lemma:string|null; fromEventMs:number; backendRoundTripMs:number };
const captures: Capture[] = [];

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
  const [text,setText]=useState(sample[0]);
  const [source,setSource]=useState("合成对白");
  const [history,setHistory]=useState<string[]>([]);
  const [lines,setLines]=useState<string[]>([]);
  const [draft,setDraft]=useState("");
  const [input,setInput]=useState(false);
  const [size,setSize]=useState(30);
  const [mode,setMode]=useState("delay");
  const [ruby,setRuby]=useState(false);
  const [annotations,setAnnotations]=useState<Annotation[]>([]);
  const [answer,setAnswer]=useState<Answer>();
  const [candidate,setCandidate]=useState(0);
  const [readingOption,setReadingOption]=useState(0);
  const [expanded,setExpanded]=useState(false);
  const [saved,setSaved]=useState<Saved[]>();
  const [message,setMessage]=useState("");
  const [busy,setBusy]=useState(false);
  const [focused,setFocused]=useState(-1);
  const [playing,setPlaying]=useState(false);
  const [selectedSense,setSelectedSense]=useState<number>();
  const revision=useRef(0);
  const stamp=useRef<number>();
  const hover=useRef<number>();
  const closeTimer=useRef<number>();
  const running=useRef(false);
  const pending=useRef<Target>();
  const pinned=useRef(false);
  const panel=useRef<HTMLElement>(null);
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
  useEffect(() => {
    let current=true;
    setAnnotations([]);
    if (ruby && status?.ready) void bridge.annotate(text).then(values => {if(current) setAnnotations(values??[]);}).catch(()=>{});
    return () => {current=false;};
  },[ruby,text,status?.ready]);

  function hide() {
    clearTimeout(hover.current);
    clearTimeout(closeTimer.current);
    revision.current++;
    pending.current=undefined;
    pinned.current=false;
    last.current=undefined;
    setAnswer(undefined);
  }

  function show(next: string,label: string) {
    hide();
    if(next!==text) setAnnotations([]);
    setFocused(-1);
    setText(next);
    setSource(label);
    setMessage("");
    if (next!==text) setHistory(old => [text,...old].slice(0,30));
  }

  function importText(value: string,label: string) {
    const chunks=value.split(/\r?\n|\r/).filter(line => line.trim());
    if (!chunks.length || chunks.some(line => Array.from(line).length>4096) || value.length>65536) {
      setMessage("请输入含内容的文本，每行最多 4096 个字符。");
      return;
    }
    setLines(chunks.slice(1));
    setInput(false);
    setPlaying(false);
    show(chunks[0],label);
  }

  function next() {
    if (lines.length) {
      show(lines[0],source);
      setLines(lines.slice(1));
    } else {
      setPlaying(false);
    }
  }

  useEffect(() => {
    if (!playing) return;
    const timer=window.setTimeout(next,2500);
    return () => clearTimeout(timer);
  },[playing,text,lines]);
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
          const reply=await bridge.lookup(target.text,target.offset);
          if (ticket===revision.current) {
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
          if (ticket===revision.current) {setAnswer(undefined);setMessage("查词失败，可在当前文字上重试。");}
        }
      }
    } finally {
      running.current=false;
    }
  }

  function point(anchor: HTMLElement,kind:"pointer"|"click"|"keyboard",sentence=text,preferred?: Saved) {
    const offset=Number(anchor.dataset.offset);
    if (!status?.ready || (kind==="pointer" && (mode==="click"||pinned.current))) return;
    clearTimeout(closeTimer.current);
    if (kind==="pointer" && (last.current===offset || (active && offset>=active.start && offset<active.end && last.current===answer?.offset))) return;
    clearTimeout(hover.current);
    last.current=offset;
    pinned.current=kind!=="pointer";
    revision.current++;
    pending.current=undefined;
    const target={offset,anchor,started:performance.now(),keyboard:kind==="keyboard",text:sentence,preferred};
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
    try {
      await bridge.save(text,answer.offset,active.id,sense.index,selected.lemma,selected.reading);
      setMessage("已收藏 "+selected.lemma);
    } catch {setMessage("收藏失败，请重试。");}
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
      <div><h1>Shionari <span>阅读窗</span></h1><span className="source">{source}</span></div>
      <nav aria-label="阅读操作">
        <button type="button" onClick={() => {hide();setInput(!input);}}>粘贴</button>
        <button type="button" onClick={() => {
          hide(); void bridge.pickText().then(t => {if(t)importText(t,"本地文本");}).catch(()=>setMessage("未能打开 UTF-8 文本。"));
        }}>打开文本</button>
        <button type="button" onClick={() => {hide();void openSaved();}}>收藏</button>
        <details className="settings"><summary>阅读设置</summary>
          <label>取词方式<select value={mode} onChange={event => {hide();setMode(event.target.value);}}>
            <option value="delay">短延迟悬停</option><option value="instant">即时悬停</option><option value="click">主动点击</option>
          </select></label>
          <label>字号 <output>{size}</output><input aria-label="字号" type="range" min="18" max="42" value={size} onChange={event=>setSize(+event.target.value)}/></label>
          <label className="check"><input type="checkbox" checked={ruby} onChange={event=>setRuby(event.target.checked)}/> 实验注音</label>
        </details>
      </nav>
    </header>

    <main>
      {input && <form onSubmit={event=>{event.preventDefault();importText(draft,"手动粘贴");}}>
        <label htmlFor="paste">粘贴日语原文</label>
        <textarea id="paste" ref={typed} rows={4} value={draft} onChange={event=>setDraft(event.target.value)}/>
        <button type="submit">开始阅读</button>
      </form>}
      <section className="current" aria-label="当前原句" onPointerLeave={event=>{if(!qaMode||!event.isTrusted)scheduleHide();}}>
        <p ref={reading} id="sentence" tabIndex={0} lang="ja" className="sentence"
          style={{fontSize:size}}
          aria-label={text}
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
          >{decorate()}</p>
      </section>

      <div className="session">
        <span className="dictionary" data-ready={status?.ready??false}>{status?.message??"读取词典…"}</span>
        <div>
          {lines.length>0 && <button type="button" onClick={next}>下一句</button>}
          <button type="button" onClick={()=>{
            if(playing){setPlaying(false);return;}
            show(sample[0],"合成对白（模拟输入）");
            setLines(sample.slice(1));
            setPlaying(true);
          }}>{playing?"暂停模拟":"模拟对白"}</button>
        </div>
      </div>
      <div className="feedback" role="status">{message}</div>

      {history.length>0 && <section className="history" aria-label="近期原句">
        <h2>近期原句</h2>
        <ol>{history.map((line,i)=><li key={i}><button type="button" lang="ja" onClick={()=>{setPlaying(false);setLines([]);show(line,"历史回看");}}>{line}</button></li>)}</ol>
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
            {(answer.candidates.length>1||selected.senses.length>2||forms.length>1)&&<button type="button" aria-expanded={expanded} onClick={()=>setExpanded(!expanded)}>{expanded?"收起":"其他义项与候选"}</button>}
            <button type="button" disabled={busy} onClick={()=>void saveWord()}>{busy?"保存中…":"收藏词条"}</button>
          </div>
        </>:<p className="context no-match">没有匹配的词条</p>}
      </section>}
    </main>

    {saved && <section className="saved" aria-label="词条收藏">
      <div className="saved-head"><h2>词条收藏</h2><button type="button" onClick={()=>setSaved(undefined)}>返回阅读</button></div>
      {saved.length===0&&<p className="context">查词时可以收藏词条和原句。</p>}
      {saved.map(item=><article key={item.key}>
        <div className="word" lang="ja"><strong>{item.lemma}</strong><span>{item.reading}</span></div>
        <p lang="en">{item.gloss}</p><blockquote lang="ja">{item.text}</blockquote>
        <div><button type="button" onClick={()=>{
          setSaved(undefined);setPlaying(false);setLines([]);show(item.text,"收藏回看");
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
if(qaMode) void import("./native-qa").then(module=>module.exercise(qaMode,captures));
