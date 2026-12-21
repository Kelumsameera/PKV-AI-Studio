"""Prepare bounded, speaker-disjoint OpenSLR-52 data from a local official archive.
No identity inference, unsafe extraction or third-party upload.
"""
import argparse, csv, hashlib, json, re, unicodedata, zipfile, io
from pathlib import Path
import numpy as np
import wave

LICENSE='CC-BY-SA-4.0'
def bucket(speaker):
    return int(hashlib.sha256(('pkv-slr52-v1:'+speaker).encode()).hexdigest()[:8],16)%100
def split_for(speaker):
    b=bucket(speaker)
    return 'train' if b<80 else 'validation' if b<90 else 'test'
def normalize(text): return ' '.join(unicodedata.normalize('NFC',text).split())
def prepare(tsv,archive,out,limits=None):
    limits=limits or {'train':400,'validation':32,'test':32}
    out=Path(out);out.mkdir(parents=True,exist_ok=True)
    with open(tsv,encoding='utf-8-sig') as f:
        records=[]
        for row in csv.reader(f,delimiter='\t',quoting=csv.QUOTE_NONE):
            if len(row)!=3: continue
            fileid,speaker,transcript=map(str.strip,row)
            text=normalize(transcript)
            if not re.fullmatch(r'[A-Za-z0-9_-]+',fileid) or not speaker or not re.search(r'[\u0d80-\u0dff]',text):continue
            records.append((fileid,speaker,text))
    # Stable randomized order, independent of archive order.
    records.sort(key=lambda r:hashlib.sha256(('pkv-sample:'+r[0]).encode()).hexdigest())
    counts={k:0 for k in limits}; groups={k:set() for k in limits};seen_audio=set();seen_text=set();manifest=[]
    with zipfile.ZipFile(archive) as z:
        names={}
        for item in z.infolist():
            if item.filename.lower().endswith('.wav'):
                key=Path(item.filename).stem
                if key in names:raise ValueError('duplicate WAV ID')
                names[key]=item
        for fileid,speaker,text in records:
            split=split_for(speaker)
            if counts[split]>=limits[split] or fileid not in names or text in seen_text:continue
            item=names[fileid]
            if item.file_size>8*1024*1024:continue
            raw=z.read(item)
            try:
                with wave.open(io.BytesIO(raw),'rb') as wav:
                    if wav.getsampwidth()!=2:continue
                    sr=wav.getframerate();channels=wav.getnchannels()
                    a=np.frombuffer(wav.readframes(wav.getnframes()),dtype='<i2').astype(np.float32).reshape(-1,channels)/32768
            except (wave.Error,EOFError,ValueError):continue
            if a.ndim>1:a=a.mean(axis=1)
            if sr<=0 or not .5<=len(a)/sr<=25 or not np.isfinite(a).all() or np.max(np.abs(a))<1e-5:continue
            if sr!=16000:
                from scipy.signal import resample_poly
                import math
                g=math.gcd(sr,16000);a=resample_poly(a,16000//g,sr//g)
            # Canonical PCM fingerprint after mono/resample, not just container bytes.
            pcm=(np.clip(a,-1,1)*32767).astype('<i2')
            digest=hashlib.sha256(pcm.tobytes()).hexdigest()
            if digest in seen_audio:continue
            seen_audio.add(digest);seen_text.add(text)
            rel=Path('audio')/(fileid+'.wav');dest=out/rel;dest.parent.mkdir(exist_ok=True)
            with wave.open(str(dest),'wb') as wav:
                wav.setnchannels(1);wav.setsampwidth(2);wav.setframerate(16000);wav.writeframes(pcm.tobytes())
            manifest.append({'path':rel.as_posix(),'group':speaker,'split':split,'text':text,'rights':'commercial-authorized','source':'OpenSLR52','license':LICENSE})
            counts[split]+=1;groups[split].add(speaker)
            if all(counts[k]>=limits[k] for k in limits):break
    if any(counts[k]<limits[k] for k in limits):raise ValueError(f'Archive has insufficient eligible samples: {counts}; choose smaller limits or another archive.')
    assert not any(groups[a]&groups[b] for a,b in [('train','validation'),('train','test'),('validation','test')])
    path=out/'manifest.jsonl';path.write_text('\n'.join(json.dumps(r,ensure_ascii=False) for r in manifest)+'\n',encoding='utf-8')
    (out/'NOTICE.txt').write_text('Source: OpenSLR SLR52 https://openslr.org/52/\nCopyright 2016, 2017, 2018 Google, Inc.\nCC BY-SA 4.0 https://creativecommons.org/licenses/by-sa/4.0/\nModified: bounded sample, mono 16kHz PCM, filtering, deterministic split. Research candidate; review ShareAlike implications before distributing trained weights.\n',encoding='utf-8')
    return {'counts':counts,'speaker_group_counts':{k:len(v) for k,v in groups.items()},'manifest':str(path)}
if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('--tsv',required=True);p.add_argument('--archive',required=True);p.add_argument('--out',required=True);p.add_argument('--train',type=int,default=400);p.add_argument('--validation',type=int,default=32);p.add_argument('--test',type=int,default=32);a=p.parse_args()
    print(json.dumps(prepare(a.tsv,a.archive,a.out,{'train':a.train,'validation':a.validation,'test':a.test}),indent=2))
