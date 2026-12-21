"""Four input features: normalized motion, speech fraction, audio RMS, scene change."""
import numpy as np
import json
from pathlib import Path
from pkv_ai.registry import atomic_json
def train(data,out,steps=100,lr=.1,resume=False):
    out=Path(out);out.mkdir(parents=True,exist_ok=True);ck=out/'checkpoint.json'
    x=np.array([r['features'] for r in data['train']],dtype=float);y=np.array([r['label'] for r in data['train']])
    if len(set(y))<2: raise ValueError('training requires both labels')
    import hashlib
    fingerprint=hashlib.sha256(x.tobytes()+y.tobytes()).hexdigest()
    w=np.zeros(4);b=0.;start=0
    if resume:
        c=json.loads(ck.read_text())
        if c['fingerprint']!=fingerprint: raise ValueError('dataset changed')
        w=np.array(c['weights']);b=c['bias'];start=c['step']
    sigmoid=lambda z:1/(1+np.exp(-np.clip(z,-60,60)))
    for i in range(start,steps):
        err=sigmoid(x@w+b)-y;w-=lr*(x.T@err/len(y));b-=lr*err.mean()
        atomic_json(ck,{'weights':w.tolist(),'bias':float(b),'step':i+1,'fingerprint':fingerprint})
    metrics={}
    for split in ('validation','test'):
        xx=np.array([r['features'] for r in data[split]]);yy=np.array([r['label'] for r in data[split]])
        pred=sigmoid(xx@w+b)>=.5;tp=int(((pred==1)&(yy==1)).sum());fp=int(((pred==1)&(yy==0)).sum());fn=int(((pred==0)&(yy==1)).sum())
        metrics[split]={'accuracy':float((pred==yy).mean()),'f1':2*tp/max(1,2*tp+fp+fn)}
    model=out/'export';model.mkdir(exist_ok=True);atomic_json(model/'model.json',{'weights':w.tolist(),'bias':float(b),'feature_order':['motion','speech_fraction','audio_rms','scene_change']})
    return model,metrics
