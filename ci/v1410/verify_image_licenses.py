#!/usr/bin/env python3
"""Read exact registry-blob Docker/OCI archive and verify source licenses separately."""
import pathlib,hashlib,tarfile,io,json,sys,subprocess
root=pathlib.Path(sys.argv[1]); pid=sys.argv[2]; manifest=json.loads((root/'stock-archive-evidence.json').read_text())
def sha(d):return hashlib.sha256(d).hexdigest()
def git(*args):return subprocess.check_output(['git',*args])
expected={x:git('show','HEAD:'+x) for x in ['LICENSE','LICENSE_SCOPE.md','NOTICE']+git('ls-tree','-r','--name-only','HEAD','licenses').decode().splitlines()}
assert b'Apache License' in expected['LICENSE'] and b'Version 2.0' in expected['LICENSE']
proof={}
for arch,m in manifest['platforms'].items():
 a=next(root.glob(f'*-image-linux-{arch}.tar'))
 assert sha(a.read_bytes())==m['image_archive_sha256']
 prefix='usr/share/licenses/openevse-local/' if pid=='P034' else 'licenses/'
 files={}
 with tarfile.open(a) as t:
  mf=json.load(t.extractfile('manifest.json'))[0]; assert 'sha256:'+sha(t.extractfile(mf['Config']).read())==m['image_id']
  for name in mf['Layers']:
   blob=t.extractfile(name).read(); assert sha(blob)==name.split('/')[-1]
   with tarfile.open(fileobj=io.BytesIO(blob),mode='r:*') as l:
    for v in l:
     f=v.name.lstrip('./')
     if f.startswith(prefix):
      assert '.wh.' not in f
      if v.isfile():files[f]=(l.extractfile(v).read(),v.uid,v.gid,v.mode)
 for x,data in expected.items():
  if x.startswith('licenses/'): f=prefix+('third-party/' if pid=='P014' else '')+x.removeprefix('licenses/')
  else:f=prefix+('' if pid=='P014' else 'first-party/')+x
  b,uid,gid,mode=files[f]; assert b==data and uid==gid==0 and mode&4, f
 for x in ['LICENSE','PATENTS']:
  f=prefix+('third-party/' if pid=='P014' else '')+('go-toolchain-' if pid=='P034' else 'go-stdlib-')+x+'.txt'
  assert files[f][0] and files[f][1:3]==(0,0), f
 proof[arch]={"manifest":m['manifest_id'],"config":m['image_id'],"archive_sha256":m['image_archive_sha256'],"license_files":{k:{"sha256":sha(b),"uid":u,"gid":g,"mode":oct(o)} for k,(b,u,g,o) in sorted(files.items())}}
 print('PASS exact image Apache and original third-party license bytes linux/'+arch)
(root/'license-proof.json').write_text(json.dumps({'source':git('rev-parse','HEAD').decode().strip(),'image':manifest['public_index'],'platforms':proof},indent=2)+'\n')
