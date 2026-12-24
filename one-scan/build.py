"""Build both Android ARM64 executables using the NDK, Go and the enclosed source.
Usage: python build.py --llvm path/to/ndk/toolchains/llvm/prebuilt/windows-x86_64 --out DIR
"""
from pathlib import Path
import argparse, os, zipfile, hashlib, json, subprocess, struct
base=Path(__file__).resolve().parent
parser=argparse.ArgumentParser()
parser.add_argument('--llvm',type=Path,required=True)
parser.add_argument('--out',type=Path,required=True)
parser.add_argument('--tg',type=Path,required=True)
opts=parser.parse_args()
out=opts.out.resolve()
out.mkdir(exist_ok=True,parents=True)
binpath=opts.llvm.resolve()/'bin'
sysroot=opts.llvm.resolve()/'sysroot'
def tool(name):
    return str(binpath/(name+('.exe' if os.name=='nt' else '')))
def zip_bytes(path,entries):
    with zipfile.ZipFile(path,'w',zipfile.ZIP_DEFLATED) as z:
        for key,b in entries:
            item=zipfile.ZipInfo(key,(2026,12,22,0,0,0))
            item.external_attr=0o100644<<16
            item.compress_type=zipfile.ZIP_DEFLATED
            z.writestr(item,b)
    with zipfile.ZipFile(path) as z:assert z.testzip() is None
files=['console/video.c','NOTICE','LICENSE','README.md','build.py','network/LICENSE','goggles/go.mod','goggles/mod.json']
for pat in ['goggles/*.go','goggles/site/*.html','goggles/site/*.css','goggles/site/*.js','network/include/*.h','network/gen/*.h','network/src/*.c','network/src/*.h']:
    files.extend(p.relative_to(base).as_posix() for p in sorted(base.glob(pat)))
zip_bytes(base/'goggles/site/source.zip',[(name,(base/name).read_bytes()) for name in files])
cc=[tool('clang'),'--target=aarch64-linux-android28','--sysroot='+str(sysroot),'-O2','-g0','-std=gnu11','-Wall','-Wextra','-Wno-unused-parameter','-ffunction-sections','-fdata-sections','-fstack-protector-strong','-D_FORTIFY_SOURCE=2','-fPIE','-pie','-Wl,--gc-sections','-Wl,-z,max-page-size=4096','-Wl,--build-id=none','-Wl,-z,relro,-z,now','-Iinclude','-Igen','-o',str(out/'network')]
subprocess.run(cc+sorted(p.as_posix() for p in (base/'network/src').glob('*.c')),cwd=base/'network',check=True)
subprocess.run([tool('llvm-strip'),'--strip-all',str(out/'network')],check=True)
device=opts.tg.resolve()/'device'
ui=device/'lib/ui'
common=device/'runtime/common'
subprocess.run(cc[:-2]+['-I'+str(inc) for inc in [device/'sdk',ui,common]]+[str(x) for x in [base/'console/video.c',ui/'ui.c',ui/'draw.c',common/'tgc.c']]+['-ldl','-lm','-o',str(out/'video')],cwd=base,check=True)
subprocess.run([tool('llvm-strip'),'--strip-all',str(out/'video')],check=True)
env=dict(os.environ,CGO_ENABLED='0',GOOS='android',GOARCH='arm64',GOTOOLCHAIN='local',GOWORK='off',GOPROXY='off')
subprocess.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-s -w -buildid=','-o',str(out/'fpvlive'),'.'],cwd=base/'goggles',check=True,env=env)
m=json.loads((base/'goggles/mod.json').read_text('utf-8'))
meta=dict(schema=1,sdk='1.9.0',manifest=m,files=[])
entries=[]
for name in ['fpvlive','network','video']:
    b=(out/name).read_bytes()
    assert b[:6]==b'\x7fELF\x02\x01' and struct.unpack_from('<HH',b,16)==(3,183) and b'/system/bin/linker64\x00' in b
    key='mods/'+m['id']+'/bin/'+name
    meta['files'].append(dict(path=key,size=len(b),mode='0755',label='exec',sha256=hashlib.sha256(b).hexdigest()))
    entries.append(('files/'+key,b))
    print(name,len(b),hashlib.sha256(b).hexdigest())
zip_bytes(out/'fpv.zip',[('release.json',(json.dumps(meta,indent=2,ensure_ascii=False)+'\n').encode())]+entries)
print('archive SHA256',hashlib.sha256((out/'fpv.zip').read_bytes()).hexdigest())
