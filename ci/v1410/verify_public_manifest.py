"""Anonymous GHCR index and both child digest verification, no credential output."""
import hashlib, json, urllib.parse, urllib.request

repo = 'thingspanel/thingspanel-connector-volkszaehler-ws'
index_pin = 'sha256:df6989da0b9b5947a580132b8b70645d266a19be0b2c570e4bacab5a0bccce98'
expected = {
    'amd64': ('sha256:bfd3a7f770e2bd7e20ce953af567ecc45f76b98606aa7620cba7ce2f7e911253','sha256:4ca6c76d5acfeb9dbc80c08bd17009297189beac474a87d7eae3cd711ee0151d'),
    'arm64': ('sha256:3432a7385127460a591f518cb2f4ee494af61d9a64cbf0ed938da003089966ac','sha256:4899fb3b0bd8d24b400b6df1af23ffa08908be29aee5231a04f18c80bfe84b08'),
}
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        raise ValueError('unexpected registry redirect')
opener=urllib.request.build_opener(NoRedirect)
query=urllib.parse.urlencode({'service':'ghcr.io','scope':'repository:'+repo+':pull'})
with opener.open('https://ghcr.io/token?'+query,timeout=30) as response:
    token=json.load(response)['token']
def manifest(digest):
    request=urllib.request.Request(f'https://ghcr.io/v2/{repo}/manifests/{digest}',headers={
        'Authorization':'Bearer '+token,
        'Accept': 'application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json',
    })
    with opener.open(request,timeout=30) as response: content=response.read()
    assert 'sha256:'+hashlib.sha256(content).hexdigest()==digest
    return json.loads(content)
index=manifest(index_pin)
for arch,(child,config) in expected.items():
    match=[m for m in index['manifests'] if m.get('platform',{}).get('architecture')==arch and m.get('platform',{}).get('os')=='linux']
    assert len(match)==1 and match[0]['digest']==child
    assert manifest(child)['config']['digest']==config
    print('PASS public linux/'+arch+' child manifest and config pin')
