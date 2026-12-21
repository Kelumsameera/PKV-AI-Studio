import re,subprocess
from pathlib import Path
def asset(root,name):
    root=Path(root).resolve(); p=(root/name).resolve()
    if not p.is_relative_to(root) or not p.is_file(): raise ValueError('asset not found')
    return p
def analyze(path,kind):
    filters={'silence':'silencedetect=noise=-35dB:d=0.5','scene':"select=gt(scene\\,0.35),showinfo"}
    if kind not in filters: raise ValueError('unknown analysis')
    cmd=['ffmpeg','-nostdin','-hide_banner','-i',str(path),'-af' if kind=='silence' else '-vf',filters[kind],'-vn' if kind=='silence' else '-an','-f','null','-']
    result=subprocess.run(cmd,capture_output=True,text=True,timeout=300,check=True)
    if kind=='scene':
        return [{'time':float(t)} for t in re.findall(r'pts_time:([0-9.]+)',result.stderr)]
    out=[]; start=None
    for typ,value in re.findall(r'silence_(start|end): ([0-9.]+)',result.stderr):
        if typ=='start': start=float(value)
        elif start is not None: out.append({'start':start,'end':float(value)});start=None
    return out
