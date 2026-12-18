from history import *

def run(mode):
    r = setup(mode)
    a = App(r).ready()
    try:
        a.ui('设置')
        if mode == 'maintenance':
            a.ui('数据管理')
            a.ui('创建备份')
            h = wait(lambda: next((hw for hw, _ in a.wins() if g.GetClassName(hw) == '#32770'), None))
            a.close()
            time.sleep(1)
            say(mode, alive=a.alive(), visible=bool(g.IsWindowVisible(a.hwnd)), dialog=bool(g.IsWindow(h)))
            g.PostMessage(h, w.WM_COMMAND, 2, g.GetDlgItem(h, 2))
            wait(lambda: not g.IsWindow(h))
            time.sleep(0.7)
            a.stop()
            return
        a.ui('外观')
        if mode == 'edit':
            for item in ['开启', '关闭', '跟随系统', '开启']:
                a.ui('radio-' + item)
            a.stop()
            openclose(r)
        else:
            with closing(sqlite3.connect(path(r))) as db:
                db.execute('begin immediate')
                a.ui('radio-开启')
                a.close()
                time.sleep(10)
                state = a.ui()
                print(state[-520:], file=sys.stderr)
                say(mode, visible=bool(g.IsWindowVisible(a.hwnd)), skip='跳过本次保存并继续' in state)
                a.ui('跳过本次保存并继续')
                if mode == 'save':
                    time.sleep(1)
            time.sleep(0.9)
            say(mode, alive=a.alive())
            if a.alive():
                a.stop()
        say(mode, pref=sql(r, 'select * from v9_appearance_preferences'))
    finally:
        a.kill()
for m in sys.argv[1:]:
    run(m)
