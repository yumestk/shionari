import os, sys, time, shutil, sqlite3, hashlib, json, uuid, ctypes as ct, tempfile, subprocess, zipfile
from contextlib import closing, contextmanager
from pathlib import Path as P
import win32gui as g, win32api as api, win32event as evt, win32process as wp, win32service as svc, win32con as w, psutil
base = P(__file__).resolve().parent
if not __debug__ or not (base / 'QA.exe').is_file() or any(((p / '.git').exists() for p in (base, *base.parents))):
    raise RuntimeError('Use an external scratch folder with the QA executable and enabled assertions')
prev = P(os.environ['P7PREV'])
sys.path.insert(0, str(prev / 'docs/qa/windows-release-1217'))
from native import launch, kernel, HANDLE, filetimes, wait_for as wait
sys.path.insert(0, str(prev / 'spikes/windows-lifecycle'))
from lab import windows, job_members, member, job_query, query_error

def say(kind, **data):
    print(json.dumps(dict(event=kind, **data), ensure_ascii=False), flush=True)

def setup(label='qa'):
    assert label.isalnum()
    f = P(tempfile.mkdtemp(dir=base, prefix=label))
    root = f / 'library'
    root.mkdir()
    (root / '.shionari-phase7-qa').write_text('synthetic', encoding='ascii')
    return root

def active(r):
    p = r / '.shionari-active'
    return r / '.shionari-libraries' / p.read_text().strip() if p.exists() else r

def path(r):
    return active(r) / 'shionari.sqlite'

def sql(r, q, args=()):
    with closing(sqlite3.connect(path(r).as_uri() + '?mode=ro', uri=True, timeout=1)) as db:
        return db.execute(q, args).fetchall()

def version(r):
    return sql(r, 'pragma user_version')[0][0]

def table(r):
    return 'v9_' if version(r) == 9 else ''

def seed(r, exes):
    t = table(r)
    with closing(sqlite3.connect(path(r))) as db, db:
        for n, x in enumerate(exes, 1):
            db.execute('insert into ' + t + 'works(id,title,created_at_utc_ms) values(?,?,?)', (n, 'QA' + str(n), 1700000000000 + n))
            db.execute('insert into ' + t + 'launch_configs values(?,?)', (n, str(x)))

def book(r):
    t = table(r)
    return sql(r, f'select s.work_id,s.started_at_utc_ms,s.last_confirmed_at_utc_ms,s.end_reason,coalesce(sum(p.credited_ms),0)\n    from {t}play_sessions s left join {t}play_spans p on s.id=p.session_id group by s.id order by s.started_at_utc_ms')

def runs(r):
    t = table(r)
    return sql(r, 'select work_id,root_pid,root_created,token' + (',stopped,epoch,floor_ms,target_pid,target_created' if t else '') + ' from ' + t + 'launches order by work_id')

def timing(r, origin):
    return dict(ledger=[[i, a - origin, b - origin, c, d] for i, a, b, c, d in book(r)], launches=[[a, *x[3:6], x[6] == x[0] and x[7] == x[1]] if len(x) > 3 else [a] for a, *x in runs(r)])

def origin(ref):
    return filetimes(ref)[0] // 10000 - 11644473600000

def getref(pid, created):
    ref = HANDLE(kernel.OpenProcess(1052672, False, pid))
    assert ref and filetimes(ref) == (created, 0)
    return ref

def life(ref):
    a, b = filetimes(ref)
    assert b > a
    return round((b - a) / 10000)

def fixture(r, num=1, depth=0):
    folder = r.parent / ('合成 作品' + str(num))
    folder.mkdir()
    exe = folder / 'game.exe'
    shutil.copyfile(base / 'fixture.exe', exe)
    (folder / 'fixture.json').write_text(json.dumps(dict(Depth=depth, Seconds=180, VisibleWindow=not depth)))
    return exe

def release(exe, pid):
    (exe.parent / ('release-' + str(pid))).touch()

class App:

    def __init__(self, r, binary='QA', visible=False, profile=None):
        self.r = r
        self.p = P(tempfile.mkdtemp(dir=r.parent, prefix='profile'))
        self.name = 'Default' if visible else 'QA' + uuid.uuid4().hex
        self.d = svc.OpenDesktop(self.name, 0, False, 65) if visible else svc.CreateDesktop(self.name, 0, w.GENERIC_ALL, None)
        self.env = dict(os.environ, APPDATA=str(self.p), SHIONARI_DATA_DIR=str(r), WEBVIEW2_USER_DATA_FOLDER=str(self.p / 'web'))
        if profile:
            self.env.update(profile)
        self.exe = base / (binary + '.exe')
        self.h, self.pid = launch(self.name, [self.exe], self.env)

    def alive(self):
        return evt.WaitForSingleObject(self.h, 0) != 0

    def wins(self):
        return windows(self.d, self.pid)

    def window(self):
        if not self.alive():
            raise RuntimeError(('exited', wp.GetExitCodeProcess(self.h)))
        return next((h for h, title in self.wins() if 'Shionari' in title), None)

    def ready(self):
        self.hwnd = wait(self.window, 18)
        return self

    def ui(self, *args, allow=False):
        tmp = self.p / 'list.txt'
        hand, _ = launch(self.name, [base / 'uia.exe', str(self.hwnd), tmp, *map(str, args)], self.env)
        assert evt.WaitForSingleObject(hand, 18000) == 0
        code = wp.GetExitCodeProcess(hand)
        hand.Close()
        data = tmp.read_text(encoding='utf-8-sig') if tmp.exists() else ''
        if code and (not allow):
            raise ValueError((code, args, data[:400]))
        return data

    def close(self):
        if self.alive():
            g.PostMessage(self.hwnd, w.WM_CLOSE, 0, 0)

    def ended(self, timeout=12):
        assert evt.WaitForSingleObject(self.h, int(timeout * 1000)) == 0, 'manager still alive'
        return wp.GetExitCodeProcess(self.h)

    def stop(self):
        self.close()
        assert self.ended() == 0

    def kill(self):
        if self.alive():
            wp.TerminateProcess(self.h, 99)
            assert self.ended() == 99

    def again(self):
        a, pid = launch(self.name, [self.exe], self.env)
        assert evt.WaitForSingleObject(a, 13000) == 0
        return wp.GetExitCodeProcess(a)

def init(r, exes, binary='QA'):
    a = App(r, binary).ready()
    try:
        wait(lambda: '首页' in a.ui())
        a.stop()
    finally:
        a.kill()
    seed(r, exes)
