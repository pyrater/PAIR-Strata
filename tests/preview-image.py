import io,tarfile,json,hashlib,zipfile
from pathlib import Path
u=Path('unraid')
sha=lambda b:hashlib.sha256(b).hexdigest()
enc=lambda x:json.dumps(x,separators=(',',':')).encode()
path=lambda d:'blobs/sha256/'+sha(d)
def desc(v,d):v.update(digest='sha256:'+sha(d),size=len(d))
img=u/'pair-image.tar'
repl={'opt/pair/bin/'+f.name:f.read_bytes() for f in Path('bin').iterdir()}
repl.update({'opt/pair/default-ui/'+f:(u/'webui'/f).read_bytes() for f in ('app.js','style.css','index.html')})
buf=io.BytesIO()
with tarfile.open(img) as outer:
 idx=json.loads(outer.extractfile('index.json').read().replace(b'2.6.6',b'2.7.0-rc.1'))
 fetch=lambda x:outer.extractfile('blobs/sha256/'+x['digest'][7:]).read()
 man=json.loads(fetch(idx['manifests'][0]))
 assert len(man['layers'])==1
 with tarfile.open(fileobj=io.BytesIO(fetch(man['layers'][0]))) as src,tarfile.open(fileobj=buf,mode='w') as dst:
  for f in src:
   data=src.extractfile(f) if f.isfile() else None
   if f.name in repl:
    b=repl.pop(f.name)
    f.size=len(b)
    data=io.BytesIO(b)
   dst.addfile(f,data)
assert not repl
layer=buf.getvalue()
cfgpath=u/'source/image-config.json'
cfg=json.loads(cfgpath.read_bytes())
cfg['rootfs']['diff_ids']=['sha256:'+sha(layer)]
cfg['created']=cfg['history'][0]['created']='2026-12-30T13:00:00Z'
cfgpath.write_text(json.dumps(cfg,indent=2)+'\n')
(u/'source/layer-path.txt').write_text(path(layer)+'\n')
c=enc(cfg)
desc(man['config'],c)
desc(man['layers'][0],layer)
m=enc(man)
desc(idx['manifests'][0],m)
with tarfile.open(img,'w') as dst:
 def add(name,b):
  f=tarfile.TarInfo(name)
  f.size=len(b)
  dst.addfile(f,io.BytesIO(b))
 add('oci-layout',enc({'imageLayoutVersion':'1.0.0'}))
 add('index.json',enc(idx))
 add('manifest.json',enc([dict(Config=path(c),RepoTags=['local/nvidia-pair:2.7.0-rc.1'],Layers=[path(layer)])]))
 for b in [c,m,layer]:add(path(b),b)
s=u/'SHA256SUMS'
files=[f for f in sorted(u.rglob('*')) if f.is_file()]
s.write_text(''.join(sha(f.read_bytes())+'  ./'+str(f.relative_to(u))+'\n' for f in files if f!=s))
z=Path('/tmp/NVIDIA-PAIR-Unraid-Full-2.7.0-rc.1.zip')
with zipfile.ZipFile(z,'w',zipfile.ZIP_DEFLATED) as out:
 for f in files:out.write(f,'NVIDIA-PAIR/'+str(f.relative_to(u)))
line=sha(z.read_bytes())+'  '+z.name+'\n'
Path(str(z)+'.sha256').write_text(line)
print(line)
