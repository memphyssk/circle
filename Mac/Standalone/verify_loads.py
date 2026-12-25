"""Validate the arm64 binaries against install names and exports from a macOS SDK."""
import os,sys,struct,plistlib,json,zipfile
from pathlib import Path
from collections import defaultdict
import yaml
sys.path.insert(0,str(Path(__file__).parent/'cross'))
import lief

def check(app,sdk,extension=None):
    contents=Path(app)/'Contents'
    plist=plistlib.loads((contents/'Info.plist').read_bytes())
    launcher=contents/'MacOS'/plist['CFBundleExecutable']
    bundle=contents/'Resources'/'Extension'
    metadata=json.loads((bundle/'manifest.json').read_text())
    if metadata['version'] != plist['CFBundleShortVersionString']:
        raise ValueError("Bundled Circle Bridge version does not match the app")
    if not plist['CFBundleVersion'].isdigit() or int(plist['CFBundleVersion']) < 1:
        raise ValueError("Invalid Mac build number")
    assert (bundle/'feed.js').is_file()
    if extension:
        with zipfile.ZipFile(extension) as z:
            prefix='Circle-Bridge-'+metadata['version']+'/'
            if Path(extension).name != prefix[:-1] + '.zip':
                raise ValueError("Extension archive name does not match Circle")
            assert z.testzip() is None
            assert {prefix+f.name for f in bundle.iterdir()}=={n for n in z.namelist() if not n.endswith('/')}
            for f in bundle.iterdir():
                assert z.read(prefix+f.name)==f.read_bytes()
        print('Standalone extension matches bundled extension',metadata['version'])
    objects=[lief.parse(str(f)) for f in [launcher,contents/'Helpers'/'circle',contents/'Helpers'/'relay']]
    libraries={d.name for b in objects for d in b.libraries}
    unloaded=set()
    exported=defaultdict(set)
    includes=defaultdict(set)
    for name in sorted(libraries):
        folder=sdk/name.lstrip('/')
        if '.framework/' in name:
            folder=folder.parents[2]/folder.name
        path=folder.with_suffix('.tbd')
        if name.endswith('.dylib'):path=Path(str(folder)[:-6]+'.tbd')
        if not path.exists():
            unloaded.add(name)
            continue
        docs=list(yaml.load_all(path.read_text().replace('--- !tapi-tbd','---'),Loader=getattr(yaml,'CBaseLoader',yaml.BaseLoader)))
        if docs[0]['install-name']!=name or 'arm64-macos' not in docs[0]['targets']:
            unloaded.add(name)
            continue
        for t in docs:
            if 'arm64-macos' not in t['targets']:continue
            lib=t['install-name']
            for row in t.get('reexported-libraries',[]):
                if 'arm64-macos' in row['targets']:
                    includes[lib].update(row['libraries'])
            for row in t.get('exports',[])+t.get('reexports',[]):
                if 'arm64-macos' not in row['targets']:continue
                for field in ('symbols','weak-symbols','thread-local-symbols'):
                    exported[lib].update(row.get(field,[]))
                exported[lib].update('_OBJC_EHTYPE_$_'+x for x in row.get('objc-eh-types',[]))
                for kind in ('CLASS','METACLASS'):
                    exported[lib].update('_OBJC_'+kind+'_$_'+c for c in row.get('objc-classes',[]))
                exported[lib].update('_OBJC_IVAR_$_'+x for x in row.get('objc-ivars',[]))
    if unloaded:raise ValueError('Bad framework install names: '+', '.join(sorted(unloaded)))
    def reachable(names):
        names=set(names)
        while True:
            current=names.union(*(includes[x] for x in names))
            if current==names:break
            names=current
        return set().union(*(exported[x] for x in names))
    by_lib={name:reachable([name]) for name in libraries}
    for b in objects:
        linked={d.name for d in b.libraries}
        available=reachable(linked)
        unknown=[s.name for s in b.imported_symbols if s.name not in (by_lib[s.library.name] if s.library else available)]
        if unknown:raise ValueError(f'{len(unknown)} imports not declared by the linked SDK libraries {unknown[:10]}')
        print(f'{bytes(b.uuid.uuid).hex()} • {len(linked)} dependencies • {len(list(b.imported_symbols))} imports checked')
    main=objects[0]
    assert '/System/Library/Frameworks/UserNotifications.framework/Versions/A/UserNotifications' in {d.name for d in main.libraries}
    assert set(d.name for d in main.libraries)>={f'/System/Library/Frameworks/{x}.framework/Versions/C/{x}' for x in ['AppKit','Foundation']}
    ivars={s.name:struct.unpack('<I',bytes(main.get_content_from_virtual_address(s.value,4)))[0] for s in main.symbols if s.name.startswith('_OBJC_IVAR_$_')}
    assert ivars['_OBJC_IVAR_$_AgentPipe._child']==ivars['_OBJC_IVAR_$_Circle._window']==8
    print(plist['CFBundleShortVersionString'], 'build',plist['CFBundleVersion'],len(libraries),'unique macOS dependency paths checked')
if __name__=='__main__':
    check(sys.argv[1],Path(os.getenv("SDKROOT","validate/MacOSX14.5.sdk")),sys.argv[2] if len(sys.argv)>2 else None)
