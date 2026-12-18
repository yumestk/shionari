from history import *
import win32file as wf

def attempt(r, mode):
    a = App(r)
    try:
        time.sleep(1)
        if a.alive():
            time.sleep(5.2)
        if a.alive():
            print(mode, a.wins(), file=sys.stderr)
            if a.window():
                print(a.ready().ui()[:350], file=sys.stderr)
        return a.ended() if not a.alive() else 'UI'
    finally:
        a.kill()

def run(mode):
    r = setup(mode)
    if mode == 'marker':
        (r / '.shionari-phase7-qa').unlink()
        say(mode, exit=attempt(r, mode), db=path(r).exists())
        return
    extract(r, archives / 'v8-lf.zip')
    before = snap(r)
    if mode == 'writer':
        a = App(r, 'W1').ready()
        wait(lambda: '首页' in a.ui())
    if mode == 'hard':
        os.link(path(r), r.parent / 'alias')
    if mode == 'zip':
        (r / '.shionari-rollbacks').touch()
    if mode == 'share':
        h = wf.CreateFile(str(path(r)), w.GENERIC_READ, 0, None, w.OPEN_EXISTING, 0, None)
    if mode == 'busy':
        db = sqlite3.connect(path(r))
        q = 'update works set title=title where id=1'
        assert db.execute(q).rowcount == 1
    code = attempt(r, mode)
    if mode == 'busy':
        db.commit()
    if mode == 'share':
        h.Close()
    if mode == 'writer':
        a.stop()
    say(mode, exit=code, version=version(r), intact=snap(r) == before, rollbacks=len(list((r / '.shionari-rollbacks').glob('*.zip'))))
    if mode == 'busy':
        openclose(r)
        try:
            db.execute(q)
            db.commit()
            raise AssertionError('old write')
        except sqlite3.OperationalError as e:
            say('stale', error=str(e), version=version(r))
        db.close()
        same(before, snap(r))
for m in sys.argv[1:]:
    run(m)
