import assert from "node:assert/strict";
import test from "node:test";
import { launchPresentation } from "../src/launchState.ts";

test("only a ready idle work can start, active and interrupted locks override path changes", () => {
  const status = { workId: "1", state: "idle", installation: "ready", detail: "" };
  assert.equal(launchPresentation(status).canStart, true);
  assert.equal(launchPresentation().canStart, false);
  for (const installation of ["unconfigured", "invalid", "unsupported"]) {
    assert.equal(launchPresentation({ ...status, installation }).canStart, false);
  }
  for (const state of ["starting", "running", "interrupted"]) {
    const controls = launchPresentation({ ...status, state, installation: "invalid" });
    assert.equal(controls.canStart, false);
    assert.equal(controls.locked, true);
  }
});
