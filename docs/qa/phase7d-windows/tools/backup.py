from history import *
for k in ['v7-lf', 'v7-crlf', 'v8-lf', 'v8-crlf']:
    for b in ['normal', 'QA']:
        r = setup('backup')
        z = archives / (k + '.zip')
        extract(r, z)
        old = snap(r)
        dst = r.parent / 'export.zip'
        operate(r, b, '创建备份', dst)
        same(old, snap(r))
        copy = setup()
        extract(copy, dst)
        same(snap(r), snap(copy))
        assert version(copy) == version(r)
        say('export', src=k, exe=b, version=version(copy), digest=digest(snap(copy)))
