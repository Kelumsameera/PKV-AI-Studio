import os,secrets,threading
from pathlib import Path
from typing import Literal
from fastapi import FastAPI,HTTPException,Header,Depends
from pydantic import BaseModel,Field
from .registry import BASE
from .media import asset,analyze
from .inference import run
app=FastAPI(title='PKV AI Engine',version='0.1.0')
lock=threading.Lock()
def auth(authorization:str=Header(default='')):
    token=os.environ.get('PKV_API_TOKEN')
    if not token or not secrets.compare_digest(authorization,'Bearer '+token): raise HTTPException(401,'API token required')
class Request(BaseModel):
    kind:Literal['silence','scene','whisper','detection','copilot']
    asset:str|None=None
    prompt:str|None=Field(default=None,max_length=4000)
    duration:float|None=Field(default=None,gt=0)
    language:Literal['si','en']='si'
@app.get('/health')
def health(): return {'status':'ok','model_inference_verified':False}
@app.get('/v1/registry',dependencies=[Depends(auth)])
def models(): return BASE
@app.post('/v1/analyze',dependencies=[Depends(auth)])
def process(req:Request):
    if not lock.acquire(blocking=False): raise HTTPException(429,'engine busy')
    try:
        p=None
        if req.kind!='copilot': p=asset(os.environ.get('PKV_MEDIA_ROOT','media'),req.asset or '')
        elif not req.prompt or req.duration is None: raise ValueError('copilot requires prompt and timeline duration')
        if req.kind in ('silence','scene'): return {'result':analyze(p,req.kind)}
        return {'result':run(req.kind,p,req.prompt,req.duration,req.language)}
    except ValueError as e: raise HTTPException(422,str(e)) from e
    except ImportError as e: raise HTTPException(503,'Model dependencies not installed') from e
    except Exception as e: raise HTTPException(500,'Analysis failed; inspect server logs') from e
    finally: lock.release()

from .editor_bridge import router
app.include_router(router(auth,lock))
