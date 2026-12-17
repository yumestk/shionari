import assert from "node:assert/strict";
import test from "node:test";
import { confirmedRecovery, launchPresentation } from "../src/launchState.ts";

test("only a ready idle work can start, active and interrupted locks override path changes", () => {
  const status = {
    workId: "1", state: "idle", installation: "ready", detail: "", recoveryKey: "", recoveryRequiresRestart: false,
    lastPlayedAtUtcMs: null, playClockUnavailable: false,
  };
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

test("cancel and Escape preserve the reservation, explicit confirmation keeps the reviewed snapshot", () => {
  const review = { workId: "17", title: "QA", expected: "old-snapshot", requiresRestart: false };
  assert.equal(confirmedRecovery(review, "cancel", true, true), null);
  assert.equal(confirmedRecovery(review, "", true, true), null);
  assert.equal(confirmedRecovery(review, "release", false, true), null);
  assert.equal(confirmedRecovery({ ...review, requiresRestart: true }, "release", true, false), null);
  assert.deepEqual(confirmedRecovery(review, "release", true, false), {
    workId: "17", expected: "old-snapshot", restarted: false,
  });
});
