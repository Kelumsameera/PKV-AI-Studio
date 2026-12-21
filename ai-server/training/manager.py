import argparse,json,hashlib
from pathlib import Path
from pkv_ai.registry import BASE,atomic_json,export
from training.data import read_manifest
def main():
    p=argparse.ArgumentParser()
    p.add_argument('task',choices=['whisper','copilot','smartcut','detection'])
    p.add_argument('--manifest',required=True);p.add_argument('--out',required=True)
    p.add_argument('--steps',type=int,default=100);p.add_argument('--resume',action='store_true')
    p.add_argument('--validate-only',action='store_true');p.add_argument('--version',default='v1')
    a=p.parse_args()
    if a.steps<1: p.error('steps must be positive')
    data=read_manifest(a.manifest,a.task)
    print({s:len(v) for s,v in data.items()})
    if a.validate_only:return
    root=Path(a.out);root.mkdir(parents=True,exist_ok=True);run=root/'run.json'
    fingerprint=hashlib.sha256(Path(a.manifest).read_bytes()).hexdigest()
    # Include actual media bytes in resume identity.
    for rows in data.values():
        for r in rows:
            if 'path' in r:
                from pkv_ai.registry import sha
                fingerprint=hashlib.sha256((fingerprint+sha(r['path'])).encode()).hexdigest()
    identity={'task':a.task,'dataset_sha256':fingerprint,'base':BASE.get(a.task,{'source':'custom logistic regression'})}
    if a.resume:
        if json.loads(run.read_text())!=identity: raise ValueError('run configuration changed')
    elif run.exists(): raise FileExistsError('Use --resume or a fresh output directory')
    else: atomic_json(run,identity)
    if a.task=='smartcut':
        from training.smartcut import train
        artifact,metrics=train(data,root,steps=a.steps,resume=a.resume)
    else:
        from training.hf_tasks import train
        artifact,metrics=train(a.task,data,root,a.steps,a.resume)
    atomic_json(root/'metrics.json',metrics)
    print(export(root/'registry',a.task,a.version,artifact,metrics,identity))
if __name__=='__main__':main()
