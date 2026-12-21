import json,hashlib,math
from pathlib import Path
from pkv_ai.contracts import parse_plan
def read_manifest(path,kind):
    path=Path(path); rows=[]; seen={}; groups={}
    for n,line in enumerate(path.read_text(encoding='utf-8').splitlines(),1):
        if not line.strip(): continue
        r=json.loads(line)
        if r.get('split') not in ('train','validation','test') or r.get('rights')!='commercial-authorized' or not r.get('group'):
            raise ValueError(f'line {n}: split, rights and source group required')
        split=r['split']; group=r['group']
        if group in groups and groups[group]!=split: raise ValueError('source group leakage')
        groups[group]=split
        if kind in ('whisper','detection'):
            p=(path.parent/r['path']).resolve()
            if not p.is_relative_to(path.parent.resolve()) or not p.is_file(): raise ValueError('missing or invalid media path')
            key=hashlib.sha256(p.read_bytes()).hexdigest();r['path']=str(p)
            if kind=='whisper' and not r.get('text','').strip(): raise ValueError('missing transcript')
            if kind=='detection':
                if not r.get('boxes'): raise ValueError('missing boxes')
                for box in r['boxes']:
                    x,y,w,h=box['bbox']
                    if not all(math.isfinite(v) for v in (x,y,w,h)) or min(x,y)<0 or min(w,h)<=0 or type(box['category_id']) is not int or box['category_id']<0: raise ValueError('invalid COCO box')
        elif kind=='copilot':
            if not r.get('prompt','').strip() or not math.isfinite(r['duration']) or r['duration']<=0: raise ValueError('missing prompt or duration')
            parse_plan(json.dumps(r['answer']),r['duration'])
            key=hashlib.sha256(r['prompt'].encode()).hexdigest()
        elif kind=='smartcut':
            if len(r['features'])!=4 or not all(isinstance(x,(int,float)) and math.isfinite(x) for x in r['features']) or r['label'] not in (0,1): raise ValueError('invalid features/label')
            key=repr(r['features'])
        else: raise ValueError('unknown training task')
        if key in seen: raise ValueError('duplicate sample or leakage')
        seen[key]=split;rows.append(r)
    if {r['split'] for r in rows}!={'train','validation','test'}: raise ValueError('all three splits required')
    return {s:[r for r in rows if r['split']==s] for s in ('train','validation','test')}
