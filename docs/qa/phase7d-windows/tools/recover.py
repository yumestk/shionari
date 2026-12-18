from base import *

def quitapp(a):
    a.ui('设置')
    a.ui('退出并停止本库当前计时')
    assert a.ended() == 0

def run(mode):
    r = setup(mode)
    x = fixture(r)
    init(r, [x])
    a = App(r).ready()
    keeper = None
    pid = None
    try:
        a.ui('继续故事')
        wait(lambda: book(r) and book(r)[0][-1] > 0, 20)
        _, pid, c, token, *_ = runs(r)[0]
        ref = getref(pid, c)
        o = origin(ref)
        if mode != 'lost':
            keeper = job_query(token)
            assert keeper
        for i in range(2 if mode == 'hold' else 1):
            a.kill()
            assert not filetimes(ref)[1]
            say(mode, point='killed', job_error=query_error(token), **timing(r, o))
            if mode == 'mismatch':
                with closing(sqlite3.connect(path(r))) as db, db:
                    db.execute('update v9_launches set target_created=target_created+1')
            time.sleep(2.3)
            start = time.time_ns() // 1000000 - o
            a = App(r).ready()
            wait(lambda: '首页' in a.ui())
            time.sleep(6.6)
            assert not filetimes(ref)[1]
            say(mode, point='reopened', restart=start, **timing(r, o))
            if mode != 'hold':
                print(a.ui()[-300:], file=sys.stderr)
        release(x, pid)
        wait(lambda: filetimes(ref)[1])
        time.sleep(1.7)
        say(mode, point='game-ended', life=life(ref), **timing(r, o))
        if runs(r):
            quitapp(a)
        else:
            a.stop()
        kernel.CloseHandle(ref)
    finally:
        if pid:
            release(x, pid)
        if keeper:
            kernel.CloseHandle(keeper)
        a.kill()
if __name__ == '__main__':
    for m in sys.argv[1:]:
        run(m)
