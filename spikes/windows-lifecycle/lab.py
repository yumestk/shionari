"""Run from the checkout root. Only pass lab binaries built from this repository."""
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
import sys
import tempfile
import time
import uuid

import psutil
import win32con
import win32event
import win32gui
import win32process
import win32service

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "docs/qa/windows-release-1217"))
from native import HANDLE, filetimes, kernel, launch, require, wait_for

user = ct.WinDLL("user32", use_last_error=True)
ENUM = ct.WINFUNCTYPE(ct.c_int, HANDLE, HANDLE)
QUERY = 4


def emit(case, **data):
    print(json.dumps({"case": case, **data}), flush=True)


def sql(folder, statement):
    path = folder / "isolated/shionari.sqlite"
    if not path.exists():
        return []
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        # The occupancy host can be observed during the initial schema migration.
        if not db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='launches'").fetchone():
            return []
        return db.execute(statement).fetchall()


def sessions(folder):
    return sql(folder, """SELECT owner_pid, started_at_utc_ms,last_confirmed_at_utc_ms,end_reason,
        coalesce(sum(credited_ms),0) FROM play_sessions s LEFT JOIN play_spans p ON p.session_id=s.id
        GROUP BY s.id ORDER BY started_at_utc_ms""")


def running(folder):
    return sql(folder, "SELECT root_pid,root_created,token FROM launches WHERE phase='running'")


def credit(folder):
    return sum(row[-1] for row in sessions(folder))


def windows(desk, pid):
    result = []

    @ENUM
    def visit(hwnd, _):
        try:
            if win32process.GetWindowThreadProcessId(hwnd)[1] == pid and win32gui.IsWindowVisible(hwnd):
                result.append((hwnd, win32gui.GetWindowText(hwnd)))
        except win32gui.error:
            pass
        return 1

    ct.set_last_error(0)
    if not user.EnumDesktopWindows(HANDLE(int(desk)), visit, None) and ct.get_last_error():
        raise ct.WinError(ct.get_last_error())
    return result


@contextmanager
def sandbox(binary, depth=2):
    with tempfile.TemporaryDirectory(prefix="w23-") as temp:
        folder = Path(temp)
        (folder / "isolated").mkdir()
        (folder / "w23.synthetic").touch()
        game = folder / "合成 作品"
        game.mkdir()
        shutil.copyfile(binary, game / "entry.exe")
        (game / "fixture.json").write_text(json.dumps({"Depth": depth, "Seconds": 75}))
        name = "W23" + uuid.uuid4().hex
        desk = win32service.CreateDesktop(name, 0, win32con.GENERIC_ALL, None)
        try:
            yield folder, game, (name, desk)
        finally:
            desk.CloseDesktop()
            time.sleep(0.7)


@contextmanager
def host(exe, folder, desktop, mode):
    name, desk = desktop
    profile = folder/uuid.uuid4().hex
    env = dict(os.environ, SHIONARI_DATA_DIR=str(folder/"isolated"), APPDATA=str(profile),
               WEBVIEW2_USER_DATA_FOLDER=str(profile/"webview"))
    process, pid = launch(name, [exe, mode], env)
    try:
        def find():
            require(win32event.WaitForSingleObject(process, 0) != 0, "host exited before window")
            return next((h for h, title in windows(desk, pid) if title == "W23"), None)
        hwnd = wait_for(find, 25)
        yield process, pid, hwnd
    finally:
        if win32event.WaitForSingleObject(process, 0) != 0:
            (folder / "quit").touch()
            if win32event.WaitForSingleObject(process, 8000) != 0:
                win32process.TerminateProcess(process, 91)
                win32event.WaitForSingleObject(process, 5000)
                raise RuntimeError("host timed out")
        process.Close()


def exit_host(process, folder, crash=False):
    if crash:
        win32process.TerminateProcess(process, 99)
    else:
        (folder / "quit").touch()
    require(win32event.WaitForSingleObject(process, 10000) == 0, "exit timeout")
    require(win32process.GetExitCodeProcess(process) == (99 if crash else 0), "unexpected exit")


def job_query(token):
    return HANDLE(kernel.OpenJobObjectW(QUERY, False, "Global\\Shionari-Launch-" + token))


def query_error(token):
    job = job_query(token)
    if not job:
        return ct.get_last_error()
    kernel.CloseHandle(job)
    return 0


def member(job, handle):
    found = ct.c_int()
    if not kernel.IsProcessInJob(handle, job, ct.byref(found)):
        raise ct.WinError(ct.get_last_error())
    return bool(found.value)


@contextmanager
def process_ref(pid, image):
    ref = HANDLE(kernel.OpenProcess(0x101000, False, pid))
    require(bool(ref), "process unavailable")
    try:
        require(Path(psutil.Process(pid).exe()).samefile(image), "wrong image")
        yield ref
    finally:
        kernel.CloseHandle(ref)


def leaf(folder, game):
    pid, _, token = running(folder)[0]
    path = game / f"started-{pid}-0.json"
    wait_for(lambda: path.is_file() and path.stat().st_size)
    data = json.loads(path.read_text(encoding="utf-8"))
    require(data["Group"] == pid and data["Arch"] == "386", "wrong synthetic tree")
    return data["PID"], token, game / f"release-{pid}"


def finish_leaf(ref, gate):
    gate.touch()
    require(kernel.WaitForSingleObject(ref, 4000) == 0, "fixture did not exit")
    start, end = filetimes(ref)
    return round((end-start)/10000)


def window_case(args, background):
    mode = "background" if background else "exit"
    with sandbox(args.fixture) as (folder, game, desktop):
        with host(args.host, folder, desktop, mode) as (process, pid, hwnd):
            wait_for(lambda: credit(folder))
            child, token, gate = leaf(folder, game)
            with process_ref(child, game/"entry.exe") as ref:
                old = sessions(folder)
                win32gui.PostMessage(hwnd, win32con.WM_CLOSE, 0, 0)
                if background:
                    wait_for(lambda: not win32gui.IsWindowVisible(hwnd))
                    wait_for(lambda: credit(folder) > old[0][-1])
                    hidden = sessions(folder)
                    require(len(hidden) == 1 and hidden[0][:2] == old[0][:2] and
                            hidden[0][3] is None and not win32gui.IsWindowVisible(hwnd), "not continuous")
                    (folder / "show").touch()
                    wait_for(lambda: win32gui.IsWindowVisible(hwnd))
                    require(win32process.GetWindowThreadProcessId(hwnd)[1] == pid, "different window")
                    exit_host(process, folder)
                else:
                    require(win32event.WaitForSingleObject(process, 8000) == 0 and
                            win32process.GetExitCodeProcess(process) == 0, "WM_CLOSE did not exit")
                    hidden = None
                require(not filetimes(ref)[1], "exit killed game")
                end = sessions(folder)
                require(len(end) == 1 and end[0][3] == "manager_closed", "incorrect close")
                emit(mode, pid=pid, leaf=child, before=old, hidden=hidden, closed=end,
                     job_error=query_error(token), game_survived=True, leaf_ms=finish_leaf(ref, gate))


def save_target(folder, token, pid, ref, image):
    job = job_query(token)
    require(bool(job), "Job missing during enrollment")
    try:
        require(member(job, ref) and not filetimes(ref)[1], "not a live member")
        record = dict(pid=pid, created=filetimes(ref)[0], token=token, image=str(image), confirmed=True)
        (folder/"target.json").write_text(json.dumps(record), encoding="utf-8")
        return record
    finally:
        kernel.CloseHandle(job)


def crash_case(args, keep):
    with sandbox(args.fixture) as (folder, game, desktop):
        with host(args.host, folder, desktop, "exit") as (first, owner, _):
            wait_for(lambda: credit(folder))
            child, token, gate = leaf(folder, game)
            with process_ref(child, game/"entry.exe") as ref:
                old = sessions(folder)
                created = filetimes(ref)[0]
                # The driver deliberately acts as the separate read-only handle holder.
                keeper = job_query(token)
                require(keeper and member(keeper, ref), "not enrolled")
                try:
                    if not keep:
                        kernel.CloseHandle(keeper)
                        keeper = None
                    exit_host(first, folder, crash=True)
                    err = query_error(token)
                    require(err == (0 if keep else 2), "unexpected name availability")
                    require(not filetimes(ref)[1], "leaf lost")
                    time.sleep(2.0)
                    before = time.time_ns() // 1000000
                    with host(args.host, folder, desktop, "resume") as (_, current, _):
                        wait_for(lambda: sessions(folder)[0][3] == "interrupted")
                        if keep:
                            wait_for(lambda: len(sessions(folder)) == 2)
                            # Release as soon as the new owner has demonstrably reacquired the Job.
                            kernel.CloseHandle(keeper)
                            keeper = None
                            wait_for(lambda: credit(folder) > old[0][-1])
                        else:
                            time.sleep(6)
                        recovered = sessions(folder)
                        require(filetimes(ref) == (created, 0), "leaf changed")
                        require(recovered[0][-1] == old[0][-1], "rewrote old checkpoint")
                        life = finish_leaf(ref, gate)
                        if keep:
                            wait_for(lambda: not running(folder))
                        else:
                            time.sleep(1.4)
                        settled = sessions(folder)
                        remaining = len(running(folder))
                        if keep:
                            require(len(settled) == 2 and settled[1][0] == current
                                    and settled[1][1] >= before and settled[1][3] == "job_empty"
                                    and 4000 <= settled[1][-1] <= settled[1][2]-settled[1][1]+150,
                                    "handoff or settlement failed")
                        else:
                            require(len(settled) == 1 and remaining == 1, "lost Job incorrectly reclaimed")
                    emit("keeper" if keep else "lost", leaf=child, created=created, old=old,
                         job_error=err, restart_lower_bound=before, recovered=recovered,
                         final=settled, remaining=remaining, leaf_ms=life)
                finally:
                    if keeper:
                        kernel.CloseHandle(keeper)


def pin_process(args, folder):
    return subprocess.Popen([args.host.with_name("pin.exe"), "-test.v", "-test.run=^TestW23Pinned$"],
                            env=dict(os.environ, SHIONARI_DATA_DIR=str(folder/"isolated")),
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                            creationflags=subprocess.CREATE_NO_WINDOW)


def expect_pin(worker, text):
    output = worker.communicate(timeout=8)[0].decode(errors="replace")
    require(worker.returncode == 0 and text in output and "PASS: TestW23Pinned" in output, output)


def reject_outsider(folder, game, desktop, token):
    # The very same image from the very same directory, outside the Job.
    startup = win32process.STARTUPINFO()
    startup.lpDesktop = desktop[0]
    image = game/"entry.exe"
    handle, thread, pid, _ = win32process.CreateProcess(
        str(image), "entry.exe 1 0 1", None, None, False,
        win32con.CREATE_NO_WINDOW, None, str(game), startup)
    thread.Close()
    try:
        wait_for(lambda: (game/"started-1-0.json").is_file())
        with process_ref(pid, image) as ref:
            require(not filetimes(ref)[1], "outsider must be alive")
            try:
                save_target(folder, token, pid, ref, image)
            except RuntimeError as err:
                require(str(err) == "not a live member" and not filetimes(ref)[1], "wrong rejection")
            else:
                raise RuntimeError("unrelated same-path instance admitted")
    finally:
        (game/"release-1").touch()
        require(win32event.WaitForSingleObject(handle, 4000) == 0, "outsider did not exit")
        handle.Close()


def pin_case(args):
    with sandbox(args.fixture) as (folder, game, desktop):
        with host(args.host, folder, desktop, "exit") as (first, owner, _):
            wait_for(lambda: credit(folder))
            child, token, gate = leaf(folder, game)
            with process_ref(child, game/"entry.exe") as ref:
                reject_outsider(folder, game, desktop, token)
                proof = save_target(folder, token, child, ref, game/"entry.exe")
                expect_pin(pin_process(args, folder), "reject claim")
                exit_host(first, folder, crash=True)
                old = sessions(folder)
                require(len(old) == 1 and query_error(token) == 2, "keeper contaminated pin test")
                controls = []
                for key, bad, why in [
                    ("created", proof["created"] + 1, "identity"),
                    ("image", str(game/"other.exe"), "image"),
                    ("confirmed", False, "binding"),
                    ("token", "different", "binding"),
                ]:
                    (folder/"target.json").write_text(json.dumps(dict(proof, **{key: bad})))
                    expect_pin(pin_process(args, folder), "reject " + why)
                    require(sessions(folder) == old, "invalid evidence changed ledger")
                    controls.append(key)
                (folder/"target.json").write_text(json.dumps(proof))
                time.sleep(2)
                start = time.time_ns() // 1000000
                worker = pin_process(args, folder)
                try:
                    wait_for(lambda: len(sessions(folder)) == 2 or worker.poll() is not None)
                    if worker.poll() is not None:
                        raise RuntimeError(worker.communicate()[0])
                    expect_pin(pin_process(args, folder), "reject claim")
                    wait_for(lambda: credit(folder) > old[0][-1])
                    require(not filetimes(ref)[1] and query_error(token) == 2, "unexpected source")
                    lifetime = finish_leaf(ref, gate)
                    expect_pin(worker, "target stopped")
                finally:
                    if worker.poll() is None:
                        worker.kill()
                        worker.wait()
                end = sessions(folder)
                expect_pin(pin_process(args, folder), "reject identity")
                require(len(end) == 2 and end == sessions(folder) and end[0][3] == "interrupted"
                        and end[0][-1] == old[0][-1] and end[1][0] == worker.pid and end[1][1] >= start
                        and 4000 <= end[1][-1] <= end[1][2]-end[1][1]+150
                        and end[1][3] == "interrupted" and len(running(folder)) == 1,
                        "pin replay, lost reservation or unobserved credit")
                emit("pin", leaf=child, created=proof["created"], old=old, restart_lower_bound=start,
                     final=end, leaf_ms=lifetime, remaining=1, job_error=2,
                     rejected=controls+["outside_same_exe", "owner_alive", "concurrent_claim", "ended_leaf"])


def direct_case(args):
    # Explicit role: this synthetic work designates its root as the game.
    # No enrolled child record or extra Job handle survives the first crash.
    with sandbox(args.fixture, depth=0) as (folder, game, desktop):
        with host(args.host, folder, desktop, "exit") as (initial, _, _):
            wait_for(lambda: sessions(folder))
            pid, token, gate = leaf(folder, game)
            with process_ref(pid, game/"entry.exe") as ref:
                time.sleep(2)
                exit_host(initial, folder, crash=True)
                old = sessions(folder)
                require(old[0][4] == 0 and old[0][3] is None, "missed pre-checkpoint crash")
                root, created, stored = running(folder)[0]
                require((root, created, stored) == (pid, filetimes(ref)[0], token), "root mismatch")
                require(query_error(token) == 2, "Job still reachable")
                proof = dict(pid=root, created=created, token=stored, image=str(game/"entry.exe"),
                             confirmed=True)
                (folder/"target.json").write_text(json.dumps(proof))
                attempts = []
                for i in (1, 2):
                    time.sleep(2)
                    before = time.time_ns() // 1000000
                    previous = sessions(folder)
                    worker = pin_process(args, folder)
                    try:
                        wait_for(lambda: len(sessions(folder)) == i + 1)
                        wait_for(lambda: sessions(folder)[-1][-1] > 0)
                        require(filetimes(ref) == (created, 0), "wrong live root")
                        if i == 1:
                            time.sleep(1.4)
                            worker.kill()
                            worker.wait(timeout=4)
                        else:
                            life = finish_leaf(ref, gate)
                            expect_pin(worker, "target stopped")
                    finally:
                        if worker.poll() is None:
                            worker.kill()
                            worker.wait()
                    result = sessions(folder)
                    require(len(result) == i + 1 and result[:-2] == previous[:-1] and
                            result[-2] == previous[-1][:3] + ("interrupted", previous[-1][4]) and
                            result[-1][0] == worker.pid and result[-1][1] >= before and
                            4000 <= result[-1][4] <= result[-1][2] - result[-1][1] + 150,
                            "rewritten checkpoint or unobserved credit")
                    attempts.append(dict(restart_lower_bound=before, ledger=result))
                require(result[-1][3] == "interrupted" and len(running(folder)) == 1, "release")
                emit("direct", root=pid, created=created, old=old, attempts=attempts,
                     leaf_ms=life, job_error=2, remaining=1)


def job_members(token):
    job = job_query(token)
    if not job:
        raise ct.WinError(ct.get_last_error())
    try:
        # The fixture has at most two simultaneous members. Partial lists are inconclusive.
        class PIDs(ct.Structure):
            _fields_ = [("assigned", ct.c_ulong), ("count", ct.c_ulong), ("ids", ct.c_size_t * 8)]
        data = PIDs()
        if not kernel.QueryInformationJobObject(job, 3, ct.byref(data), ct.sizeof(data), None):
            raise ct.WinError(ct.get_last_error())
        require(data.assigned == data.count <= 8, "incomplete Job snapshot")
        return list(data.ids[:data.count])
    finally:
        kernel.CloseHandle(job)


def actor(game, index):
    path = game/("first.pid" if index == 1 else "second.pid")
    wait_for(lambda: path.exists() and path.stat().st_size)
    return int(path.read_text())


def role_case(args, case):
    target = {"first": 1, "second": 2, "unknown": 0, "observer-first": 2, "whole": None}[case]
    early = case == "observer-first"
    with sandbox(args.host.with_name("relay.exe")) as (folder, game, desktop):
        if case in ("observer-first", "whole"):
            (folder/case).touch()
        name, desk = desktop
        owner, pid = launch(name, [args.host.with_name("pin.exe"), "-test.run=^TestW23Occupancy$"],
                            dict(os.environ, SHIONARI_DATA_DIR=str(folder/"isolated")))
        spans = []
        try:
            first, created, token = wait_for(lambda: running(folder))[0]
            for i in (1, 2):
                p = actor(game, i)
                image = game / "entry.exe"
                with process_ref(p, image) as ref:
                    if i == 1:
                        require((p, filetimes(ref)[0]) == (first, created), "root identity")
                    wait_for(lambda: job_members(token) == [p])
                    wait_for(lambda: windows(desk, p))
                    if target == i:
                        save_target(folder, token, p, ref, image)
                        writer = pin_process(args, folder)
                        wait_for(lambda: sessions(folder))
                    time.sleep(0.7)
                    (game/f"hide{i}").touch()
                    wait_for(lambda: not windows(desk, p))
                    start = time.monotonic()
                    before = credit(folder)
                    time.sleep(5.6)
                    require(not windows(desk, p) and not filetimes(ref)[1], "window gap not observed")
                    gap = round((time.monotonic()-start)*1000)
                    gain = credit(folder) - before
                    require((gain >= 4000 if target in (i, None) else gain == 0), "wrong credit gate")
                    require(job_members(token) == [p] and running(folder), "lost reservation")
                    (game/f"show{i}").touch()
                    wait_for(lambda: windows(desk, p))
                    time.sleep(0.9)
                    (game/f"end{i}").touch()
                    require(kernel.WaitForSingleObject(ref, 4000) == 0, "actor did not exit")
                    t0, t1 = filetimes(ref)
                    if i == 2 and early:
                        (folder/"observe-zero").touch()
                    if target == i:
                        expect_pin(writer, "target stopped")
                    if i == 2 and not early:
                        (folder/"observe-zero").touch()
                    spans.append(dict(pid=p, times=[t0,t1], life_ms=round((t1-t0)/10000),
                                      no_window_ms=gap, checkpoint_gain_ms=gain, credit_ms=credit(folder)))
                    if i == 1:
                        require(len(running(folder)) == 1, "released while successor alive")
            require(win32event.WaitForSingleObject(owner, 6000) == 0 and
                    win32process.GetExitCodeProcess(owner) == 0, "occupancy service or duplicate check")
            result = sessions(folder)
            total = credit(folder)
            require(not running(folder) and len(result) == int(target != 0), "wrong release or duplicates")
            if early:
                require(result[0][3] == "job_empty" and total == gain and
                        spans[-1]["life_ms"] - total >= 1750, "early settlement did not lose the tail")
            elif target is None:
                require(result[0][3] == "job_empty" and total > max(row["life_ms"] for row in spans),
                        "all-Job control did not overcount")
            elif target:
                observed = spans[target-1]["life_ms"]
                require(0 <= observed-total < 1750, f"credit outside target lifetime budget {spans} {result}")
            emit("roles", policy=case, target=target, observations=spans, ledger=result,
                 same_image=True, final_launches=0, duplicate_blocked=True)
        finally:
            for i in (1, 2):
                for action in ("hide", "show", "end"):
                    (game/f"{action}{i}").touch()
            if win32event.WaitForSingleObject(owner, 5000) != 0:
                win32process.TerminateProcess(owner, 91)
            owner.Close()


def relay_gap(args, keep):
    with sandbox(args.host.with_name("relay.exe")) as (folder, game, desktop):
        with host(args.host, folder, desktop, "exit") as (process, _, _):
            pid, created, token = running(folder)[0]
            image = game/"entry.exe"
            with process_ref(pid, image) as first:
                save_target(folder, token, pid, first, image)
                keeper = job_query(token) if keep else None
                try:
                    exit_host(process, folder, crash=True)
                    for action in ("hide1", "show1", "end1"):
                        (game/action).touch()
                    require(kernel.WaitForSingleObject(first, 4000) == 0, "first did not exit")
                    second = actor(game, 2)
                    with process_ref(second, image) as ref:
                        expect_pin(pin_process(args, folder), "reject identity")
                        err = query_error(token)
                        require(err == (0 if keep else 2), "unexpected Job availability")
                        if keep:
                            require(member(keeper, ref) and job_members(token) == [second], "new member not found")
                        require(not filetimes(ref)[1], "second exited")
                        emit("relay-gap", keep=keep, first=[pid, created], second=[second, filetimes(ref)[0]],
                             same_image=True, old_proof_rejected=True, job_error=err, verified_member=bool(keep))
                        for action in ("hide2", "show2", "end2"):
                            (game/action).touch()
                        require(kernel.WaitForSingleObject(ref, 4000) == 0, "second did not exit")
                finally:
                    if keeper:
                        kernel.CloseHandle(keeper)


def main():
    cli = argparse.ArgumentParser()
    cli.add_argument("host", type=Path)
    cli.add_argument("fixture", type=Path)
    cli.add_argument("cases", nargs="+")
    args = cli.parse_args()
    args.host, args.fixture = args.host.resolve(strict=True), args.fixture.resolve(strict=True)
    emit("build", sha256=[hashlib.sha256(f.read_bytes()).hexdigest() for f in (args.host, args.fixture)])
    for case in args.cases:
        if case in ("exit", "background"):
            window_case(args, case == "background")
        elif case in ("lost", "keeper"):
            crash_case(args, case == "keeper")
        elif case == "pin":
            pin_case(args)
        elif case == "direct":
            direct_case(args)
        elif case in ("first", "second", "unknown", "whole", "observer-first"):
            role_case(args, case)
        elif case in ("gap-lost", "gap-held"):
            relay_gap(args, case == "gap-held")
        else:
            raise ValueError(case)


if __name__ == "__main__":
    main()
