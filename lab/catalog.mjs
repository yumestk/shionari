import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { recentWorks, selectWorks } from "../frontend/src/catalog.ts";

const works = JSON.parse(readFileSync(process.argv[2], "utf8"));
const actions = {
  recent: () => selectWorks(works, "", "all", "recent"),
  played: () => selectWorks(works, "", "all", "played"),
  title: () => selectWorks(works, "", "all", "title"),
  rating: () => selectWorks(works, "", "all", "rating"),
  combined: () => selectWorks(works, "海", "favorite", "rating"),
  home: () => recentWorks(works),
};
for (const [name, action] of Object.entries(actions)) {
  for (let i = 0; i < 10; i++) action();
  const ms_samples = [];
  let result;
  for (let i = 0; i < 30; i++) {
    const start = performance.now();
    result = action();
    ms_samples.push(performance.now()-start);
  }
  const heap_delta_samples = [];
  if (process.argv.includes("--heap") && globalThis.gc) {
    result = undefined;
    for (let i = 0; i < 7; i++) {
      globalThis.gc();
      const before = process.memoryUsage().heapUsed;
      result = action();
      heap_delta_samples.push(process.memoryUsage().heapUsed-before);
      if (i < 6) result = undefined;
    }
  }
  const order_sha256 = createHash("sha256").update(JSON.stringify(result.map(work => work.id))).digest("hex");
  console.log(JSON.stringify({name, works: works.length, matched: result.length, ms_samples, heap_delta_samples, order_sha256}));
}
