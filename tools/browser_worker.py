#!/usr/bin/env python3
"""Build a credential-free Linux worker or issue a separate browser-only grant."""
import argparse
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import urllib.parse

ROOT = Path(__file__).resolve().parents[1]


def issue(source, destination):
    st = source.lstat()
    if not stat.S_ISREG(st.st_mode) or st.st_mode & 0o077 or st.st_size > 4096 or st.st_uid != os.getuid():
        raise ValueError("Expected the owner's private desktop configuration.")
    cfg = json.loads(source.read_bytes())
    u = urllib.parse.urlsplit(cfg['URL'])
    if (u.scheme != 'https' or not u.hostname or '@' in u.netloc or cfg['URL'] != 'https://' + u.netloc or
            cfg.get('BrowserOnly') or not re.fullmatch('[a-f0-9]{64}', cfg['Token'])):
        raise ValueError('Invalid desktop configuration.')
    token = hmac.new(cfg['Token'].encode(), b'Circle/independent-browser/v1', hashlib.sha256).hexdigest()
    if destination.resolve().is_relative_to(ROOT):
        raise ValueError('Store this grant outside the project.')
    with os.fdopen(os.open(destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), 'w') as f:
        json.dump({'URL': cfg['URL'], 'BrowserOnly': True, 'Token': token}, f)


def build(dest):
    dest.mkdir(mode=0o700, parents=True, exist_ok=False)
    subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-ldflags=-s -w',
                    '-o', str(dest.resolve() / 'relay'), './cmd/relay'], cwd=ROOT, check=True,
                   env=dict(os.environ, GOOS='linux', GOARCH='amd64', CGO_ENABLED='0'))
    bridge = ROOT / 'Extension'
    if any(p.is_symlink() for p in bridge.rglob('*')):
        raise ValueError('Unexpected symbolic link')
    shutil.copytree(bridge, dest / 'Bridge')
    shutil.copyfile(ROOT / 'deploy/browser/install.py', dest / 'install.py')


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    group = p.add_mutually_exclusive_group(required=True)
    group.add_argument('--build', type=Path, help='New directory for relay, Bridge and installer')
    group.add_argument('--issue', type=Path, help='New private file for the worker host only')
    args = p.parse_args()
    if args.build:
        build(args.build)
    else:
        directory = Path(os.environ.get('CIRCLE_HOME', Path.home() / 'Library/Application Support/Circle'))
        issue(directory / 'workspace.json', args.issue)
