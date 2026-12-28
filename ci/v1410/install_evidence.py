"""Allowlisted install API evidence only; never upload raw installer logs."""
import ast,re,sys
from pathlib import Path
for line in Path(sys.argv[1]).read_text(errors='replace').splitlines():
 if line in {'PASS catalog exposes required CIDR operator field without default','PASS missing CIDR stays pending_config without starting plugin','PASS invalid CIDR and IPv4/IPv6 /0 rejected by platform form','PASS explicit isolated fixture CIDR accepted via official config API'}:
  print(line); continue
 if not line.startswith('P065 install {'): continue
 try: row=ast.literal_eval(line[len('P065 install '):])
 except (ValueError,SyntaxError): continue
 fields={}
 for k in ('id','plugin_id','state','desired','health','version','generation','op_step','error_code'):
  v=row.get(k)
  if v is None or isinstance(v,int) or (isinstance(v,str) and re.fullmatch('[a-zA-Z0-9._:-]{0,80}',v)): fields[k]=v
 print('actual installation API state',fields)
