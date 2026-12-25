"""Offline byte-level verification of Circle's arm64 ad hoc resource and Mach-O seals.

This is NOT a Gatekeeper, certificate, or macOS platform compatibility check.
"""
from pathlib import Path
import hashlib, plistlib, stat, struct, sys

def require(cond, label):
    if not cond:
        raise ValueError(label)

def sha(b):
    return hashlib.sha256(b).digest()

def verify_binary(p, identifier, info=None, resources=None):
    f = p.read_bytes()
    require(p.stat().st_mode & 0o111 == 0o111, f"Missing executable mode: {p}")
    magic,cpu,subcpu,mtype,count,nb,flags,rsv = struct.unpack_from('<8I',f)
    require((magic,cpu,mtype) == (0xfeedfacf,0x100000c,2) and subcpu & 0xff == 0, f"Not arm64 Mach-O executable: {p}")
    require(flags & 0x200000, f"Not a position-independent executable: {p}")
    offset=32
    cmds=[]
    segments={}
    deployment=None
    for _ in range(count):
        code,n = struct.unpack_from('<2I',f,offset)
        require(n>=8 and n%8==0 and offset+n<=32+nb, f"Invalid load command: {p}")
        if code==0x19:
            name,addr,vsz,fo,fs,maxprot,prot=struct.unpack_from('<16s4QII',f,offset+8)
            segments[name.rstrip(b'\0')]=(fo,fs,prot)
            require(fs <= vsz and fo + fs <= len(f), f"Invalid segment length: {p} {name}")
        elif code==0x1d:
            cmds.append(struct.unpack_from('<II',f,offset+8))
        elif code==0x32:
            platform, minimum, sdk, ntools=struct.unpack_from('<4I',f,offset+8)
            require(platform==1 and minimum<=14<<16, f"Unexpected deployment target: {p}")
            deployment = minimum
        elif code==0x24:
            deployment = struct.unpack_from('<I',f,offset+8)[0]
        offset+=n
    require(offset == 32+nb and len(cmds)==1, f"Missing or duplicate LC_CODE_SIGNATURE: {p}")
    require(deployment and deployment<=14<<16,f"Missing or wrong deployment version: {p}")
    start,n=cmds[0]
    fo,fs,prot=segments[b'__LINKEDIT']
    require(fo <= start and fo+fs == start+n == len(f),f"Signature extent inconsistent with file: {p}")
    sig=f[start:]
    magic,nblob,k=struct.unpack_from('>3I',sig)
    require(magic==0xfade0cc0 and nblob<=len(sig) and not any(sig[nblob:]),f"Bad SuperBlob length or padding: {p}")
    byslot={}
    for i in range(k):
        role,at=struct.unpack_from('>2I',sig,12+8*i)
        magic,size=struct.unpack_from('>2I',sig,at)
        require(role not in byslot and size >=8 and 12+8*k<=at and at+size<=nblob,f"Invalid SuperBlob entry: {p}")
        byslot[role]=sig[at:at+size]
    slots={0,2,65536}
    if info is not None:
        slots.update((5,7))
    require(set(byslot)==slots,f"Unexpected signing slots: {p}")
    if info is not None:
        mic='com.apple.security.device.audio-input'
        require(byslot[5][:4]==bytes.fromhex("fade7171") and plistlib.loads(byslot[5][8:])=={mic:True}, f"Invalid audio input entitlement: {p}")
        # One DER entitlement, with the key as a UTF8String and Boolean true.
        der=bytes.fromhex("7031020101b02c302a0c25")+mic.encode()+bytes.fromhex("0101ff")
        require(byslot[7]==struct.pack(">II",0xfade7172,len(der)+8)+der, f"Invalid DER entitlement: {p}")
        require(all(plistlib.loads(info).get(k) for k in ("NSMicrophoneUsageDescription","NSSpeechRecognitionUsageDescription")), "Missing speech privacy descriptions")
    require(byslot[65536]==struct.pack('>II',0xfade0b01,8),f"Unexpected CMS in ad hoc signature: {p}")
    require(byslot[2]==struct.pack('>III',0xfade0c01,12,0),f"Invalid requirement set: {p}")
    cd=byslot[0]
    magic,n,version,flags,h,ids,extra,pages,limit,dsize,dtype,platform,bits=struct.unpack_from('>9I4B',cd)
    require(magic==0xfade0c02 and version>=0x20500 and flags==0x10002, f"Expected hardened runtime and ad hoc signature: {p}")
    require((dsize,dtype)==(32,2) and bits in (12,14),f"Invalid digest type or page size: {p}")
    require(cd[ids:].split(b'\0',1)[0].decode()==identifier,f"Wrong identifier: {p}")
    require(limit==start and pages == ((start+(1<<bits)-1)>>bits),f"Code limit inconsistent: {p}")
    require(h+pages*dsize==len(cd) and h>=extra*dsize+ids+1+len(identifier),f"CodeDirectory length inconsistent: {p}")
    exe_start,exe_end,exe_flags,runtime=struct.unpack_from('>3QI',cd,64)
    t0,tn,tprot=segments[b'__TEXT']
    require((t0,tn)==(exe_start,exe_end) and (tprot & 4) and exe_flags&1 and runtime>0,f"Invalid executable segment seal: {p}")
    expected_extra={1:info, 2:byslot[2], 3:resources}
    if info is not None:
        expected_extra.update({4:None,5:byslot[5],6:None,7:byslot[7]})
    require(extra == (7 if resources is not None else 2),f"Missing special slot: {p}")
    for idx in range(1,extra+1):
        content=expected_extra[idx]
        expected=sha(content) if content is not None else bytes(dsize)
        require(cd[h-idx*dsize:h-(idx-1)*dsize]==expected,f"Invalid special slot {idx}: {p}")
    for idx in range(pages):
        a,b=idx<<bits, min((idx+1)<<bits,start)
        require(sha(f[a:b])==cd[h+idx*dsize:h+(idx+1)*dsize],f"Page digest mismatch {idx}: {p}")
    cdhash=sha(cd)[:20]
    print(f"Verified {identifier} arm64 macOS {deployment>>16}.{(deployment>>8)&255}, {pages} pages, {extra} special slots, CDHash {cdhash.hex()}")
    return cdhash

def verify(app):
    app=Path(app)
    require(not any(f.is_symlink() for f in app.rglob('*')), "Unexpected symlink in Circle.app")
    contents=app/'Contents'
    info=(contents/'Info.plist').read_bytes()
    metadata=plistlib.loads(info)
    bundleid=metadata['CFBundleIdentifier']
    require(bundleid=='com.circle.desktop' and metadata['CFBundleExecutable']=='Circle','Unexpected bundle identifier or executable')
    raw=(contents/'_CodeSignature'/'CodeResources').read_bytes()
    seals=plistlib.loads(raw)
    all_files={f.relative_to(contents).as_posix() for f in contents.rglob('*') if f.is_file()}
    expected={f for f in all_files if f.startswith('Resources/')}
    helpers={'Helpers/circle':bundleid+'.agent','Helpers/relay':bundleid+'.relay'}
    require(expected and set(seals['files2'])==expected|set(helpers) and set(seals['files'])==expected,'Unexpected file or seal missing')
    require(all_files==set(seals['files2'])|{'_CodeSignature/CodeResources','Info.plist','MacOS/Circle'},'Unexpected unsealed file')
    verify_binary(contents/'MacOS'/'Circle',bundleid,info,raw)
    for k,i in helpers.items():
        h=verify_binary(contents/k,i)
        seal=seals['files2'][k]
        require(seal['cdhash']==h and seal['requirement']==f'cdhash H"{h.hex()}"',f'Nested helper seal mismatch: {k}')
    for k in sorted(expected):
        content=(contents/k).read_bytes()
        require(seals['files'][k]==hashlib.sha1(content).digest(),f'Legacy resource seal mismatch: {k}')
        require(seals['files2'][k]['hash2']==sha(content),f'SHA-256 seal mismatch: {k}')
    print(f'Verified Info.plist, resource envelope, 2 helper CDHashes and {len(expected)} resources. Ad hoc only. No Apple trust evaluation.')
if __name__=='__main__':
    verify(sys.argv[1])
