import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const windows = process.platform === "win32";
const required = new Set([
  "TestPhase7DirectoryRequiresExplicitFixture", "TestPhase7History", "TestPhase7Cutover",
  "TestPhase7UpgradeProcessExit", "TestPhase7UpgradeRejectsAliases", "TestLibraryAliasBeforeOpen",
  "TestPhase7UpgradeRollback", "TestPhase7RejectTransientAuthority", "TestPhase7OpenBoundaries",
  "TestPhase7StopAllStages", "TestPhase7HandoffAndRetarget", "TestPhase7StaleAuthorityCannotSettle",
  "TestKnownChildPreventsRelease", "TestTargetNeedsConfirmedLiveMember", "TestSampleDuringTargetExit",
  "TestCandidateDirectEntryAndStop", "TestCandidateChildRecovery", "TestCandidateReplayHandoff",
  "TestCandidateRejectsClockBelowPriorCheckpoint", "TestStopBeforeEmptyDoesNotStrandLaunch",
  "TestSubmillisecondTail", "TestResumeAfterSleepWithClockCorrection", "TestSkipFailedSavePreservesIntent",
  "TestExplicitQuitDrainsThenStopsOnce", "TestIdleCheckSealsStartOnlyOnSuccess",
  "TestHiddenQuitFailureCanRetry", "TestFlushFailureConsumesTicket", "TestMaintenanceAndStaleReply",
  ...(windows ? [
    "TestNativeTreeAndIsolation", "TestNativeX86", "TestNativeFailureAndCleanup", "TestNativePIDIdentity",
    "TestNativeManagerExit", "TestNativeNamedReopen", "TestNativeLostJobRecovery", "TestNativePlayCheckpoint",
    "TestNativeBindingEvidence", "TestNativePlayClockSmoke", "TestSecondInstanceWaitsForVisibleWindow",
    "TestNativeDirectEntry",
  ] : []),
]);
const scratch = mkdtempSync(join(tmpdir(), "shionari-phase7-"));
const env = {
  ...process.env, GOWORK: "off", GOFLAGS: "", GOOS: "", GOARCH: "",
  SHIONARI_DATA_DIR: join(scratch, "data"), SHIONARI_FIXTURES: scratch,
  SHIONARI_TEST_SQL_SHA256: "", SHIONARI_TEST_INTERCHANGE: "",
  SHIONARI_BACKUP_HELPER: "", SHIONARI_BACKUP_ROOT: "", SHIONARI_BACKUP_ZIP: "",
};

function go(args, extra = {}, capture = false) {
  const result = spawnSync("go", args, {
    cwd: root, env: { ...env, ...extra }, encoding: "utf8", maxBuffer: 32 * 1024 * 1024,
    stdio: capture ? ["ignore", "pipe", "inherit"] : "inherit",
  });
  if (result.error) throw result.error;
  if (capture) {
    for (const line of result.stdout.split("\n")) {
      if (!line) continue;
      const e = JSON.parse(line);
      if (e.Action === "pass" && e.Test && required.delete(e.Test)) console.log("PASS", e.Test);
      if (e.Action === "output" && (result.status || !e.Test)) process.stdout.write(e.Output);
      // Go emits a package skip for the Windows fixture executable (no test files).
      if (e.Action === "skip" && e.Test && e.Test !== "TestNativeManagerHelper") {
        required.add(e.Test);
      }
    }
    if (required.size) throw new Error("missing, skipped or failed: " + [...required].join(", "));
  }
  if (result.status !== 0) throw new Error("go " + args.join(" ") + " failed");
}

try {
  go(["vet", "-tags=phase7qa", "./..."]);
  if (windows) {
    for (const [arch, name] of [["amd64", "x64"], ["386", "x86"]]) {
      go(["build", "-o", join(scratch, "launch-fixture-" + name + ".exe"), "./cmd/launch-fixture"],
        { GOARCH: arch, CGO_ENABLED: "0" });
    }
  }
  go(["test", "-count=1", "-tags=phase7qa", "-json", "./..."], {}, true);
  console.log(windows ? "Native tests passed. Manual Windows QA still required." :
    "Host tests passed. Windows native tests did not run.");
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
