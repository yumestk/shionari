import { expect, test } from "@playwright/test";
import { build } from "vite";
import type { CoastAudio, Cue } from "../../src/coast/audio";

test("the two sound palettes and the sea render without silence or clipping", async ({page}) => {
  const result = await build({
    configFile: false, logLevel: "error",
    build: { write: false, lib: { entry: "src/coast/audio.ts", formats: ["iife"], name: "Palette" } },
  });
  const output = Array.isArray(result) ? result[0] : result;
  if (!("output" in output)) throw Error("Expected audio module");
  await page.addScriptTag({ content: output.output[0].code });
  const peaks = await page.evaluate(async () => {
    const { Palette } = window as Window & typeof globalThis & { Palette: { CoastAudio: typeof CoastAudio } };
    const cues: Cue[] = ["drop", "navigate", "open", "close", "tap", "save", "launch"];
    const peaks: Record<string, number> = {};
    for (const amber of [false, true]) {
      for (const cue of [...cues, null]) {
        const context = new OfflineAudioContext(2, 72000, 48000);
        context.resume = async () => {};
        Object.defineProperty(window, "AudioContext", { configurable:true, value:function() { return context; } });
        const audio = new Palette.CoastAudio();
        audio.mix(cue ? 100 : 0, cue ? 0 : 100);
        if (cue) audio.cue(cue, 2, amber);
        const rendered = await context.startRendering();
        let peak = 0;
        for (const channel of [0,1]) {
          for (const value of rendered.getChannelData(channel)) peak = Math.max(peak, Math.abs(value));
        }
        peaks[(amber ? "amber " : "tide ") + (cue ?? "ocean")] = peak;
      }
    }
    return peaks;
  });
  for (const [name, peak] of Object.entries(peaks)) {
    expect(peak, name).toBeGreaterThan(.0001);
    expect(peak, name).toBeLessThan(1);
  }
});
