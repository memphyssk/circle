#!/usr/bin/env python3
"""Check Objective-C selectors against objc2 bindings and the macOS SDK.

The binary is authoritative for selector spelling, the local class declarations
supply candidate receiver types, and the generated objc2 methods are the
reference. This cannot prove dynamic receiver types, ABI or OS availability.
"""
from pathlib import Path
from collections import defaultdict
import argparse
import os
import re
import struct
import sys
ROOT = Path(__file__).resolve().parent
sys.path.insert(0,str(ROOT/'cross'))
import lief

# NSObject runtime methods and variadic APIs intentionally omitted by objc2.
SUPPLEMENT = {
    'NSObject': {'+alloc', '+new', '-init', '+class', '-class', '-copy','-mutableCopy',
                 '-dealloc', '-isKindOfClass:', '-isEqual:', '-respondsToSelector:'},
    'NSString': {'+stringWithFormat:'},
}
# Nil-target responder-chain actions are routed dynamically. An unavailable
# target disables the menu item, or sendAction returns NO to the UI.
INDIRECT = {'startDictation:', 'undo:', 'redo:'}
CALLBACK = re.compile(r'^(?:webView(?::|WebContentProcessDidTerminate:)|userContentController:|application[A-Z]|menuWillOpen:|userNotificationCenter:)')
def reference():
    methods = defaultdict(set)
    supers = defaultdict(set)
    classes = set()
    files = sorted((ROOT/'api').glob('objc2-*/src/generated/*.rs'))
    # The NSData getter returns a borrowed pointer and uses a handwritten declaration.
    files.extend((ROOT/'api').glob('objc2-foundation-*/src/data.rs'))
    if not files:
        raise RuntimeError('No generated objc2 bindings found beside audit.py')
    for f in files:
        s = f.read_text()
        # Strip comments and strings of documentation from the search.
        s = re.sub(r'(?m)^\s*//.*$', '', s)
        for group in re.findall(r'extern_class!\((.*?)(?:\n\);)',s,re.S):
            cls = re.search(r'pub struct (\w+)',group)
            if not cls: continue
            cls = cls[1]
            classes.add(cls)
            parent = re.search(r'unsafe\(super\(([^)]*)\)\)',group)
            if parent:
                supers[cls].update(re.findall(r'\b(?:NS|WK|SM|UI|CA)\w+',re.sub(r'<[^<>]*>','',parent[1])))
        for conformer in re.finditer(r'unsafe impl(?:<[^>]*>)?\s+(\w+)\s+for\s+(\w+)',s):
            supers[conformer[2]].add(conformer[1])
        # Each selector belongs to its nearest impl or protocol declaration.
        rx = r'(?m)^(?:impl(?:<[^>]*>)?\s+(\w+)|\s*pub unsafe trait (\w+))|#\[unsafe\(method\(([^)]*)\)\)\]'
        owner = None
        for match in re.finditer(rx,s):
            if not match[3]:
                owner=match[1] or match[2]
                continue
            key = re.sub(r'\s+','',match[3])
            # objc2 marks the final NSError out argument with an underscore.
            if key.endswith(':_'): key=key[:-1]
            args=re.search(r'\bfn \w+\(\s*([^,)]+)?',s[match.end():match.end()+1200])
            first=(args[1] or '') if args else ''
            sign='-' if 'self' in first or 'Allocated<' in first else '+'
            methods[owner or f.stem].add(sign+key)
    # These frameworks aren't in our objc2 snapshot. Check their actual SDK
    # declarations (including delegate callbacks), without exempting selectors.
    sdk = Path(os.getenv('SDKROOT', ROOT/'validate/MacOSX14.5.sdk'))
    frameworks = ('UserNotifications','AVFAudio','AVFoundation','Speech')
    headers = (sdk/'System/Library/Frameworks'/f'{fw}.framework'/'Headers' for fw in frameworks)
    for header in (path for folder in headers for path in folder.glob('*.h')):
        source = re.sub(r'//[^\n]*|/\*.*?\*/', '', header.read_text(), flags=re.S)
        for kind, owner, body in re.findall(r'@(interface|protocol)\s+((?:UN|AV|SF)\w+)\b(?!\s*;)(.*?)@end',source,re.S):
            if kind=='interface': classes.add(owner)
            for decl in re.findall(r'(?m)^\s*([-+]\s*\([^)]*\)\s*[^;{]+);',body):
                methods[owner].add(decl[0]+selector(decl))
            for attrs, key in re.findall(r'@property\s*\(([^)]*)\)[^;]*?\b(\w+)\s*(?:API_\w+\([^;]*\))?\s*;',body):
                getter = re.search(r'getter\s*=\s*(\w+)', attrs)
                methods[owner].add('-'+(getter[1] if getter else key))
                if 'readonly' not in attrs:
                    methods[owner].add('-set'+key[0].upper()+key[1:]+':')
    classes.add('NSObject')
    return methods, supers, classes

def selector(signature):
    signature=re.sub(r'^\s*[-+]\s*\([^)]*\)\s*','',signature)
    args = re.findall(r'\b(\w+)\s*:(?!:)',signature)
    if args: return ''.join(k+':' for k in args)
    name = re.match(r'\w+',signature)
    return name[0] if name else ''

def declared():
    owners=defaultdict(set)
    app=set()
    for f in (*ROOT.glob('*.m'),*ROOT.glob('*.h')):
        code=re.sub(r'//[^\n]*|/\*.*?\*/','',f.read_text(),flags=re.S)
        for block in re.finditer(r'@(interface|implementation|protocol)\s+(\w+)\b(.*?)@end',code,re.S):
            kind,cls,body=block.groups()
            system=cls.startswith(('NS','WK','SM'))
            for decl in re.findall(r'(?m)^\s*([-+]\s*\([^)]*\)\s*[^;{]+)[;{]',body):
                name=selector(decl)
                if system:
                    owners[name].add((cls,decl[0]))
                elif kind=='implementation': app.add(name)
            for attrs, fields in re.findall(r'@property\s*(?:\(([^)]*)\))?([^;]*);',body):
                for part in fields.split(','):
                    # Includes direct, block, class, custom and mutable properties.
                    match = re.search(r'\(\s*\^\s*(\w+)\s*\)',part) or re.search(r'(\w+)\s*$',part)
                    if not match: continue
                    key=match[1]
                    get=re.search(r'getter\s*=\s*(\w+)',attrs)
                    set_=re.search(r'setter\s*=\s*(\w+:)',attrs)
                    names=[get[1] if get else key]
                    if 'readonly' not in attrs:
                        names.append(set_[1] if set_ else 'set'+key[0].upper()+key[1:]+':')
                    for name in names:
                        if system:
                            owners[name].add((cls,'+' if 'class' in attrs else '-'))
                        else: app.add(name)
    return owners,app

def binary_selectors(b):
    section=b.get_section('__objc_methname')
    if not section: raise RuntimeError('Missing __objc_methname')
    data=bytes(section.content)
    all_names=set(v.decode('utf-8') for v in data.split(b'\0') if re.fullmatch(rb'[A-Za-z]\w*(?::\w+)*:?',v))
    refs=b.get_section('__objc_selrefs')
    selected=set()
    if refs:
        base=section.virtual_address
        def add(addr):
            if base <= addr < base+len(data):
                selected.add(data[addr-base:].split(b'\0',1)[0].decode('utf-8'))
        for rel in refs.relocations:
            if rel.has_symbol: add(rel.symbol.value)
        for (addr,) in struct.iter_unpack('<Q',bytes(refs.content)):
            add(addr)
            # DYLD_CHAINED_PTR_64 / DYLD_CHAINED_PTR_64_OFFSET words.
            add(addr & ((1<<36)-1))
            add(b.imagebase+(addr & ((1<<36)-1)))
    local=set()
    for sym in b.symbols:
        method=re.fullmatch(r'[-+]\[\S+ ([^\]]+)\]',sym.name)
        if method: local.add(method[1])
    classes={sym.name.split('$_')[-1] for sym in b.symbols if sym.name.startswith('_OBJC_CLASS_$_') and not sym.value}
    # Header-based builds embed full protocol descriptions, including methods
    # never called or implemented. Check message targets and local callbacks.
    local.discard(".cxx_destruct")  # ARC-generated destructor
    if not selected or not local or not (selected | local) <= all_names:
        print("unexpected selector names", (selected | local) - all_names)
        raise RuntimeError("Cannot determine concrete Objective-C selectors")
    return selected | local, selected, local, classes

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary',type=Path)
    parser.add_argument('-v','--verbose',action='store_true')
    parser.add_argument('--all-declarations',action='store_true',help='Also inspect local framework declarations not found in the selected binary.')
    args=parser.parse_args()
    methods,supers,known=reference()
    declarations,custom=declared()
    fat=lief.MachO.parse(str(args.binary))
    if not fat: raise RuntimeError('Not a Mach-O file')
    status=0
    for b in fat:
        names,selected,local,classes=binary_selectors(b)
        custom=custom|local
        if args.all_declarations: names.update(declarations)
        print(f'{args.binary.name} • {b.header.cpu_type.name} • {len(names)} method names, {len(selected)} distinct selector refs, {len(classes)} imported Objective-C classes')
        errors=[]
        supplements=set()
        found=set()
        internal=set()
        indirect=set()
        for cls in classes-known:
            if cls=='AgentPipe' and b.header.file_type.name=='OBJECT': continue
            errors.append(f'Class missing from generated declarations: {cls}')
        for name in sorted(names):
            candidates=declarations.get(name,set())
            if name in custom and not CALLBACK.match(name) and not candidates:
                internal.add(name)
                continue
            if candidates:
                for cls,kind in sorted(candidates):
                    possible={cls,'NSObject'}|supers.get(cls,set())
                    target=kind+name
                    confirmed=[r for r in possible if target in methods.get(r,set())]
                    external=[r for r in possible if target in SUPPLEMENT.get(r,set())]
                    if confirmed:
                        found.add(name)
                        if args.verbose: print(f'  {kind}[{cls} {name}] -> {", ".join(sorted(confirmed))}')
                    elif external:
                        supplements.add(name)
                    else:
                        other=[r for r,m in methods.items() if target in m]
                        errors.append(f'No declaration for {kind}[{cls} {name}]' + (' (also found on '+', '.join(other[:5])+')' if other else ''))
            else:
                hit=[r for r,m in methods.items() if '-'+name in m or '+'+name in m]
                if hit:
                    found.add(name)
                    if args.verbose: print(f'  {name} -> {", ".join(sorted(hit)[:5])}')
                elif any('+'+name in v or '-'+name in v for v in SUPPLEMENT.values()):
                    supplements.add(name)
                elif name in INDIRECT:
                    indirect.add(name)
                else:
                    errors.append(f'Unresolved selector: {name}')
        print(f'{len(found)} objc2/SDK matches, {len(internal)} local, {len(supplements)} runtime/variadic exceptions ({", ".join(sorted(supplements))})')
        if indirect:
            print('  Verify on Mac — dynamic responder actions:',', '.join(sorted(indirect)))
        if args.verbose: print('  local:' ,', '.join(sorted(internal)))
        for error in sorted(errors): print('  CHECK:',error)
        if errors: status=1
    return status
if __name__ == '__main__': raise SystemExit(main())
