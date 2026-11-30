import assert from "node:assert/strict";
import test from "node:test";
import { LatestRequest } from "../src/latest.ts";

test("out-of-order search and detail responses cannot replace the latest result", async () => {
  const latest = new LatestRequest();
  let response = "";
  let stopped = 0;
  let finishOld!: () => void;
  const old = new Promise<void>((resolve) => { finishOld = resolve; });
  const oldCurrent = latest.track({ cancel: () => { stopped += 1; } });
  const applyOld = old.then(() => { if (oldCurrent()) response = "old"; });
  const newCurrent = latest.track({ cancel: () => { stopped += 1; } });
  await Promise.resolve().then(() => { if (newCurrent()) response = "new"; });
  finishOld();
  await applyOld;
  assert.equal(response, "new");
  assert.equal(stopped, 1);
  latest.cancel();
  assert.equal(newCurrent(), false);
});
