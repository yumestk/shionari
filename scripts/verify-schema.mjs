import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const phase7 = process.argv[2] === "--phase7";
if (process.argv.length !== (phase7 ? 3 : 2)) throw new Error("usage: node scripts/verify-schema.mjs [--phase7]");
const root = fileURLToPath(new URL("../", import.meta.url));
const migrations = join(root, "internal/storage/migrations");
const files = readdirSync(migrations).filter(name => name.endsWith(".sql") && (phase7 || name !== "009_timing.sql")).sort();
const histories = ["v7-lf", "v7-crlf", "v8-lf", "v8-crlf"];
const tests = [
  "TestHistoricalSchemaLineEndings",
  "TestRealPhase6BV7BackupMigration",
  "TestV8BackupRoundTripsAllPersonalData",
  "TestRejectInvalidArchivesBeforeInstallation",
  "TestLeaseAndRestoreCrashInSeparateProcesses",
  "TestSchemaSQLLineEndings",
  ...(phase7 ? ["TestPhase7History", "TestPhase7Cutover"] : []),
];

function passedRun(label, result, pending) {
  if (result.error) throw result.error;
  for (const line of result.stdout.trim().split("\n")) {
    if (!line) continue;
    const event = JSON.parse(line);
    if (event.Action === "pass") pending.delete(event.Test);
    if (event.Action === "skip") pending.add(event.Test);
    if (event.Action === "fail" || event.Output?.includes(".go:")) {
      console.error(label, event.Output?.trim() ?? event.Test ?? event.Package);
    }
  }
  if (result.stderr) process.stderr.write(result.stderr);
  return result.status === 0 && pending.size === 0;
}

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
    const options = {
      cwd: root, encoding: "utf8",
      // Go can prefer a logical PWD (e.g. /var) to the physical cwd used
      // for the overlay keys (/private/var). Both paths must match exactly.
      env: { ...process.env, PWD: root, GOWORK: "off", GOFLAGS: "", SHIONARI_DATA_DIR: join(dir, "data"),
        SHIONARI_BACKUP_HELPER: "", SHIONARI_BACKUP_ROOT: "", SHIONARI_BACKUP_ZIP: "",
        SHIONARI_TEST_INTERCHANGE: phase7 ? dir : "" },
    };
    const result = spawnSync("go", [
      "test", ...(phase7 ? ["-tags=phase7qa"] : []), "-json", "-count=1", "-overlay", overlay, "-run", "^(" + tests.join("|") + ")$",
      "./internal/backup", "./internal/storage",
    ], {
      ...options, env: { ...options.env, SHIONARI_TEST_SQL_SHA256: sha },
    });
    const pending = new Set(tests);
    for (const history of histories) {
      if (phase7) pending.add(`TestPhase7History/${history}`);
      for (const step of ["import", "create", "rollback"]) {
        pending.add(`TestHistoricalSchemaLineEndings/${history}/${step}`);
      }
    }
    pending.add("TestLeaseAndRestoreCrashInSeparateProcesses/forced-exit-after-commit-from-v7");
    for (const change of ["changed_check", "changed_index", "extra_trigger", "future_schema"]) {
      pending.add(`TestRejectInvalidArchivesBeforeInstallation/${change}`);
    }
    pending.add("TestSchemaSQLLineEndings/literal");
    let passed = passedRun(mode, result, pending);
    if (passed && phase7) {
      for (const history of histories) pending.add(`TestPhase7History/${history}/candidate_rollback`);
      const w1 = spawnSync("go", [
        "test", "-json", "-count=1", "-run", "^TestPhase7History$", "./internal/backup",
      ], options);
      passed = passedRun(mode + " W1", w1, pending);
    }
    console.log(mode, sha, passed ? "PASS" : "FAIL", ...pending);
    if (!passed) process.exitCode = 1;
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
