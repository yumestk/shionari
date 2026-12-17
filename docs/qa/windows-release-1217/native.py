"""Windows only. Pass a freshly built Shionari and cmd/launch-fixture x86 EXE."""
import argparse
from contextlib import closing, contextmanager
import ctypes as ct
import hashlib
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import time
import uuid

import psutil
import win32con
import win32event
import win32process
import win32service

kernel = ct.WinDLL("kernel32", use_last_error=True)
kernel.OpenProcess.restype = kernel.OpenJobObjectW.restype = ct.c_void_p
HANDLE = ct.c_void_p


def wait_for(read, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        value = read()
        if value:
            return value
        time.sleep(0.05)
    raise TimeoutError(read)


def require(ok, explanation):
    if not ok:
        raise RuntimeError(explanation)


def launch(desktop, argv, env):
    info = win32process.STARTUPINFO()
    info.lpDesktop = desktop
    process, thread, pid, _ = win32process.CreateProcess(
        None, subprocess.list2cmdline(argv), None, None, False,
        win32con.CREATE_NO_WINDOW, env, None, info)
    thread.Close()
    return process, pid


@contextmanager
def manager(exe, root, crash=False):
    desktop = "ShionariQA" + uuid.uuid4().hex
    desk = win32service.CreateDesktop(desktop, 0, win32con.GENERIC_ALL, None)
    env = dict(os.environ, SHIONARI_DATA_DIR=str(root), APPDATA=str(root.parent / desktop))
    process, pid = launch(desktop, [exe], env)
    try:
        yield desktop, pid
    finally:
        if not crash:
            script = f"$p=Get-Process -Id {pid}; if($p.MainWindowHandle){{$p.CloseMainWindow()}}"
            if win32event.WaitForSingleObject(process, 0) != 0:
                helper, _ = launch(desktop, ["powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script], env)
                win32event.WaitForSingleObject(helper, 5000)
        if win32event.WaitForSingleObject(process, 0 if crash else 8000) != 0:
            win32process.TerminateProcess(process, 99)
            win32event.WaitForSingleObject(process, 5000)
        code = win32process.GetExitCodeProcess(process)
        process.Close()
        desk.CloseDesktop()
        require(code == (99 if crash else 0), f"Unexpected exit {code}")


def invoke(desktop, pid, play):
    script = r"""
    Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
    $proc = Get-Process -Id PID_ARG
    for ($i=0; $i -lt 75; $i++) {
        $proc.Refresh()
        if ($proc.MainWindowHandle) {
            $win = [Windows.Automation.AutomationElement]::FromHandle($proc.MainWindowHandle)
            $all = $win.FindAll([Windows.Automation.TreeScope]::Descendants,[Windows.Automation.Condition]::TrueCondition)
            $buttons = $all | Where-Object {$_.Current.ControlType.ProgrammaticName -eq 'ControlType.Button'}
            if ('ACTION' -eq 'play') {
                $button = $buttons | Where-Object {$_.Current.Name -eq '继续故事'} | Select-Object -First 1
                if ($button) {
                    $button.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
                    exit 0
                }
            } elseif ($buttons | Where-Object {$_.Current.Name -eq '首页'}) { exit 0 }
        }
        Start-Sleep -Milliseconds 150
    }
    exit 2
    """.replace("PID_ARG", str(pid)).replace("ACTION", "play" if play else "read")
    helper, _ = launch(desktop, ["powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script], dict(os.environ))
    require(win32event.WaitForSingleObject(helper, 25000) == 0 and
            win32process.GetExitCodeProcess(helper) == 0, "UI Automation failed")


def filetimes(handle):
    times = (ct.c_longlong * 4)()
    if not kernel.GetProcessTimes(handle, *[ct.byref(times, 8*i) for i in range(4)]):
        raise ct.WinError(ct.get_last_error())
    return times[0], times[1]


def check_member(handle, token):
    job = HANDLE(kernel.OpenJobObjectW(4, False, "Global\\Shionari-Launch-" + token))
    if not job:
        raise ct.WinError(ct.get_last_error())
    try:
        found = ct.c_int()
        require(kernel.IsProcessInJob(handle, job, ct.byref(found)) and found.value, "Leaf outside Job")
    finally:
        kernel.CloseHandle(job)


def observe(exe, fixture, case, folder):
    root = folder / "隔离 档案"
    db = root / "shionari.sqlite"
    game = folder / "合成 作品"
    game.mkdir()
    image = game / "起動 游戏.exe"
    shutil.copyfile(fixture, image)
    (game / "fixture.json").write_text('{"Seconds":60,"Depth":2}', encoding="ascii")
    with manager(exe, root) as app:
        invoke(*app, False)
    require(db.is_file(), "Isolated database missing")
    with closing(sqlite3.connect(db)) as writer, writer:
        writer.execute("INSERT INTO works(title,created_at_utc_ms) VALUES('QA',1700000000000)")
        writer.execute("INSERT INTO launch_configs VALUES(1,?)", (str(image),))

    def rows(sql):
        with closing(sqlite3.connect(db.as_uri()+"?mode=ro", uri=True)) as reader:
            return reader.execute(sql).fetchall()

    def ledger():
        return rows("""SELECT s.owner_pid,s.started_at_utc_ms,s.last_confirmed_at_utc_ms,
                       s.end_reason,coalesce(sum(p.credited_ms),0)
                       FROM play_sessions s LEFT JOIN play_spans p ON p.session_id=s.id
                       GROUP BY s.id ORDER BY s.started_at_utc_ms""")

    def total():
        return sum(row[-1] for row in ledger())

    result = {"case": case}
    handle = None
    try:
        with manager(exe, root, case == "crash") as app:
            invoke(*app, True)
            wait_for(total)
            pid, token = rows("SELECT root_pid,token FROM launches WHERE phase='running'")[0]
            marker = json.loads((game / f"started-{pid}-0.json").read_text(encoding="utf-8"))
            handle = HANDLE(kernel.OpenProcess(0x101000, False, marker["PID"]))
            require(handle and Path(psutil.Process(marker["PID"]).exe()).samefile(image)
                    and marker["Arch"] == "386" and not psutil.pid_exists(pid), "Unexpected process tree")
            check_member(handle, token)
            gate = game / f"release-{pid}"
            result.update(root=pid, leaf=marker["PID"], checkpoint=ledger(), member=True)
            if case == "normal":
                gate.touch()
                wait_for(lambda: not rows("SELECT 1 FROM launches"))
            else:
                time.sleep(1.4)
        result.update(closed=ledger())
        if case != "normal":
            require(not filetimes(handle)[1], "Leaf died with manager")
            job = HANDLE(kernel.OpenJobObjectW(4, False, "Global\\Shionari-Launch-" + token))
            result["reopen_error"] = 0 if job else ct.get_last_error()
            if job:
                kernel.CloseHandle(job)
            with manager(exe, root) as app:
                invoke(*app, False)
                started = time.monotonic()
                before = total()
                time.sleep(11)
                require(not filetimes(handle)[1], "Leaf exited during observation")
                result.update(observed_ms=round((time.monotonic()-started)*1000),
                              gain_ms=total()-before, reopened=ledger())
                gate.touch()
                wait_for(lambda: filetimes(handle)[1])
                time.sleep(1.5)
        created, ended = filetimes(handle)
        require(ended > created, "Expected leaf exit")
        result.update(leaf_created=created, leaf_exit=ended, leaf_ms=round((ended-created)/10000),
                      final=ledger(), remaining=len(rows("SELECT 1 FROM launches")))
        with manager(exe, root) as app:
            invoke(*app, False)
        result.update(stable=ledger() == result["final"])
        return result
    finally:
        if handle:
            kernel.CloseHandle(handle)


def issues(row):
    errors = []
    credit = sum(s[-1] for s in row["final"])
    if not row["stable"] or any(s[3] is None for s in row["final"]):
        errors.append("unsettled or changed on restart")
    if credit > row["leaf_ms"] + 250:
        errors.append("overcount")
    if row["case"] == "normal":
        if row["remaining"] or len(row["final"]) != 1 or row["final"][0][3] != "job_empty" or row["leaf_ms"]-credit > 1600:
            errors.append("normal settlement")
    elif row["gain_ms"] < 4000:
        errors.append("no sustained tracking after reopen")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("shionari", type=Path)
    parser.add_argument("fixture", type=Path)
    args = parser.parse_args()
    files = [p.resolve(strict=True) for p in (args.shionari, args.fixture)]
    print(json.dumps({"sha256": [hashlib.sha256(p.read_bytes()).hexdigest() for p in files]}), flush=True)
    failed = False
    for case in ("normal", "close", "crash"):
        with tempfile.TemporaryDirectory(prefix="winqa-") as folder:
            result = observe(*files, case, Path(folder))
            result["issues"] = issues(result)
            print(json.dumps(result), flush=True)
            failed |= bool(result["issues"])
            time.sleep(1)
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
