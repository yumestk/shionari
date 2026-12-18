from base import *
archives = P('internal/backup/testdata').resolve()

def extract(r, z):
    with zipfile.ZipFile(z) as f:
        m = json.loads(f.read('manifest.json'))
        for item in m['files']:
            name = item['path']
            data = f.read(name)
            assert item['bytes'] == len(data) and item['sha256'] == hashlib.sha256(data).hexdigest()
            dest = r / 'shionari.sqlite' if name == 'database/shionari.sqlite' else r / name
            assert dest.resolve().is_relative_to(r)
            dest.parent.mkdir(exist_ok=True)
            dest.write_bytes(data)

def snap(r):
    t = table(r)
    assert not sql(r, 'pragma foreign_key_check') and sql(r, 'pragma integrity_check') == [('ok',)]
    names = 'works launch_configs appearance_preferences manual_play_records launches play_sessions play_spans'.split()
    s = {}
    for n in names:
        if n == 'manual_play_records' and version(r) == 7:
            continue
        assert sql(r, "select count(*) from sqlite_master where type='table' and name=?", (t + n,)) == [(1,)]
        s[n] = sql(r, 'select * from ' + t + n + ' order by rowid')
    s['seq'] = sorted(((n.removeprefix(t), v) for n, v in sql(r, 'select name,seq from sqlite_sequence')))
    s['covers'] = sorted(((f.name, hashlib.sha256(f.read_bytes()).hexdigest()) for f in (active(r) / 'covers').glob('*') if f.is_file()))
    return s

def digest(s):
    return hashlib.sha256(json.dumps(s, sort_keys=True).encode()).hexdigest()

def same(old, new):
    for k, rows in old.items():
        if k == 'works':
            assert len(rows) == len(new[k])
            for a, b in zip(rows, new[k]):
                assert a == b[:len(a)] and (not any(b[len(a):])), (k, a, b)
        else:
            assert rows == new[k], (k, rows, new[k])

def openclose(r, b='QA'):
    a = App(r, b).ready()
    try:
        wait(lambda: '首页' in a.ui())
        a.stop()
    finally:
        a.kill()

def upgrade(key):
    r = setup('up')
    extract(r, archives / (key + '.zip'))
    old = snap(r)
    src = version(r)
    openclose(r)
    assert version(r) == 9
    after = snap(r)
    same(old, after)
    z, = (r / '.shionari-rollbacks').glob('*.zip')
    back = setup()
    extract(back, z)
    assert version(back) == src
    same(old, snap(back))
    openclose(back, 'W1')
    assert version(back) == 8
    same(old, snap(back))
    openclose(r)
    assert snap(r) == after
    say('upgrade', src=key, old=digest(old), new=digest(after), rollback_src=src, back_in_W1=digest(snap(back)), works=len(old['works']), covers=len(old['covers']), spans=len(old['play_spans']), seq=old['seq'])

def dialog(a, z):
    h = wait(lambda: next((hw for hw, _ in a.wins() if g.GetClassName(hw) == '#32770'), None))
    time.sleep(0.6)
    edits = []
    g.EnumChildWindows(h, lambda x, _: edits.append(x) if g.GetClassName(x) == 'Edit' and g.IsWindowVisible(x) else None, None)
    assert len(edits) == 1, edits
    g.SendMessage(edits[0], w.WM_SETTEXT, 0, str(z))
    g.PostMessage(h, w.WM_COMMAND, 1, g.GetDlgItem(h, 1))
    wait(lambda: not g.IsWindow(h))
    time.sleep(0.7)

def operate(r, b, button, z, reject=False):
    a = App(r, b).ready()
    try:
        a.ui('设置')
        a.ui('数据管理')
        a.ui(button)
        dialog(a, z)
        state = a.ui()
        if reject:
            assert '关闭提示' in state and '确认完整替换' not in state, state[-480:]
            a.ui('关闭提示')
            a.stop()
        elif button == '从备份恢复':
            assert '确认完整替换' in state, state[-450:]
            a.ui('确认完整替换')
            a.ui('退出应用')
            assert a.ended() == 0
        else:
            assert z.exists() and '已创建' in state, state[-350:]
            a.stop()
    finally:
        a.kill()

def roundtrip(key):
    r = setup('rt')
    old = setup()
    z = archives / (key + '.zip')
    extract(old, z)
    orig = snap(old)
    operate(r, 'QA', '从备份恢复', z)
    openclose(r)
    same(orig, snap(r))
    say('GUI-restore', src=key, version=version(r), equal=True)
    if key != 'v8-lf':
        return
    dst = r.parent / 'new.zip'
    operate(r, 'QA', '创建备份', dst)
    new = setup()
    operate(new, 'QA', '从备份恢复', dst)
    openclose(new)
    same(snap(r), snap(new))
    w1 = setup()
    operate(w1, 'W1', '从备份恢复', dst, True)
    assert version(w1) == 8
    rr = setup()
    extract(rr, z)
    openclose(rr)
    rb, = (rr / '.shionari-rollbacks').glob('*.zip')
    operate(w1, 'W1', '从备份恢复', rb)
    openclose(w1, 'W1')
    same(orig, snap(w1))
    say('v9-GUI', v9_roundtrip=True, W1_rejected_v9=True, W1_recovered_rollback=True)
if __name__ == '__main__':
    for k in sys.argv[2:]:
        assert k in ('v7-lf', 'v8-lf', 'v7-crlf', 'v8-crlf')
        {'roundtrip': roundtrip, 'upgrade': upgrade}[sys.argv[1]](k)
