from base import *

def run(mode):
    binary = 'normal' if mode.endswith('8') else 'QA'
    case = mode.rstrip('8')
    assert case in 'direct handoff late relay gap early small survivor abort scene scenehelper'.split()
    r = setup(mode)
    x = fixture(r)
    if case in ('scene', 'scenehelper'):
        shutil.copyfile(base / 'scene.exe', x)
        if case == 'scenehelper':
            shutil.copyfile(base / 'fixture.exe', x.parent / 'assistant.exe')
            (x.parent / 'after.txt').touch()
            (x.parent / 'fixture.json').write_text('{"Depth":0,"Seconds":9}')
    elif case != 'direct':
        shutil.copyfile(base / 'roles.exe', x)
        (x.parent / case).touch()
    init(r, [x], binary)
    a = App(r, binary).ready()
    ticks = time.monotonic()
    heldchildren = {}
    try:
        a.ui('继续故事')
        launchrow = wait(lambda: [row for row in runs(r) if row[1] and row[2]], 40)[0]
        _, pid, c, token = launchrow[:4]
        ref = getref(pid, c)
        o = origin(ref)
        prev = None
        while time.monotonic() - ticks < 35:
            states = runs(r)
            ids = job_members(token) if states and (not query_error(token)) else []
            dims = []
            for p in ids:
                if p != pid and p not in heldchildren:
                    hc = HANDLE(kernel.OpenProcess(0x101000, False, p))
                    if hc:
                        heldchildren[p] = hc
                for h, _ in windows(a.d, p):
                    try:
                        dims.append([p == pid, *g.GetClientRect(h)[2:]])
                    except g.error:
                        pass
            st = [len(ids), dims, not bool(filetimes(ref)[1]), timing(r, o)]
            if st != prev:
                say(mode, ms=time.time_ns() // 1000000 - o, members=len(ids), windows=dims, root=st[2], **st[3])
                prev = st
            if case == 'direct' and time.time_ns() // 1000000 - o > 8500:
                release(x, pid)
            if not states:
                break
            time.sleep(0.13)
        assert not runs(r)
        say(mode, root_life=life(ref), exit_code=wp.GetExitCodeProcess(int(ref.value)), children=[[origin(h) - o, life(h)] for h in heldchildren.values() if filetimes(h)[1]], final=timing(r, o))
        for h in heldchildren.values():
            kernel.CloseHandle(h)
        kernel.CloseHandle(ref)
        a.stop()
    finally:
        if a.alive():
            a.kill()
for m in sys.argv[1:]:
    run(m)
