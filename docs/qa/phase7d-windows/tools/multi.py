from recover import *
r = setup('multi')
xs = [fixture(r, n) for n in (1, 2, 3)]
init(r, xs)
a = App(r).ready()
refs = {}

def start(i):
    a.ui('启动游戏 QA' + str(i))
    row = wait(lambda: [v for v in runs(r) if v[0] == i and v[1]], 15)[0]
    refs[i] = (row[1], getref(row[1], row[2]))

def alive():
    return [i for i, (_, ref) in refs.items() if not filetimes(ref)[1]]
try:
    a.ui('游戏库')
    start(1)
    start(2)
    wait(lambda: len(book(r)) == 2 and min((v[-1] for v in book(r))) > 0, 20)
    o = origin(refs[1][1])
    say('two', live=alive(), **timing(r, o))
    quitapp(a)
    end = book(r)
    say('quit', live=alive(), **timing(r, o))
    a = App(r).ready()
    a.ui('游戏库')
    start(3)
    wait(lambda: len(book(r)) == 3 and book(r)[-1][-1] > 0, 20)
    say('third', live=alive(), **timing(r, o))
    assert end == book(r)[:2] and alive() == [1, 2, 3]
    for i, (pid, _) in refs.items():
        release(xs[i - 1], pid)
    time.sleep(2)
    say('end', live=alive(), **timing(r, o))
    if runs(r):
        quitapp(a)
    else:
        a.stop()
finally:
    for i, (pid, _) in refs.items():
        release(xs[i - 1], pid)
    a.kill()
