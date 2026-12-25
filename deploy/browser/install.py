#!/usr/bin/env python3
"""Install Circle Bridge for one Linux desktop user. The worker never needs desktop access."""
import argparse
import json
import os
from pathlib import Path
import platform
import re
import shlex
import shutil
import stat
import tempfile
import urllib.parse

ORIGIN = 'chrome-extension://jjodpeaohgfhmjdmkfeijagdakdegppi/'


def install(source, grant, home, browser):
    path = home / '.local/share/circle-browser'
    native = home / '.config' / browser / 'NativeMessagingHosts'
    target = native / 'com.circle.bridge.json'
    st = grant.lstat()
    if not stat.S_ISREG(st.st_mode) or st.st_mode & 0o077 or st.st_uid != os.getuid() or st.st_size > 4096:
        raise ValueError('Expected a private grant owned by this user.')
    cfg = json.loads(grant.read_bytes())
    u = urllib.parse.urlsplit(cfg['URL'])
    if (set(cfg) != {'URL', 'Token', 'BrowserOnly'} or cfg['BrowserOnly'] is not True or
            not re.fullmatch('[a-f0-9]{64}', cfg['Token']) or not u.hostname or '@' in u.netloc or
            cfg['URL'] != 'https://' + u.netloc):
        raise ValueError('Expected a browser-only grant.')
    if target.exists() or target.is_symlink() or path.exists() or path.is_symlink():
        raise FileExistsError('An installation exists. Keep it until ready to switch workers.')
    if any(p.is_symlink() for p in (source / 'Bridge').rglob('*')):
        raise ValueError('Unexpected symbolic link')
    native.mkdir(parents=True, mode=0o700, exist_ok=True)
    path.parent.mkdir(parents=True, mode=0o700, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=path.parent) as tmp:
        base = Path(tmp)
        shutil.copytree(source / 'Bridge', base / 'Bridge')
        shutil.copyfile(source / 'relay', base / 'relay')
        (base / 'relay').chmod(0o700)
        with os.fdopen(os.open(base / 'workspace.json', os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), 'w') as f:
            json.dump(cfg, f)
        (base / 'start').write_text('#!/bin/sh\nset -eu\nexport CIRCLE_HOME=' + shlex.quote(str(path)) +
                                  '\ntest -r "$CIRCLE_HOME/workspace.json"\nexec "$CIRCLE_HOME/relay" "$@"\n')
        (base / 'start').chmod(0o700)
        base.rename(path)
    try:
        with target.open('x') as out:
            json.dump(dict(name='com.circle.bridge', description='Circle browser worker', path=str(path / 'start'),
                           type='stdio', allowed_origins=[ORIGIN]), out)
    except Exception:
        shutil.rmtree(path)
        raise
    return path / 'Bridge'


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('grant', type=Path)
    p.add_argument('--browser', choices=['google-chrome', 'chromium'], default='google-chrome')
    args = p.parse_args()
    if platform.system() != 'Linux' or platform.machine() != 'x86_64' or os.getuid() == 0:
        p.error('Run as your Linux x86_64 browser user.')
    os.umask(0o077)
    print('Load unpacked in Extensions, then verify both accounts in Circle.')
    print(install(Path(__file__).resolve().parent, args.grant, Path.home(), args.browser))
