import assert from "node:assert/strict";
import test from "node:test";
import { AppearanceWrites, backgroundStyle, type AppearanceStatus } from "../src/appearance.ts";

const defaults = { blur: 50, brightness: 70, motion: "system" };

test("live visual parameters preserve the Phase 5 baseline and cap HD blur", () => {
  assert.deepEqual(backgroundStyle(defaults), {
    "--cover-blur-factor": 1, "--sharp-blur": "0px", "--background-brightness": 1,
  });
  const maximum = backgroundStyle({ ...defaults, blur: 100, brightness: 100 });
  assert.equal(maximum["--cover-blur-factor"], 2);
  assert.equal(maximum["--sharp-blur"], "3px");
  assert.equal(maximum["--background-brightness"], 100 / 70);
});

test("flush batches a drag, serializes new changes behind an older IPC, and waits for the last write", async () => {
  const requests: number[] = [];
  const reports: AppearanceStatus[] = [];
  let reply = () => {};
  const writer = new AppearanceWrites((value) => {
    requests.push(value.blur);
    return new Promise<void>((resolve) => { reply = resolve; });
  }, (status) => reports.push(status), 60_000);
  writer.change({ ...defaults, blur: 5 });
  writer.change({ ...defaults, blur: 10 });
  const flushing = writer.flush();
  await Promise.resolve();
  assert.deepEqual(requests, [10]);
  writer.change({ ...defaults, blur: 95 });
  reply();
  while (requests.length < 2) await new Promise<void>((resolve) => setImmediate(resolve));
  assert.equal(reports.at(-1)?.kind, "pending");
  assert.deepEqual(requests, [10, 95]);
  reply();
  assert.equal(await flushing, true);
  assert.equal(await writer.flush(), true);
  assert.equal(reports.at(-1)?.kind, "saved");
});

test("a failed commit stays unsaved, can be retried, and reset writes the defaults", async () => {
  let fail = true;
  let durable = { ...defaults, motion: "off" };
  let status: AppearanceStatus | undefined;
  const writer = new AppearanceWrites(async (next) => {
    if (fail) throw new Error("fixture write failed");
    durable = next;
  }, (next) => { status = next; }, 60_000);
  writer.change(defaults);
  assert.equal(await writer.flush(), false);
  assert.equal(status?.kind, "error");
  assert.equal(durable.motion, "off");
  fail = false;
  assert.equal(await writer.flush(), true);
  assert.deepEqual(durable, defaults);
});

test("clearing a journal saves an empty string and finishes closing", async () => {
  const values: string[] = [];
  const writes = new AppearanceWrites<string>(async value => { values.push(value); }, () => {});
  writes.change("初稿");
  writes.change("");
  assert.equal(await writes.flush(), true);
  assert.deepEqual(values, [""]);
});
