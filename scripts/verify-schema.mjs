import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const migrations = join(root, "internal/storage/migrations");
const files = readdirSync(migrations).filter(name => name.endsWith(".sql")).sort();
const tests = [
  "TestHistoricalSchemaLineEndings",
  "TestRealPhase6BV7BackupMigration",
  "TestV8BackupRoundTripsAllPersonalData",
  "TestRejectInvalidArchivesBeforeInstallation",
  "TestLeaseAndRestoreCrashInSeparateProcesses",
  "TestSchemaSQLLineEndings",
];

for (const mode of ["lf", "crlf", "mixed"]) {
  const dir = mkdtempSync(join(tmpdir(), "shionari-schema-"));
  try {
    const Replace = {};
    const digest = createHash("sha256");
    for (const [i, name] of files.entries()) {
      const source = join(migrations, name);
      const sql = readFileSync(source, "utf8").replaceAll("\r\n", "\n");
      const crlf = mode === "crlf" || (mode === "mixed" && i % 2 === 1);
      Replace[source] = join(dir, name);
      const content = crlf ? sql.replaceAll("\n", "\r\n") : sql;
      digest.update(content);
      writeFileSync(Replace[source], content);
    }
    const overlay = join(dir, "overlay.json");
    writeFileSync(overlay, JSON.stringify({ Replace }));
    const sha = digest.digest("hex");
    const result = spawnSync("go", [
      "test", "-json", "-count=1", "-overlay", overlay, "-run", "^(" + tests.join("|") + ")$",
      "./internal/backup", "./internal/storage",
    ], {
      cwd: root, encoding: "utf8",
      env: { ...process.env, GOWORK: "off", SHIONARI_DATA_DIR: join(dir, "data"), SHIONARI_TEST_SQL_SHA256: sha },
    });
    if (result.error) throw result.error;
    const pending = new Set(tests);
    for (const history of ["v7-lf", "v7-crlf", "v8-lf", "v8-crlf"]) {
      for (const step of ["import", "create", "rollback"]) {
        pending.add(`TestHistoricalSchemaLineEndings/${history}/${step}`);
      }
    }
    pending.add("TestLeaseAndRestoreCrashInSeparateProcesses/forced-exit-after-commit-from-v7");
    for (const change of ["changed_check", "changed_index", "extra_trigger", "future_schema"]) {
      pending.add(`TestRejectInvalidArchivesBeforeInstallation/${change}`);
    }
    pending.add("TestSchemaSQLLineEndings/literal");
    for (const line of result.stdout.trim().split("\n")) {
      if (!line) continue;
      const event = JSON.parse(line);
      if (event.Action === "pass") pending.delete(event.Test);
      if (event.Action === "skip") pending.add(event.Test);
      if (event.Action === "fail" || event.Output?.includes(".go:")) {
        console.error(mode, event.Output?.trim() ?? event.Test ?? event.Package);
      }
    }
    if (result.stderr) process.stderr.write(result.stderr);
    const passed = result.status === 0 && pending.size === 0;
    console.log(mode, sha, passed ? "PASS" : "FAIL", ...pending);
    if (!passed) process.exitCode = 1;
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
