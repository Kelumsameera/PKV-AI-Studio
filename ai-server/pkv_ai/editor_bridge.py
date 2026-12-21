"""OpenAI-compatible provider subset used by PKV's existing Go assistant.
The Go core owns the operation registry, validation, revisions and approval.
"""
import json,os
from typing import Literal
from fastapi import APIRouter,HTTPException,Depends
from fastapi.responses import StreamingResponse
from pydantic import BaseModel,Field
from .registry import BASE
MODEL=BASE['copilot']['source']
class Message(BaseModel):
    role:Literal['system','user','assistant']
    content:str=Field(max_length=100000)
class Chat(BaseModel):
    model:Literal['Qwen/Qwen2.5-1.5B-Instruct']
    messages:list[Message]=Field(min_length=1,max_length=12)
    stream:bool=True
    max_tokens:int=Field(default=1024,ge=1,le=2048)
def generate(req):
    import torch
    from transformers import AutoTokenizer,AutoModelForCausalLM
    # Default offline: explicit opt-in needed to download weights.
    allow=os.environ.get('PKV_ALLOW_MODEL_DOWNLOAD')=='1'
    tok=AutoTokenizer.from_pretrained(MODEL,local_files_only=not allow)
    dev='cuda' if torch.cuda.is_available() else 'cpu'
    model=AutoModelForCausalLM.from_pretrained(MODEL,local_files_only=not allow,torch_dtype=torch.float16 if dev=='cuda' else torch.float32).to(dev).eval()
    ids=tok.apply_chat_template([m.model_dump() for m in req.messages],tokenize=True,add_generation_prompt=True,return_tensors='pt').to(dev)
    if ids.shape[1]>8192: raise ValueError('context exceeds 8192 tokens; request a smaller edit')
    with torch.inference_mode(): output=model.generate(ids, max_new_tokens=req.max_tokens,do_sample=False,attention_mask=torch.ones_like(ids),pad_token_id=tok.eos_token_id)
    return tok.decode(output[0,ids.shape[1]:],skip_special_tokens=True),int(ids.shape[1]),int(output.shape[1]-ids.shape[1])
def router(auth,lock):
    api=APIRouter(dependencies=[Depends(auth)])
    @api.get('/v1/models')
    def models():return {'object':'list','data':[{'id':MODEL,'object':'model','owned_by':'local'}]}
    @api.post('/v1/chat/completions')
    def chat(req:Chat):
        if not lock.acquire(blocking=False):raise HTTPException(429,'engine busy')
        try:
            text,i,o=generate(req)
        except ValueError as e:raise HTTPException(422,str(e)) from e
        except Exception as e:raise HTTPException(503,'Local model unavailable or generation failed; check dependencies and cache') from e
        finally:lock.release()
        usage={'prompt_tokens':i,'completion_tokens':o,'total_tokens':i+o}
        if not req.stream:return {'object':'chat.completion','choices':[{'message':{'role':'assistant','content':text},'finish_reason':'stop'}],'usage':usage}
        def events():
            # Go scanner accepts data lines. Generation is buffered, not token-live.
            yield 'data: '+json.dumps({'choices':[{'delta':{'content':text}}]})+'\n\n'
            yield 'data: '+json.dumps({'choices':[],'usage':usage})+'\n\n'
            yield 'data: [DONE]\n\n'
        return StreamingResponse(events(),media_type='text/event-stream')
    return api
