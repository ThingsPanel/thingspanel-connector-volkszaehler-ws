#!/usr/bin/env python3
"""Test-only exact public image archive verifier; uses untouched stock importer metadata validator.
No catalog signing, installation or release. Anonymous pull, exact descriptor digests.
"""
import hashlib
import io
import json
import pathlib
import re
import sys
import tarfile
import time
import urllib.parse
import urllib.request

image = sys.argv[1]
out = pathlib.Path(sys.argv[2]).resolve()
installer = pathlib.Path(sys.argv[3]).resolve()
assert re.fullmatch(r'ghcr.io/thingspanel/thingspanel-connector-volkszaehler-ws@sha256:[a-f0-9]{64}', image)
out.mkdir(parents=True,exist_ok=False)
repo='thingspanel/thingspanel-connector-volkszaehler-ws'
index_digest=image.split('@')[1]
sys.path.insert(0,str(installer/'tools'))
from build_connector_catalog import image_metadata

class Redirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,req,fp,code,msg,headers,newurl):
        url=urllib.parse.urlsplit(newurl)
        # Do not forward bearer token to signed blob-download CDN.
        assert url.scheme=='https' and url.hostname in ('ghcr.io','pkg-containers.githubusercontent.com')
        return urllib.request.Request(newurl,headers={'Accept':req.get_header('Accept') or 'application/json'})

opener=urllib.request.build_opener(urllib.request.ProxyHandler({}), Redirect())
def open_retry(req):
    for pause in (0,1,2,4):
        time.sleep(pause)
        try:return opener.open(req,timeout=60)
        except Exception as e:last=e
    raise last

scope=urllib.parse.urlencode({'service':'ghcr.io','scope':'repository:'+repo+':pull'})
with open_retry('https://ghcr.io/token?'+scope) as r:
    token=json.loads(r.read(65536))['token']
accept='application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json'

def fetch(kind,digest,size=None):
    assert re.fullmatch(r'sha256:[a-f0-9]{64}',digest)
    req=urllib.request.Request(f'https://ghcr.io/v2/{repo}/{kind}/{digest}',headers={'Authorization':'Bearer '+token,'Accept':accept})
    bound=4<<20 if size is None else size
    assert 0<bound<=512<<20
    with open_retry(req) as r: data=r.read(bound+1)
    assert len(data)<=bound and (size is None or len(data)==size)
    assert 'sha256:'+hashlib.sha256(data).hexdigest()==digest
    return data

def blobname(digest):
    assert re.fullmatch(r'sha256:[a-f0-9]{64}',digest)
    return 'blobs/sha256/'+digest[7:]

def add(a,name,data):
    obj=tarfile.TarInfo(name);obj.size=len(data);obj.mode=0o644;obj.mtime=0
    a.addfile(obj,io.BytesIO(data))

def jbytes(obj):return json.dumps(obj,separators=(',',':'),sort_keys=True).encode()

idx=json.loads(fetch('manifests',index_digest))
assert sorted((i['platform']['os'],i['platform']['architecture']) for i in idx['manifests'])==[('linux','amd64'),('linux','arm64')]
records={}
for descriptor in idx['manifests']:
    arch=descriptor['platform']['architecture']
    mraw=fetch('manifests',descriptor['digest'],descriptor['size'])
    m=json.loads(mraw)
    cfg=m['config']; layers=m['layers']
    assert len(layers)>0 and sum(x['size'] for x in [descriptor,cfg,*layers])<500<<20
    tag='ghcr.io/'+repo+':compatibility-test-'+arch
    archive=out/f'volkszaehler-ws-image-linux-{arch}.tar'
    with tarfile.open(archive,'w') as a:
        add(a,'oci-layout',jbytes({'imageLayoutVersion':'1.0.0'}))
        add(a,'index.json',jbytes({'schemaVersion':2,'manifests':[descriptor]}))
        add(a,'manifest.json',jbytes([{'Config':blobname(cfg['digest']),'RepoTags':[tag],'Layers':[blobname(z['digest']) for z in layers]}]))
        add(a,blobname(descriptor['digest']),mraw)
        stored={descriptor['digest']}
        for z in [cfg,*layers]:
            if z['digest'] not in stored:
                add(a,blobname(z['digest']),fetch('blobs',z['digest'],z['size']))
                stored.add(z['digest'])
    # Call the stock v1.4.10 function, including strict UID/GID/entrypoint,
    # architecture, image IDs, hash, size and Docker/OCI correspondence.
    meta=image_metadata(archive,arch,'volkszaehler-ws')
    assert meta['image_id']==cfg['digest'] and meta['manifest_id']==descriptor['digest']
    records[arch]={**meta,'repo_tag':tag,'stock_metadata_check':'PASS'}
    print('PASS stock archive metadata linux/'+arch,'image config',meta['image_id'],'manifest',meta['manifest_id'])
(out/'stock-archive-evidence.json').write_text(json.dumps({'public_index':image,'stock_installer_commit':'a2c8b50b8caea78b704056494ee2a0445151c03b','platforms':records},indent=2)+'\n')
