import assert from "node:assert/strict";
import { setImmediate, setTimeout } from "node:timers/promises";
import { test } from "node:test";
import { isNewerSnapshot, lookupIsCurrent, readingSync } from "../src/reading-sync.ts";

const snapshot=(revision)=>({revision,text:`原文 ${revision}`});

test("mount reads existing text and notices during a pull cause one follow-up",async()=>{
  let notify;
  let applied;
  const pulls=[];
  let unsubscribed=false;
  const stop=readingSync({
    snapshot:()=>new Promise(resolve=>pulls.push(resolve)),
    subscribe:callback=>{notify=callback;return ()=>{unsubscribed=true;};},
    applied:()=>applied?.revision??-1,
    apply:value=>{applied=value;},
  });
  try {
    assert.equal(pulls.length,1);
    notify(6);
    notify(8);
    notify(7);
    assert.equal(pulls.length,1);
    pulls.shift()(snapshot(5));
    await setImmediate();
    assert.deepEqual(applied,snapshot(5));
    assert.equal(pulls.length,1);
    pulls.shift()(snapshot(8));
    await setImmediate();
    notify(3);
    notify(8);
    assert.deepEqual(applied,snapshot(8));
    assert.equal(pulls.length,0);
  } finally{stop();}
  assert.equal(unsubscribed,true);
});

test("old in-flight snapshots, lost notices, unmount and re-open",async()=>{
  let resolveMount;
  let applied=snapshot(2);
  let server=snapshot(3);
  let first=true;
  let observed=0;
  const options={
    snapshot:()=>first ? new Promise(resolve=>{resolveMount=resolve;first=false;}) : Promise.resolve(server),
    subscribe:()=>()=>{},
    applied:()=>applied?.revision??-1,
    apply:value=>{observed++;applied=value;},
    poll:20,
  };
  let stop=readingSync(options);
  try {
    const command=snapshot(9);
    applied=command;
    assert.equal(isNewerSnapshot(applied,snapshot(6)),false);
    resolveMount(snapshot(6));
    await setImmediate();
    assert.deepEqual(applied,command);
    assert.equal(observed,0);
    server=snapshot(10);
    await setTimeout(55);
    assert.deepEqual(applied,server);
    server=snapshot(11);
    stop();
    await setTimeout(55);
    assert.equal(observed,1);
    stop=readingSync(options);
    await setImmediate();
    assert.deepEqual(applied,server);
    assert.equal(observed,2);
  } finally {stop();}
});

test("stale query ticket, generation or sentence never accepts the answer",async()=>{
  const old={generation:3,seq:1};
  const current={generation:4,seq:1};
  let currentTicket=10;
  let answer;
  let release;
  const delayed=new Promise(resolve=>{release=resolve;});
  const oldQuery=delayed.then(()=>{
    if(lookupIsCurrent(10,currentTicket,"時計","時計",old,current))answer="old";
  });
  currentTicket=11;
  if(lookupIsCurrent(11,currentTicket,"時計","時計",current,{...current}))answer="current";
  release();
  await oldQuery;
  assert.equal(answer,"current");
  assert.equal(lookupIsCurrent(11,11,"時計","扉",current,current),false);
  assert.equal(lookupIsCurrent(11,11,"時計","時計",old,current),false);
  assert.equal(lookupIsCurrent(11,11,"時計","時計",current,{...current,seq:2}),false);
});
