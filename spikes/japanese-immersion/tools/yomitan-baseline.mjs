// Execute the original extension's term search in an isolated, actual Chromium profile.
import { execFileSync } from 'node:child_process';
import { readFile, writeFile } from 'node:fs/promises';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';

const [extension, archive, output] = process.argv.slice(2);
if (!extension || !archive || !output) throw new Error("usage: node tools/yomitan-baseline.mjs EXTENSION_DIR DICTIONARY_ZIP OUTPUT_JSON");
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || "playwright");
const dir = await mkdtemp(path.join(tmpdir(), "shionari-yomitan-"));
const cases = JSON.parse(execFileSync("./bin/lab", ["cases", "-split", "holdout"], {encoding:"utf8"}));
const ext = path.resolve(extension);
const manifest = JSON.parse(await readFile(path.join(ext,"manifest.json"),"utf8"));
let context;
try {
  context = await chromium.launchPersistentContext(dir, {
    channel:"chromium",headless:true,args:["--disable-extensions-except="+ext,"--load-extension="+ext],
  });
  const [worker] = context.serviceWorkers();
  const activeWorker = worker || await context.waitForEvent("serviceworker");
  const origin = new URL(activeWorker.url()).origin;
  const extensionOrigin = origin==="null" ? activeWorker.url().split("/").slice(0,3).join("/") : origin;
  const page=await context.newPage();
  page.on("pageerror",error=>console.error(error));
  await page.goto(extensionOrigin+"/info.html");
  await page.evaluate(()=>{
    const input=document.createElement("input");
    input.type="file";
    input.id="spike-dictionary-archive";
    document.body.append(input);
  });
  await page.locator("#spike-dictionary-archive").setInputFiles(path.resolve(archive));
  const response=await page.evaluate(async({cases,version})=>{
    const {DictionaryDatabase}=await import("/js/dictionary/dictionary-database.js");
    const {DictionaryImporter}=await import("/js/dictionary/dictionary-importer.js");
    const {Translator}=await import("/js/language/translator.js");
    const db=new DictionaryDatabase();
    await db.prepare();
    const importer=new DictionaryImporter({
      getImageDetails:()=>{throw new Error("Text-only fixture unexpectedly requires image loading");},
    });
    const data=await document.querySelector("#spike-dictionary-archive").files[0].arrayBuffer();
    const imported=await importer.importDictionary(db,data,{prefixWildcardsSupported:false,yomitanVersion:version});
    if(!imported.result?.importSuccess || imported.errors.length) throw new Error("Yomitan dictionary import failed: "+imported.errors.map(e=>e.message).join("; "));
    const title=imported.result.title;
    const model=new Translator(db);
    model.prepare();
    const settings={language:"ja",matchType:"exact",deinflect:true,primaryReading:"",
      mainDictionary:title,sortFrequencyDictionary:null,sortFrequencyDictionaryOrder:"ascending",
      removeNonJapaneseCharacters:true,searchResolution:"letter",textReplacements:[],
      enabledDictionaryMap:new Map([[title,{index:0,alias:title,allowSecondarySearches:false,partsOfSpeechFilter:true,useDeinflections:true}]]),
      excludeDictionaryDefinitions:null,useAllFrequencyDictionaries:false};
    const scan=16;
    const search=text=>model.findTerms("group",text,settings);
    const control=await search("手紙を読む");
    if(!control.dictionaryEntries.length) throw new Error("Yomitan positive-control lookup failed");
    const rows=[];
    for(const test of cases) {
      for(const origin of ["hover","annotated-start"]){
        const start=origin==="hover"?test.Position:test.Start;
        const text=test.Text.slice(start,start+scan);
        const result=await search(text);
        const hits=result.dictionaryEntries.slice(0,8).map(entry=>({
          headwords:entry.headwords.map(item=>({term:item.term,reading:item.reading})),
          ids:[...new Set(entry.definitions.flatMap(d=>d.sequences||[]))],
        }));
        const matches=hit=>test.EntryIDs?.length
          ?hit.ids.some(id=>test.EntryIDs.includes(id))
          :hit.headwords.some(h=>test.Accept.some(choice=>{
            const [lemma,reading]=choice.split("@");
            return lemma!=="-"&&(h.term===lemma||h.reading===lemma)&&(!reading||h.reading===reading);
          }));
        const index=hits.findIndex(matches);
        rows.push({
          id:test.ID,category:test.Category,origin,rank:index+1,negative:test.Accept[0]==="-",
          span:!!hits.length&&start===test.Start&&start+result.originalTextLength===test.End,hits:hits.slice(0,3),
        });
      }
    }
    return {options:{language:settings.language,scan,searchResolution:settings.searchResolution},
      dictionary:imported.result,rows};
  },{cases,version:manifest.version});
  const stats={};
  for(const origin of ["hover","annotated-start"]){
    const rows=response.rows.filter(row=>row.origin===origin);
    const positive=rows.filter(row=>!row.negative);
    stats[origin]={positive:positive.length,top1:positive.filter(r=>r.rank===1).length,
      top3:positive.filter(r=>r.rank>=1&&r.rank<=3).length,spans:positive.filter(r=>r.span).length,
      misses:positive.filter(r=>r.hits.length===0).length,
      negatives:rows.filter(r=>r.negative&&r.hits.length===0).length};
  }
  await writeFile(output,JSON.stringify({version:manifest.version,browser:context.browser()?.version(),
    stats,...response},null,2)+"\n");
  console.log(JSON.stringify(stats));
} finally {
  await context?.close();
  await rm(dir,{recursive:true,force:true});
}
