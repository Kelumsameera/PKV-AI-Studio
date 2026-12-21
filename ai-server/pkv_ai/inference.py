from pathlib import Path
from .registry import BASE
from .contracts import parse_plan
import tempfile, subprocess, os
SYSTEM='Return only JSON: {"actions":[...]}. Allowed operations: remove_range(start,end), caption(language si/en), reframe(aspect 9:16/16:9/1:1), detect_silence(). Never invent timestamps. No shell commands.'
def run(kind,path=None,prompt=None,duration=None,language='si'):
    import torch
    from transformers import pipeline
    device=0 if torch.cuda.is_available() else -1
    kwargs={"model_kwargs":{"local_files_only":os.environ.get("PKV_ALLOW_MODEL_DOWNLOAD")!="1"}}
    if kind=='whisper':
        with tempfile.TemporaryDirectory() as temp:
            wav=Path(temp)/'audio.wav'
            subprocess.run(['ffmpeg','-nostdin','-v','error','-i',str(path),'-vn','-ac','1','-ar','16000',str(wav)],check=True,timeout=300)
            p=pipeline('automatic-speech-recognition',model=BASE[kind]['source'],device=device,chunk_length_s=30,**kwargs)
            result=p(str(wav),return_timestamps=True,generate_kwargs={'language':language,'task':'transcribe'})
            return {'text':result['text'],'segments':[{'start':c['timestamp'][0],'end':c['timestamp'][1],'text':c['text']} for c in result.get('chunks',[])]}
    if kind=='detection':
        from PIL import Image
        p=pipeline('object-detection',model=BASE[kind]['source'],device=device,**kwargs)
        with Image.open(path) as image: return p(image.convert('RGB'),threshold=0.5)
    if kind=='copilot':
        p=pipeline('text-generation',model=BASE[kind]['source'],device=device,**kwargs)
        result=p([{'role':'system','content':SYSTEM},{'role':'user','content':prompt}],max_new_tokens=350,do_sample=False,return_full_text=False)
        return parse_plan(result[0]['generated_text'],duration).model_dump()
    raise ValueError('unknown model')
