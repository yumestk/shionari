export type Versioned = { revision:number };

// Apply the same ordering rule to fetched snapshots and command replies.
export function isNewerSnapshot<T extends Versioned>(current:T|undefined, next:T):boolean {
  return !current || next.revision>current.revision;
}

/** A notice is only a wake-up. At most one fetch is active. */
export function readingSync<T extends Versioned>(options:{
  snapshot:()=>Promise<T>;
  subscribe:(onNotice:(revision:number)=>void)=>()=>void;
  applied:()=>number;
  apply:(snapshot:T)=>void;
  poll?:number;
}) {
  let live=true;
  let inFlight=false;
  let requested=0;
  async function pull() {
    if(!live || inFlight)return;
    inFlight=true;
    try {
      const reply=await options.snapshot();
      if(live && reply.revision>options.applied())options.apply(reply);
    } catch {
      // A notice racing a failed call can retry immediately. Polling also
      // recovers when notices or Wails replies are missed.
    } finally {inFlight=false;}
    if(live && requested>options.applied()){
      requested=0;
      void pull();
    }
  }
  const unsubscribe=options.subscribe(revision=>{
    if(revision<=options.applied())return;
    requested=Math.max(requested,revision);
    void pull();
  });
  const timer=setInterval(()=>void pull(),options.poll??1000);
  void pull();
  return ()=>{live=false;unsubscribe();clearInterval(timer);};
}

export function lookupIsCurrent<T extends {generation:number;seq:number}>(
  requested:number, current:number, original:string, displayed:string, ref?:T, visible?:T,
):boolean {
  return requested===current && original===displayed &&
    ref?.generation===visible?.generation && ref?.seq===visible?.seq;
}
