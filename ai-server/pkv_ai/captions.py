"""Faster Whisper CPU first. Source-relative SRT import uses existing PKV CLI."""
import argparse,math,os
from pathlib import Path
def timestamp(t):
    if not math.isfinite(t) or t<0:raise ValueError('invalid timestamp')
    ms=round(t*1000);h,ms=divmod(ms,3600000);m,ms=divmod(ms,60000);s,ms=divmod(ms,1000)
    return f'{h:02d}:{m:02d}:{s:02d},{ms:03d}'
def srt(segments):
    out=[]
    for start,end,text in segments:
        if end<=start or round(end*1000)<=round(start*1000):continue
        text=' '.join(text.split())
        if text:out.append(f'{len(out)+1}\n{timestamp(start)} --> {timestamp(end)}\n{text}')
    return '\n\n'.join(out)+'\n' if out else ''
def main():
    p=argparse.ArgumentParser();p.add_argument('source');p.add_argument('output');p.add_argument('--language',choices=['si','en','auto'],default='si');p.add_argument('--model',choices=['tiny','base','small'],default='small');p.add_argument('--allow-download',action='store_true')
    a=p.parse_args();source=Path(a.source);out=Path(a.output)
    if not source.is_file() or out.exists() or out.suffix.lower()!='.srt':p.error('source must exist and output must be new SRT')
    from faster_whisper import WhisperModel
    model=WhisperModel(a.model,device='cpu',compute_type='int8',local_files_only=not a.allow_download)
    segments,info=model.transcribe(str(source),language=None if a.language=='auto' else a.language,beam_size=5,vad_filter=True)
    text=srt((x.start,x.end,x.text) for x in segments)
    with out.open('x',encoding='utf-8') as f:f.write(text)
    print('Language:',info.language,'SRT:',out)
if __name__=='__main__':main()
