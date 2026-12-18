import { execFileSync } from "node:child_process";
import { mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative, resolve } from "node:path";
import { build } from "vite";
import { DatabaseSync } from "node:sqlite";
import assert from "node:assert/strict";

const dir = mkdtempSync(join(tmpdir(), "shionari-"));
const data = join(dir, "data");
const outDir = join(dir, "web");
const binary = join(dir, process.platform === "win32" ? "smoke.exe" : "smoke");
const exe = process.platform === "win32" ? join(dir, "游戏 目录", "fixture.exe") : "";
const overlay = join(dir, "overlay.json");

try {
  if (exe) execFileSync("go", ["build", "-o", exe, "./cmd/launch-fixture"], { cwd:"..", stdio:"inherit" });
  await build({
    define: { __SMOKE_DATA__: JSON.stringify(data), __SMOKE_EXE__: JSON.stringify(exe) },
    plugins: [{
      name: "native-smoke",
      transformIndexHtml: {
        order: "pre",
        handler: () => [{ tag: "script", attrs: { type: "module", src: "/tests/native.ts" }, injectTo: "body" }],
      },
    }],
    build: { outDir, emptyOutDir: true },
  });
  const Replace: Record<string, string> = {};
  for (const file of readdirSync(outDir, { recursive: true, withFileTypes: true })) {
    if (file.isFile()) {
      Replace[join(resolve("dist"), relative(outDir, file.parentPath), file.name)] = join(file.parentPath, file.name);
    }
  }
  writeFileSync(overlay, JSON.stringify({ Replace }));
  execFileSync("go", ["build", "-tags", "production", "-overlay", overlay, "-o", binary, "."],
    { cwd: "..", stdio: "inherit" });

  for (const favorite of [1, 0]) {
    execFileSync(binary, [], {
      env: { ...process.env, SHIONARI_DATA_DIR: data, WEBVIEW2_USER_DATA_FOLDER: join(dir, "webview") }, stdio: "inherit", timeout: 40000, killSignal: "SIGKILL",
    });
    const db = new DatabaseSync(join(data, "shionari.sqlite"), { readOnly:true });
    const journal = new DatabaseSync(join(data, "journal.sqlite"), { readOnly:true });
    try {
      assert.equal(db.prepare("PRAGMA user_version").get()?.user_version, 8);
      if (exe) assert.equal(db.prepare("SELECT exe_path FROM launch_configs").get()?.exe_path, exe);
      assert.equal(db.prepare("SELECT COUNT(*) AS n FROM launches").get()?.n, 0);
      assert.equal(db.prepare("SELECT COUNT(*) AS n FROM play_sessions").get()?.n, 0);
      const work = db.prepare("SELECT title, favorite FROM works").get();
      assert.equal(work?.title, "合成作品");
      assert.equal(work?.favorite, favorite);
      assert.equal(journal.prepare("SELECT body FROM notes").get()?.body, "潮声。");
    } finally {
      journal.close();
      db.close();
    }
    if (exe) console.log("PASS Windows path, zero launches and sessions");
    console.log(favorite ? "PASS import and profile refresh" : "PASS restart and readback");
  }
} finally {
  rmSync(dir, { recursive: true, force: true, maxRetries:6, retryDelay:250 });
}
