#!/usr/bin/env python3
from lab_api import *
import hashlib
admin,tenant=init()
installation=next(e['installation'] for e in api('GET','/api/v1/plugin/catalog',admin) if e['id']=='volkszaehler-ws')
assert installation['state']=='enabled'
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'volkszaehler-ws'})
pid=plugin['id']
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':pid})
assert 'uuid' in json.dumps(form)
uuid='e3e88600-714f-4cdd-8288-02eda412b198'
number='vz-'+hashlib.sha256(uuid.encode()).hexdigest()[:32]
name='TP819-LAB-P065-VZ'
voucher=json.dumps({'host':'172.31.219.240','transport':'ws','port':8082,'uuid':uuid,'interval_seconds':5,'timeout_seconds':4})
aid=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':pid,'voucher':voucher})['id']
records=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})['list']
assert len(records)==1
d=records[0];pc=json.loads(d['protocol_config'])
assert d['device_number']==number==pc['device_number'] and pc['remote_id']==uuid and not d.get('is_bind',False)
template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'synthetic read-only Volkszaehler test'})
if isinstance(template,dict) and template.get('id'):
    tid=template['id']
else:
    hits=[x for x in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if x.get('name')==name]
    assert len(hits)==1
    tid=hits[0]['id']
for k,u in {'power_w':'W','source_timestamp_ms':'ms'}.items():
    api('POST','/api/v1/device/model/telemetry',tenant,{'data_identifier':k,'data_name':k,'unit':u,'data_type':'Number','read_write_flag':'R','description':'Synthetic fixture field','device_template_id':tid})
cid=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':tid})['id']
result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':aid,'device_list':[{'device_name':name,'device_number':number,'device_config_id':cid,'protocol_config':d['protocol_config']}]})
if isinstance(result,list) and len(result)==1:
    bound=result[0]
else:
    hits=[r for r in api('GET','/api/v1/device/list',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r.get('name')==name]
    assert len(hits)==1
    bound=hits[0]
save_private('p065-bound-ids.json',{'VZ':{'device_id':bound['id'],'device_number':number,'voucher':voucher,'expected':{'power_w':-125,'source_timestamp_ms':1730000000000},'recovery':{'power_w':0,'source_timestamp_ms':1730000001000}}})
print('BIND COMPLETE')
