import { bridge } from "./bridge";

type Capture = { offset: number; lemma: string|null; fromEventMs: number; backendRoundTripMs: number };
const wait = (ms:number) => new Promise<void>(resolve=>setTimeout(resolve,ms));

async function until<T>(get:()=>T|undefined|null|false): Promise<T> {
  for(let i=0;i<150;i++) {
    const result=get();
    if (result) return result;
    await wait(18);
  }
  throw new Error("Timed out waiting for native window state");
}
function select<T extends HTMLElement=HTMLElement>(selector:string): T {
  const match=document.querySelector<T>(selector);
  if (!match) throw new Error("Missing "+selector);
  return match;
}
function button(text:string,scope:Document|HTMLElement=document) {
  const match=Array.from(scope.querySelectorAll("button")).find(el=>el.textContent?.trim()===text);
  if(!match) throw new Error("Missing button "+text);
  return match;
}
function assert(condition:unknown,message:string) {
  if (!condition) throw new Error(message);
}
const panel=()=>document.querySelector<HTMLElement>(".definition");
function pointer(offset:number,click=false) {
  const span=select("#sentence [data-offset='"+offset+"']");
  if(click)span.dispatchEvent(new MouseEvent("click",{bubbles:true}));
  else span.dispatchEvent(new PointerEvent("pointerover",{bubbles:true,pointerType:"mouse"}));
}
async function paste(text:string) {
  button("粘贴").click();
  const textarea=await until(()=>document.querySelector<HTMLTextAreaElement>("#paste"));
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value")!.set!.call(textarea,text);
  textarea.dispatchEvent(new Event("input",{bubbles:true}));
  button("开始阅读").click();
  await until(()=>document.querySelector("#sentence")?.getAttribute("aria-label")===text);
}

function percentile(values:number[],fraction:number) {
  return [...values].sort((a,b)=>a-b)[Math.ceil(values.length*fraction)-1];
}

export async function exercise(mode:string,rows:Capture[]) {
  const checks:string[]=[];
  const modeSamples: Record<string,Capture[]>={};
  const liveMotion=matchMedia("(prefers-reduced-motion: reduce)").matches;
  const line="雨音を聞きながら、薄暗い廊下を急いだ。知らないはずの合言葉を読んでしまった。見た目は古い時計なのに、机には写真が並んでいた。";
  const savedLine="明日、また駅で会おう。";
  const record=async(error?:unknown)=>{
    await bridge.qa(JSON.stringify({
      mode,ok:!error,error:error instanceof Error?error.message:error,
      width:window.innerWidth,height:window.innerHeight,reducedMotion:liveMotion,userAgent:navigator.userAgent,
      checks,rows,modeSamples,performance:rows.length?{
        count:rows.length,p50:percentile(rows.map(r=>r.fromEventMs),.5),p95:percentile(rows.map(r=>r.fromEventMs),.95),
        p99:percentile(rows.map(r=>r.fromEventMs),.99),
      }:null,
    }));
  };
  try {
    await until(()=>document.querySelector(".dictionary[data-ready='true']"));
    checks.push("real-index");
    if(mode==="reopen"){
      button("收藏").click();
      await until(()=>document.querySelector(".saved article"));
      const saved=select(".saved article");
      assert(saved.textContent?.includes(savedLine) && saved.textContent?.includes("みょうにち"),"Saved context absent after restart");
      checks.push("reopened-original-context");
      button("重新查词",saved).click();
      await until(()=>panel()?.querySelector(".word span")?.textContent==="みょうにち");
      checks.push("reopened-selected-reading-lookup");
      await record();
      return;
    }

    await paste(line);
    checks.push("paste-long-line");
    const expected:[string,number,string][]=[
      ["廊下",1,"廊下"],["急いだ",2,"急ぐ"],["時計",1,"時計"],["見た目",1,"見た目"],["写真",1,"写真"],
    ];
    for(const [text,delta,lemma] of expected) {
      pointer(line.indexOf(text)+delta);
      try { await until(()=>panel()?.querySelector(".word strong")?.textContent===lemma); }
      catch { throw new Error("Expected "+lemma+" but got "+panel()?.querySelector(".word strong")?.textContent); }
      const highlighted=Array.from(document.querySelectorAll(".hit")).map(x=>x.textContent).join("");
      assert(highlighted===text,"Expected highlight "+text+" but got "+highlighted);
    }
    checks.push("inside-word-noun-inflection-compound");
    pointer(line.indexOf("雨音"));
    pointer(line.indexOf("廊下"));
    pointer(line.indexOf("時計"));
    await until(()=>panel()?.querySelector(".word strong")?.textContent==="時計");
    await wait(110);
    assert(panel()?.querySelector(".word strong")?.textContent==="時計","Stale lookup won");
    checks.push("rapid-pointer-final-position");

    window.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape"}));
    await until(()=>!panel());
    checks.push("escape");

    select(".settings summary").click();
    const modeSelect=select<HTMLSelectElement>(".settings select");
    modeSelect.value="instant";
    modeSelect.dispatchEvent(new Event("change",{bubbles:true}));
    select(".settings summary").click();
    await wait(50);
    const offsets=expected.map(([word,delta])=>line.indexOf(word)+delta);
    const start=rows.length;
    for(let i=0;i<60;i++){
      const offset=offsets[i%offsets.length];
      pointer(offset);
      try {await until(()=>rows.length>start+i && rows.at(-1)?.offset===offset);}
      catch {throw new Error("Instant hover "+i+" offset "+offset+" last "+JSON.stringify(rows.at(-1)));}
    }
    checks.push("instant-continuous-hover-60");
    rows.splice(0,start);
    modeSamples.instant=rows.slice();
    const info=panel()!;
    const bounds=info.getBoundingClientRect();
    assert(bounds.top>=0&&bounds.left>=0&&bounds.bottom<=window.innerHeight&&bounds.right<=window.innerWidth,"Popup outside viewport");
    checks.push("popup-within-viewport");
    if(liveMotion)assert(getComputedStyle(info).animationName==="none","Motion still active");
    const options=Array.from(info.querySelectorAll("button")).find(b=>b.textContent==="其他义项与候选");
    if(!options) {
      pointer(line.indexOf("時計"));
      await until(()=>panel()?.querySelector(".word strong")?.textContent==="時計");
    }
    const disclosure=button("其他义项与候选",panel()!);
    disclosure.click();
    await until(()=>panel()?.querySelector(".alternatives"));
    checks.push("expand-candidates");
    await paste(savedLine);
    pointer(0,true);
    await until(()=>panel()?.querySelector(".word strong")?.textContent==="明日");
    select(".current").dispatchEvent(new PointerEvent("pointerout",{bubbles:true,relatedTarget:document.body}));
    await wait(300);
    assert(panel()?.querySelector(".word strong")?.textContent==="明日","Click popup closed after leaving the original");
    checks.push("click-pins-result");
    button("其他义项与候选",panel()!).click();
    const readingChoice=await until(()=>Array.from(panel()?.querySelectorAll<HTMLButtonElement>(".alternatives[aria-label='写法与读音'] button")??[])
      .find(b=>b.textContent?.includes("みょうにち")));
    readingChoice.click();
    await until(()=>panel()?.querySelector(".word span")?.textContent==="みょうにち");
    button("收藏词条",panel()!).click();
    await until(()=>document.querySelector(".feedback")?.textContent?.includes("已收藏"));
    checks.push("save-alternate-reading-and-context");
    await paste("次の印は未登録の「ヺヹヸ」です。");
    const text=select("#sentence").textContent!;
    pointer(text.indexOf("ヹ"));
    await until(()=>panel()?.textContent?.includes("没有匹配"));
    checks.push("unmatched-japanese");
    await paste(line);
    pointer(line.indexOf("見た目")+1);
    await until(()=>panel()?.querySelector(".word strong")?.textContent==="見た目");
    const instant=rows.slice(0,60);
    for(const kind of ["delay","click"]) {
      const before=rows.length;
      select(".settings summary").click();
      const choice=select<HTMLSelectElement>(".settings select");
      choice.value=kind;
      choice.dispatchEvent(new Event("change",{bubbles:true}));
      select(".settings summary").click();
      await wait(40);
      for(let i=0;i<12;i++) {
        window.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape"}));
        await until(()=>!panel());
        const offset=offsets[i%offsets.length];
        pointer(offset,kind==="click");
        await until(()=>rows.length>before+i && rows.at(-1)?.offset===offset);
      }
      modeSamples[kind]=rows.slice(before);
    }
    checks.push("delayed-and-click-latency-12-each");
    rows.splice(0,rows.length,...instant);
    await record();
  } catch(error) {
    await record(error);
  }
}
