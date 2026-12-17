import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative, resolve } from "node:path";
import { build } from "vite";
import assert from "node:assert/strict";

const phase7 = process.argv.includes("--phase7");
const dir = mkdtempSync(join(tmpdir(), "shionari-"));
const data = join(dir, "data");
const outDir = join(dir, "web");
const binary = join(dir, "smoke");
const overlay = join(dir, "overlay.json");

try {
  if (phase7) {
    mkdirSync(data);
    writeFileSync(join(data, ".shionari-phase7-qa"), "synthetic");
  }
  await build({
    define: { __SMOKE_DATA__: JSON.stringify(data) },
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
  execFileSync("go", ["build", "-tags", phase7 ? "production,phase7qa" : "production", "-overlay", overlay, "-o", binary, "."],
    { cwd: "..", stdio: "inherit" });

  for (const favorite of [1, 0]) {
    execFileSync(binary, [], {
      env: { ...process.env, SHIONARI_DATA_DIR: data }, stdio: "inherit", timeout: 20000, killSignal: "SIGKILL",
    });
    const rows = execFileSync("sqlite3", ["-readonly", join(data, "shionari.sqlite"), `SELECT title,favorite FROM ${phase7 ? "v9_" : ""}works`]);
    assert.equal(rows.toString().trim(), "合成作品|" + favorite);
    console.log(favorite ? "PASS import and profile refresh" : "PASS restart and readback");
  }
} finally {
  rmSync(dir, { recursive: true, force: true });
}
