from recover import *
r = setup('replace')
x = fixture(r)
init(r, [x])
a = App(r).ready()
pid = None
other = None
try:
    a.ui('继续故事')
    wait(lambda: book(r) and book(r)[0][-1] > 0, 20)
    _, pid, c, token, *_ = runs(r)[0]
    ref = getref(pid, c)
    o = origin(ref)
    a.kill()
    assert query_error(token) == 2
    a = App(r).ready()
    a.ui('游戏库')
    time.sleep(1)
    state = a.ui()
    say('still-alive', unlock='解除占位' in state, live=not filetimes(ref)[1], **timing(r, o))
    a.kill()
    release(x, pid)
    wait(lambda: filetimes(ref)[1])
    info = wp.STARTUPINFO()
    info.lpDesktop = a.name
    ph, th, other, _ = wp.CreateProcess(str(x), subprocess.list2cmdline([str(x)]), None, None, False, 0, a.env, str(x.parent), info)
    th.Close()
    a = App(r).ready()
    a.ui('游戏库')
    time.sleep(6)
    state = a.ui()
    say('replaced', unlock='解除占位' in state, live=evt.WaitForSingleObject(ph, 0) != 0, old_life=life(ref), new_instance=other != pid, **timing(r, o))
    assert other != pid and evt.WaitForSingleObject(ph, 0) != 0
    release(x, other)
    quitapp(a)
finally:
    if pid:
        release(x, pid)
    if other:
        release(x, other)
    a.kill()
