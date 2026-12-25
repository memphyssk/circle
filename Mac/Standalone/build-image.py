"""Generate and validate a compressed HFS+ disk image for a completed Circle.app."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import plistlib
import shutil
import stat
import struct
import subprocess
import sys
import tempfile
import uuid
import zlib

TOOLS = Path(__file__).resolve().parent
sys.path.insert(0, str(TOOLS / 'pip'))
from ds_store import DSStore

VOLUME = 'Circle'
APP = 'Circle.app'
MKFS = TOOLS/'tools/sbin/mkfs.hfsplus'
FSCK = TOOLS/'tools/sbin/fsck.hfsplus'
HFS = TOOLS/'hfsplus'
DMG = TOOLS/'dmg'
SEVENZIP = TOOLS/'tools/usr/lib/7zip/7z'


def run(*args, output=None):
    cmd = [str(x) for x in args]
    proc = subprocess.run(cmd, check=False, stdout=subprocess.PIPE if output is None else output,
                          stderr=subprocess.PIPE, env=dict(os.environ, TMPDIR=str(TOOLS), TZ='UTC'))
    if proc.returncode:
        err = ((proc.stdout or b'')[-1000:] + proc.stderr[-1000:]).decode(errors='replace')
        raise RuntimeError(f'{cmd} failed ({proc.returncode})\n{err}')
    return proc.stdout


def layout(path):
    with DSStore.open(str(path), 'w+') as ds:
        ds['.']['vSrn'] = ('long', 1)
        ds['.']['bwsp'] = dict(
            ShowStatusBar=False, ShowTabView=False, ContainerShowSidebar=False,
            PreviewPaneVisibility=False, ShowToolbar=False, ShowSidebar=False,
            ShowPathbar=False, WindowBounds='{{165, 140}, {520, 262}}',
            SidebarWidth=0,
        )
        ds['.']['icvp'] = dict(
            viewOptionsVersion=1, backgroundType=0, backgroundColorRed=1.0,
            backgroundColorGreen=1.0, backgroundColorBlue=1.0,
            gridOffsetX=0.0, gridOffsetY=0.0, gridSpacing=100.0,
            arrangeBy='none', showIconPreview=False, showItemInfo=False,
            labelOnBottom=True, iconSize=108.0, textSize=14.0, scrollPositionX=0.0,
            scrollPositionY=0.0,
        )
        ds['.']['vstl'] = ('type', b'icnv')
        ds[APP]['Iloc'] = (130, 113)
        ds['Applications']['Iloc'] = (390, 113)
    with DSStore.open(str(path), 'r') as ds:
        assert ds[APP]['Iloc'] == (130, 113)
        assert ds['Applications']['Iloc'] == (390, 113)
    path.chmod(0o644)


def mode(path):
    return stat.S_IMODE(path.lstat().st_mode)


def file_hash(p):
    with p.open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()


def inspect_app(path):
    if path.name != APP or not path.is_dir() or path.is_symlink():
        raise ValueError(f'Supply the built {APP} directory')
    info = plistlib.loads((path/'Contents/Info.plist').read_bytes())
    main = path/'Contents/MacOS'/info['CFBundleExecutable']
    if not main.is_file() or mode(main) & 0o111 != 0o111:
        raise ValueError(f'{main} should be the executable')
    files = [path] + sorted(path.rglob('*'))
    collision = set()
    for f in files:
        dest = f.relative_to(path.parent).as_posix()
        if not dest.isascii() or len(dest) > 800 or any(c in dest for c in ':*?\\'):
            raise ValueError(f'Unsupported HFS+ staging path {f}')
        if dest.lower() in collision:
            raise ValueError(f'HFS+ case collision: {f}')
        collision.add(dest.lower())
        if not (f.is_file() or f.is_dir()) or f.is_symlink():
            raise ValueError(f'Unexpected file type, use plain folders and files only: {f}')
        if mode(f) & ~0o777:
            raise ValueError(f'Unexpected special mode bits: {f}')
    return files


def inspect_dmg(image, app, scratch, raw=None, finder_file=None):
    files = inspect_app(app)
    data = image.read_bytes()
    trailer = data[-512:]
    assert struct.unpack_from('>4sII', trailer) == (b'koly', 4, 512)
    offset, length = struct.unpack_from('>QQ', trailer, 216)
    assert offset + length + 512 == len(data)
    blocks = plistlib.loads(data[offset:offset+length])['resource-fork']['blkx']
    assert all(x['Data'].startswith(b'mish') for x in blocks)
    c = lambda s: struct.pack('>I', zlib.crc32(s))
    assert c(data[:offset]) == trailer[88:92], 'Invalid compressed data CRC'
    assert c(b''.join(k['Data'][72:76] for k in blocks)) == trailer[360:364], 'Invalid master CRC'
    sector_count = struct.unpack_from('>Q', trailer, 492)[0]
    assert sum(struct.unpack_from('>Q',k['Data'],16)[0] for k in blocks)==sector_count
    run(SEVENZIP, 't', '-tDmg', image)
    run(SEVENZIP, 't', image)
    extracted = scratch/'extracted.hfs'
    with extracted.open('wb') as hfs:
        run(SEVENZIP, 'x', '-so', '-tDmg', image, '3.hfs', output=hfs)
    if raw is not None:
        assert file_hash(extracted) == file_hash(raw)
    assert c(extracted.read_bytes()) == blocks[3]['Data'][72:76]
    apm = run(SEVENZIP,'x','-so','-tDmg',image,'1.Apple_partition_map')
    part = apm[2*512:3*512]
    assert part[:2] == b'PM' and part[48:80].rstrip(b'\0') == b'Apple_HFS'
    assert struct.unpack_from('>II',part,8)==struct.unpack_from('>QQ',blocks[3]['Data'],8)
    assert struct.unpack_from('>I',part,12)[0]*512 == extracted.stat().st_size
    fsck = run(FSCK, '-fn', extracted).decode()
    assert f'volume {VOLUME} appears to be OK' in fsck, fsck
    print('DMG checksums, Apple partition map and recovered HFS+ filesystem validated.')
    listing = run(SEVENZIP, 'l','-slt',extracted).decode().split('----------\n',1)[1]
    expected_modes = {VOLUME: 'drwxr-xr-x', VOLUME+'/.DS_Store': '-rw-r--r--',
                      VOLUME+'/Applications': 'lrwxrwxrwx'}
    expected_modes.update({VOLUME+'/'+f.relative_to(app.parent).as_posix():stat.filemode(f.stat().st_mode) for f in files})
    actual_modes = {}
    for entry in listing.strip().split('\n\n'):
        if not entry.strip():
            continue
        metadata = {k:v for k,_,v in (line.partition(' = ') for line in entry.splitlines())}
        actual_modes[metadata['Path']] = metadata['Mode']
    if actual_modes != expected_modes:
        raise ValueError(f'File names or modes differ: {list(set(expected_modes.items())^set(actual_modes.items()))[:8]}')
    assert run(SEVENZIP,'x','-so',extracted,VOLUME+'/Applications') == b'/Applications'
    out = scratch/'tree'
    run(SEVENZIP, 'x','-y', '-o'+str(out), extracted, '-x!'+VOLUME+'/Applications')
    if finder_file:
        assert file_hash(out/VOLUME/'.DS_Store') == file_hash(finder_file)
    counted = 0
    for f in files:
        if f.is_file():
            assert file_hash(f) == file_hash(out/VOLUME/f.relative_to(app.parent)), str(f)
            counted += 1
    print(f'7-Zip independently verified {counted} app file hashes, folder and file modes, /Applications symlink and Finder metadata.')


def build(app, destination, verify_only=False):
    files = inspect_app(app)
    version = plistlib.loads((app/'Contents/Info.plist').read_bytes())['CFBundleShortVersionString']
    manifest = json.loads((app/'Contents/Resources/Extension/manifest.json').read_bytes())
    if manifest['version'] != version or destination.name != f'Circle-{version}-arm64.dmg':
        raise ValueError(f'Circle, Bridge and the image name must all use version {version}')
    with tempfile.TemporaryDirectory(prefix='circle_',dir=TOOLS) as temp:
        t = Path(temp)
        if verify_only:
            return inspect_dmg(destination,app,t)
        stage = t/'install'
        stage.mkdir()
        shutil.copytree(app,stage/APP)
        layout(stage/'.DS_Store')
        raw = t/'volume.hfs'
        nbytes = sum(f.stat().st_size for f in files) + len(files)*4096
        with raw.open('wb') as f:
            f.truncate(max(48, (nbytes + (1<<20)-1)//(1<<20)+16) << 20)
        run(MKFS,'-M','755','-U','0','-G','0','-v',VOLUME,raw)
        run(HFS,raw,'addall',stage)
        for f in files:
            if mode(f) != (0o755 if f.is_dir() else 0o644):
                run(HFS,raw,'chmod',f'{mode(f):o}','/'+f.relative_to(app.parent).as_posix())
        run(HFS,raw,'symlink','/Applications','/Applications')
        run(FSCK,'-fn',raw)
        built = t/'Circle.dmg'
        run(DMG,'build',raw,built)
        # libdmg uses predictable rand() values for the segment UUID. Use a unique identifier.
        with built.open('r+b') as f:
            f.seek(-512+64,2)
            f.write(uuid.uuid4().bytes)
        built.chmod(0o644)
        inspect_dmg(built,app,t,raw,stage/'.DS_Store')
        destination.parent.mkdir(exist_ok=True,parents=True)
        built.replace(destination)
        print(destination,destination.stat().st_size,'bytes',file_hash(destination))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('app', type=Path)
    parser.add_argument('destination', type=Path)
    parser.add_argument('--verify-only',action='store_true')
    ns = parser.parse_args()
    build(ns.app.resolve(), ns.destination.resolve(), ns.verify_only)
