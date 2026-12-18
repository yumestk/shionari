export type Cue = "drop" | "navigate" | "open" | "close" | "tap" | "save" | "launch";

export class CoastAudio {
  private context = new AudioContext();
  private paper = this.noise(.7);
  private effects = this.context.createGain();
  private waves = this.context.createGain();
  private ocean?: AudioBufferSourceNode;

  constructor() {
    this.effects.gain.value = 0;
    this.effects.connect(this.context.destination);
    this.waves.gain.value = 0;
    this.waves.connect(this.context.destination);
  }

  private noise(seconds: number) {
    const ctx = this.context;
    const buffer = ctx.createBuffer(2, Math.floor(ctx.sampleRate * seconds), ctx.sampleRate);
    for (let i = 0; i < 2; i++) {
      const data = buffer.getChannelData(i);
      for (let j = 0; j < data.length; j++) data[j] = Math.random() * 2 - 1;
    }
    return buffer;
  }

  mix(level: number, foam: number) {
    const ctx = this.context;
    if (level || foam) void ctx.resume();
    if (foam && !this.ocean) {
      const bed = this.ocean = ctx.createBufferSource();
      bed.buffer = this.noise(7);
      bed.loop = true;
      const low = ctx.createBiquadFilter(), swell = ctx.createOscillator(), breath = ctx.createGain();
      low.type = "lowpass";
      low.frequency.value = 620;
      low.Q.value = -3;
      swell.frequency.value = .118;
      breath.gain.value = 380;
      swell.connect(breath).connect(low.frequency);
      swell.start();
      const cut = ctx.createBiquadFilter();
      cut.type = "highpass";
      cut.frequency.value = 96;
      bed.connect(low).connect(cut).connect(this.waves);
      bed.start();
    }
    this.effects.gain.setTargetAtTime(level / 100, ctx.currentTime, .018);
    this.waves.gain.setTargetAtTime(foam * .0024, ctx.currentTime, .29);
  }

  dispose() { void this.context.close(); }

  cue(kind: Cue, index: number, amber: boolean) {
    const ctx = this.context, t = ctx.currentTime + .003, bus = this.effects;
    const paper = this.paper;
    function envelope(at: number, peak: number, duration: number, attack = .009) {
      const gain = ctx.createGain(), start = t + at;
      gain.gain.setValueAtTime(.00001, start);
      gain.gain.linearRampToValueAtTime(peak, start + attack);
      gain.gain.exponentialRampToValueAtTime(.00001, start + duration);
      gain.connect(bus);
      return gain;
    }
    function bell(f: number, at: number, amp = .15, life = .52, bend = 1) {
      for (const h of [1, 2.006]) {
        const o = ctx.createOscillator();
        o.frequency.setValueAtTime(f * bend * h, t + at);
        o.frequency.exponentialRampToValueAtTime(f * h, t + at + .043);
        o.connect(envelope(at, amp / (h * h), life));
        o.start(t + at);
        o.stop(t + at + life + .01);
      }
    }
    function brush(at: number, lo: number, hi: number, amp: number, length: number) {
      const src = ctx.createBufferSource(), filter = ctx.createBiquadFilter();
      filter.type = "bandpass";
      filter.Q.value = .78;
      filter.frequency.setValueAtTime(lo, t + at);
      filter.frequency.exponentialRampToValueAtTime(hi, t + at + length * .8);
      src.buffer = paper;
      src.connect(filter).connect(envelope(at, amp, length, length * .15));
      src.start(t + at);
      src.stop(t + at + length);
    }
    const f = [294,330,392,440,494,588,660,784,880,988][index % 10] * (amber ? .84 : 1);
    switch (kind) {
      case "drop": bell(f * 1.24, 0, .11, amber ? .47 : .31, .77); break;
      case "navigate": brush(0,330,2400,.32,.37); bell(f,0,.13); bell(f * 1.5,.072,.08); break;
      case "open": brush(0,700,4800,.48,.32); brush(.072,2400,720,.17,.23); bell(f,.08,.12); bell(f * 2,.135,.07); break;
      case "close": brush(0,2450,380,.33,.26); bell(f * .75,.081,.12,.28,.87); break;
      case "tap": brush(0,1100,3400,.35,.16); brush(.05,2300,530,.23,.16); break;
      case "save": bell(105,0,.41,.22,1.9); brush(0,2100,260,.68,.122); bell(784,.085,.076,.58); break;
      case "launch": brush(0,320,1200,.28,.6); [1,1.5,2,3].forEach((h,i) => bell(f*h,i*.082,.12,.89)); break;
    }
  }
}
