import assert from "node:assert/strict";
import test from "node:test";
import { backdropSource } from "../src/backdropSource.ts";

test("uses a valid HD background, otherwise falls back to the cover and then gradient", async () => {
  const seen: string[] = [];
  const decode = async (ref: string) => { seen.push(ref); return ref === "broken" ? null : "/" + ref; };
  assert.deepEqual(await backdropSource("cover", "hd", decode, () => true), { src: "/hd", sharp: true });
  assert.deepEqual(seen.splice(0), ["hd"]);
  assert.deepEqual(await backdropSource("cover", "broken", decode, () => true), { src: "/cover", sharp: false });
  assert.deepEqual(seen.splice(0), ["broken", "cover"]);
  assert.deepEqual(await backdropSource("broken", null, decode, () => true), { src: null, sharp: false });
});

test("a superseded background read cannot publish or request its cover fallback", async () => {
  let active = true;
  const seen: string[] = [];
  const result = await backdropSource("cover", "broken", async (ref) => {
    seen.push(ref);
    active = false;
    return null;
  }, () => active);
  assert.equal(result, undefined);
  assert.deepEqual(seen, ["broken"]);
});
