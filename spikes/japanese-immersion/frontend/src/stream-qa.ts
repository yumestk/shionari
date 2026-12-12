import { bridge, Snapshot } from "./bridge";

type Measurements = {
  liveState: {snapshot?: Snapshot};
  frontend: Record<string, number>;
  painted: { id:number; seq:number; receivedUs:number; committedUs:number; paintedUs:number }[];
  captures: { offset:number; lemma:string|null; fromEventMs:number; backendRoundTripMs:number }[];
};
const pause=(ms:number)=>new Promise<void>(resolve=>setTimeout(resolve,ms));
async function until<T>(read:()=>T|undefined|null|false,message:string,ms=5000):Promise<T>{
  const deadline=performance.now()+ms;
  while(performance.now()<deadline){
    const value=read();
    if(value)return value;
    await pause(18);
  }
  throw new Error(message);
}
function button(text:string,scope:ParentNode=document) {
  const target=Array.from(scope.querySelectorAll("button")).find(button=>button.textContent?.trim()===text);
  if(!target)throw new Error("Missing button "+text);
  return target;
}
function change(selector:string,value:string) {
  const element=document.querySelector<HTMLInputElement|HTMLSelectElement>(selector);
  if(!element)throw new Error("Missing input "+selector);
  Object.getOwnPropertyDescriptor(Object.getPrototypeOf(element),"value")!.set!.call(element,value);
  element.dispatchEvent(new Event(element instanceof HTMLSelectElement?"change":"input",{bubbles:true}));
}
const sentence=()=>document.querySelector("#sentence")?.getAttribute("aria-label")??"";
const panel=()=>document.querySelector<HTMLElement>(".definition");
function word(offset:number,click=false) {
  const element=document.querySelector<HTMLElement>(`#sentence [data-offset='${offset}']`);
  if(!element)throw new Error("Missing glyph "+offset);
  if(click)element.click();
  else element.dispatchEvent(new PointerEvent("pointerover",{bubbles:true,pointerType:"mouse"}));
}
const escape=()=>window.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape"}));
function check(condition:unknown,message:string) {if(!condition)throw new Error(message);}
function follow() {document.querySelector<HTMLButtonElement>("#follow")?.click();}
async function connect(work:string, endpoint:string) {
  document.querySelector<HTMLDetailsElement>(".sources")!.open=true;
  change("#work",work);
  change("#kind","ws");
  await until(()=>document.querySelector("#endpoint"),"WS address input missing");
  change("#endpoint",endpoint);
  button("启用来源").click();
}
export async function exercise(mode:string,data:Measurements) {
  const params=new URLSearchParams(location.search);
  const endpoint=params.get("endpoint")??"";
  const seconds=Number(params.get("seconds"))||12;
  const checks:string[]=[];
  const samples:object[]=[];
  let exportedPaints=0;
  async function flushPaints() {
    const end=data.painted.length;
    while(exportedPaints<end){
      const next=Math.min(end,exportedPaints+60);
      await bridge.appendQA("painted",JSON.stringify(data.painted.slice(exportedPaints,next)));
      exportedPaints=next;
    }
  }
  const frameGaps={samples:0,over50Ms:0,maxMs:0,hidden:0};
  if(mode==="stream"){
    let previous:number|undefined;
    function onFrame(now:number){
      if(document.hidden)frameGaps.hidden++;
      if(previous!==undefined){
        const gap=now-previous;
        frameGaps.samples++;
        frameGaps.maxMs=Math.max(frameGaps.maxMs,gap);
        if(gap>=50)frameGaps.over50Ms++;
      }
      previous=now;
      requestAnimationFrame(onFrame);
    }
    requestAnimationFrame(onFrame);
  }
  const live=()=>data.liveState.snapshot;
  let startUs:number|undefined;
  const record=async(stage:string,error?:unknown)=>{
    const s=live();
    await bridge.qa(JSON.stringify({
      stage,mode,ok:!error,error:error instanceof Error?error.message:error,
      width:innerWidth,height:innerHeight,reducedMotion:matchMedia("(prefers-reduced-motion: reduce)").matches,
      longTaskSupported:PerformanceObserver.supportedEntryTypes?.includes("longtask")??false,
      nowUs:Math.round((performance.timeOrigin+performance.now())*1000),startUs,checks,samples,
      context:s&&{...s,lines:s.lines.map(({seq,text,generation,session})=>({seq,text,generation,session}))},
      ...data.frontend,frameGaps,exportedPaints,painted:stage==="done"&&mode==="live"?data.painted:[],lookups:data.captures,
    }));
    if(stage==="done")window.setTimeout(()=>void bridge.closeQAWindow(),7000);
  };
  try {
    await until(()=>document.querySelector(".dictionary[data-ready='true']")&&live()?.kind==="manual","Native bridge or dictionary not ready");
    await connect("rain",endpoint);
    await until(()=>live()?.status==="connected","Initial connection failed");
    document.querySelector<HTMLDetailsElement>(".sources")!.open=false;
    if(mode==="stream") {
      const sample=async()=>{
        const s=await bridge.snapshot();
        const row={atUs:Date.now()*1000,counts:s.counts,queued:s.queued,history:s.lines.length,bytes:s.bytes,...await bridge.stats()};
        await bridge.appendQA("samples",JSON.stringify(row));
        await flushPaints();
      };
      startUs=Date.now()*1000;
      await sample();
      await record("running");
      const end=performance.now()+seconds*1000;
      while(performance.now()<end) {
        await pause(Math.min(10000,Math.max(0,end-performance.now())));
        await sample();
        if(performance.now()<end)await record("running");
      }
      check(live()?.counts.committed,"No messages reached the native window");
      check(data.painted.length>0,"No painted sentences");
      await bridge.commitTimings();
      await flushPaints();
      await record("done");
      return;
    }
    samples.push({phase:"connected",...await bridge.stats()});
    await until(()=>sentence().startsWith("雨音"),"First dialogue missing");
    const original=sentence();
    word(0,true);
    await until(()=>panel()?.querySelector("strong")?.textContent==="雨","Lookup did not select 雨");
    await until(()=>live()?.lines.at(-1)?.text!==original,"Live stream stalled during lookup");
    check(sentence()===original && !!panel(),"Lookup lost its sentence");
    button("收藏词条",panel()!).click();
    await until(()=>document.querySelector(".feedback")?.textContent?.includes("已收藏"),"Pinned save failed");
    const saved=await bridge.saved();
    check(saved.some(term=>term.text===original && term.lemma==="雨"),"Saved wrong original sentence");
    const originalSeq=Number(document.querySelector("#sentence")?.getAttribute("data-seq"));
    check(originalSeq>0,"Missing lookup sequence");
    checks.push("realtime-lookup-hold-and-save");
    await record("lookup");
    await pause(1200);
    escape();
    button("近期原句").click();
    const historical=await until(()=>Array.from(document.querySelectorAll<HTMLButtonElement>(".history button"))
      .find(entry=>entry.textContent===original),"Original missing from history");
    historical.click();
    await until(()=>sentence()===original,"Could not browse history");
    await until(()=>document.querySelector("#follow")?.textContent?.includes("有新对白"),"New dialogue not indicated");
    check(sentence()===original,"History changed while receiving");
    follow();
    await until(()=>sentence()!==original,"Could not follow latest");
    button("近期原句").click();
    checks.push("browse-and-return-live");
    document.querySelector<HTMLDetailsElement>(".settings")!.open=true;
    change(".settings select","instant");
    document.querySelector<HTMLDetailsElement>(".settings")!.open=false;
    await until(()=>sentence().startsWith("雨音"),"Could not reach a latency sample sentence");
    const timingText=sentence();
    const timingSeq=Number(document.querySelector("#sentence")?.getAttribute("data-seq"));
    const beforeTiming=data.captures.length;
    const offsets=["雨音","扉","窓","街灯","揺れ"].map(term=>timingText.indexOf(term));
    for(let i=0;i<40;i++){
      const offset=offsets[i%offsets.length];
      word(offset);
      await until(()=>data.captures.length>beforeTiming+i&&data.captures.at(-1)?.offset===offset,"Missing instant lookup capture");
      check(sentence()===timingText,"A realtime update changed lookup context");
    }
    checks.push("forty-instant-lookups-under-load");
    samples.push({phase:"lookups",rows:data.captures.slice(beforeTiming,beforeTiming+40)});
    await until(()=>live()?.lines[0]?.seq && live()!.lines[0].seq>timingSeq,"Pinned context not evicted",16000);
    word(timingText.indexOf("窓"),true);
    await until(()=>panel()?.querySelector("strong")?.textContent==="窓","Could not query the evicted pinned context");
    button("收藏词条",panel()!).click();
    await until(()=>document.querySelector(".feedback")?.textContent?.includes("已收藏"),"Evicted pinned line failed to save");
    check((await bridge.saved()).some(term=>term.text===timingText&&term.lemma==="窓"),"Evicted pinned save used wrong original");
    checks.push("save-after-history-eviction");
    escape();
    button("粘贴").click();
    await until(()=>document.querySelector("#paste"),"Paste editor did not open");
    change("#paste","　");
    const beforePaste=live()!;
    button("开始阅读").click();
    await until(()=>document.querySelector(".feedback")?.textContent?.includes("UTF-8"),"Invalid paste did not report validation");
    await until(()=>live()!.counts.received>beforePaste.counts.received,"Invalid paste interrupted reception");
    check(live()?.generation===beforePaste.generation&&live()?.status==="connected","Invalid paste changed generation or source");
    button("粘贴").click();
    checks.push("invalid-paste-preserves-socket");

    document.querySelector<HTMLDetailsElement>(".settings")!.open=true;
    document.querySelector<HTMLInputElement>("#hold-lookup")!.click();
    change(".settings select","instant");
    document.querySelector<HTMLDetailsElement>(".settings")!.open=false;
    await until(()=>sentence().startsWith("雨音"),"Repeat loop did not reach lookup sentence");
    const immediate=sentence();
    word(0,true);
    await until(()=>!!panel(),"Immediate lookup missing");
    await until(()=>sentence()!==immediate&&!panel(),"Immediate policy did not dismiss old context");
    checks.push("immediate-policy");
    await record("kill");
    await until(()=>live()?.status==="reconnecting","Did not observe disconnect",12000);
    check(!!sentence() && !!live()?.gap,"Disconnect lost current line or missed gap notice");
    checks.push("disconnect-preserves-dialogue");
    await record("disconnected");
    await until(()=>live()?.status==="connected"&&live()!.counts.connections>=2,"Restart did not reconnect",15000);
    await until(()=>/〔1\d{4}〕$/.test(sentence()),"Restart did not deliver a new process marker");
    check(live()?.gap,"Reconnect erased the gap notice");
    checks.push("independent-process-restart");
    samples.push({phase:"restarted",...await bridge.stats()});
    await record("kill-again");
    await until(()=>live()?.status==="reconnecting","Second disconnect missing",12000);
    const generation=live()!.generation;
    await connect("clock",endpoint);
    await until(()=>live()?.work==="clock"&&live()!.generation>generation,"Could not switch during reconnect");
    check(sentence()===""&&!panel(),"Old sentence remained after work switch");
    await record("switched");
    await until(()=>live()?.status==="connected"&&/〔2\d{4}〕$/.test(sentence()),"New work did not receive its own markers",15000);
    await until(()=>!!live()?.counts.dropped,"No overload observed",12000);
    await until(()=>document.querySelector(".connection")?.textContent?.includes("已跳过部分对白"),"No local-drop alert");
    check(live()?.lines.every(entry=>entry.generation===live()!.generation&&/〔2\d{4}〕$/.test(entry.text)),"Text crossed work or generation");
    checks.push("switch-during-reconnect-overload-no-cross");
    samples.push({phase:"overload",...await bridge.stats()});
    await record("overload");
    await pause(1200);
    const before=live()!.counts;
    document.querySelector<HTMLDetailsElement>(".sources")!.open=true;
    button("停止接收").click();
    await until(()=>live()?.status==="stopped","Stop not reflected");
    const stopped=live()!.counts;
    await pause(2300);
    check(live()?.counts.received===stopped.received&&live()?.counts.attempts===stopped.attempts&&stopped.received>=before.received,"Reception resumed after manual stop");
    checks.push("stop-no-retry");
    samples.push({phase:"stopped",...await bridge.stats()});
    await record("done");
  } catch(error) {
    try { await record("done",error); }
    finally {window.setTimeout(()=>void bridge.closeQAWindow(),3000);}
  }
}
