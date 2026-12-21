"""GPU recipes for pinned Transformers version. No paid endpoints or automatic uploads."""
from pathlib import Path
import numpy as np
from pkv_ai.registry import BASE
from pkv_ai.inference import SYSTEM
from pkv_ai.contracts import parse_plan
def train(kind,data,out,steps,resume):
    import torch
    from transformers import (Trainer,TrainingArguments,Seq2SeqTrainer,Seq2SeqTrainingArguments,
        AutoTokenizer,AutoModelForCausalLM,WhisperProcessor,WhisperForConditionalGeneration,
        AutoImageProcessor,AutoModelForObjectDetection,BitsAndBytesConfig)
    from datasets import Dataset
    from transformers.trainer_utils import get_last_checkpoint
    if not torch.cuda.is_available(): raise RuntimeError('Select a free GPU runtime; no paid fallback')
    out=Path(out);out.mkdir(parents=True,exist_ok=True)
    ck=get_last_checkpoint(str(out)) if resume else None
    if resume and not ck: raise ValueError('No checkpoint found')
    opts=dict(output_dir=str(out),max_steps=steps,per_device_train_batch_size=1,per_device_eval_batch_size=1,
        gradient_accumulation_steps=4,save_strategy='steps',save_steps=25,save_total_limit=2,
        eval_strategy='steps',eval_steps=25,logging_steps=5,report_to=[],fp16=True,
        remove_unused_columns=False,dataloader_num_workers=0,seed=42,save_safetensors=True)
    source=BASE[kind]['source']
    if kind=='whisper':
        import soundfile as sf
        from scipy.signal import resample_poly
        import math,jiwer
        processor=WhisperProcessor.from_pretrained(source,language='si',task='transcribe')
        model=WhisperForConditionalGeneration.from_pretrained(source)
        model.generation_config.language='si';model.generation_config.task='transcribe'
        model.config.use_cache=False;model.gradient_checkpointing_enable()
        def collate(rows):
            feats=[];labels=[]
            for r in rows:
                a,sr=sf.read(r['path'],dtype='float32')
                if a.ndim>1:a=a.mean(axis=1)
                if len(a)/sr>30 or len(a)==0: raise ValueError('Whisper clips must be 0–30 sec')
                g=math.gcd(sr,16000);a=resample_poly(a,16000//g,sr//g)
                feats.append(processor.feature_extractor(a,sampling_rate=16000).input_features[0])
                labels.append({'input_ids':processor.tokenizer(r['text']).input_ids})
            b=processor.feature_extractor.pad([{'input_features':x} for x in feats],return_tensors='pt')
            l=processor.tokenizer.pad(labels,return_tensors='pt')
            ids=l.input_ids.masked_fill(l.attention_mask.ne(1),-100)
            if (ids[:,0]==model.config.decoder_start_token_id).all():ids=ids[:,1:]
            b['labels']=ids;return b
        def metric(pred):
            ids=np.where(pred.label_ids==-100,processor.tokenizer.pad_token_id,pred.label_ids)
            refs=processor.tokenizer.batch_decode(ids,skip_special_tokens=True)
            preds=processor.tokenizer.batch_decode(pred.predictions,skip_special_tokens=True)
            return {'wer':jiwer.wer(refs,preds),'cer':jiwer.cer(refs,preds)}
        trainer_cls=Seq2SeqTrainer
        args=Seq2SeqTrainingArguments(**opts,predict_with_generate=True,generation_max_length=225,learning_rate=1e-5)
        datasets={s:Dataset.from_list(v) for s,v in data.items()}
    elif kind=='copilot':
        from peft import LoraConfig,get_peft_model,prepare_model_for_kbit_training
        import json
        processor=AutoTokenizer.from_pretrained(source)
        processor.pad_token=processor.eos_token
        model=AutoModelForCausalLM.from_pretrained(source,quantization_config=BitsAndBytesConfig(load_in_4bit=True,bnb_4bit_quant_type='nf4',bnb_4bit_compute_dtype=torch.float16,bnb_4bit_use_double_quant=True),device_map={'':0})
        model=prepare_model_for_kbit_training(model)
        model=get_peft_model(model,LoraConfig(r=8,lora_alpha=16,lora_dropout=.05,target_modules=['q_proj','v_proj','k_proj','o_proj'],task_type='CAUSAL_LM'))
        model.config.use_cache=False
        def encode(r):
            msgs=[{'role':'system','content':SYSTEM},{'role':'user','content':r['prompt']}]
            prefix=processor.apply_chat_template(msgs,tokenize=True,add_generation_prompt=True)
            target=processor(json.dumps(r['answer'],ensure_ascii=False),add_special_tokens=False).input_ids+[processor.eos_token_id]
            if len(prefix)+len(target)>1024: raise ValueError('example too long')
            return {'input_ids':prefix+target,'labels':[-100]*len(prefix)+target}
        def collate(rows):
            n=max(len(r['input_ids']) for r in rows)
            return {k:torch.tensor([r[k]+[pad]*(n-len(r[k])) for r in rows]) for k,pad in [('input_ids',processor.pad_token_id),('labels',-100)]}|{'attention_mask':torch.tensor([[1]*len(r['input_ids'])+[0]*(n-len(r['input_ids'])) for r in rows])}
        datasets={s:Dataset.from_list([encode(r) for r in v]) for s,v in data.items()}
        metric=None;trainer_cls=Trainer;args=TrainingArguments(**opts,learning_rate=2e-4)
    elif kind=='detection':
        from PIL import Image
        ids=sorted({b['category_id'] for r in data['train'] for b in r['boxes']})
        if ids!=list(range(len(ids))): raise ValueError('category ids must be contiguous from zero')
        if any(b['category_id'] not in ids for rows in data.values() for r in rows for b in r['boxes']): raise ValueError('unknown class')
        processor=AutoImageProcessor.from_pretrained(source,size={'shortest_edge':480,'longest_edge':800})
        model=AutoModelForObjectDetection.from_pretrained(source,num_labels=len(ids),ignore_mismatched_sizes=True,use_pretrained_backbone=False)
        model.model.backbone.requires_grad_(False)
        def collate(rows):
            images=[];ann=[]
            for i,r in enumerate(rows):
                with Image.open(r['path']) as im: images.append(im.convert('RGB'))
                w,h=images[-1].size
                if any(b['bbox'][0]+b['bbox'][2]>w or b['bbox'][1]+b['bbox'][3]>h for b in r['boxes']): raise ValueError('box outside image')
                ann.append({'image_id':i,'annotations':[{'bbox':b['bbox'],'category_id':b['category_id'],'area':b['bbox'][2]*b['bbox'][3],'iscrowd':0} for b in r['boxes']]})
            return processor(images=images,annotations=ann,return_tensors='pt')
        datasets={s:Dataset.from_list(v) for s,v in data.items()}
        metric=None;trainer_cls=Trainer;args=TrainingArguments(**opts,learning_rate=1e-5,label_names=['labels'],prediction_loss_only=True)
    else: raise ValueError(kind)
    trainer=trainer_cls(model=model,args=args,train_dataset=datasets['train'],eval_dataset=datasets['validation'],data_collator=collate,compute_metrics=metric)
    trainer.train(resume_from_checkpoint=ck)
    trainer.save_state()
    metrics={'validation':trainer.evaluate(),'test':trainer.evaluate(datasets['test'],metric_key_prefix='test')}
    if kind=='copilot':
        model.eval();model.config.use_cache=True
        correct=valid=0
        for r in data['test']:
            prompt=processor.apply_chat_template([{'role':'system','content':SYSTEM},{'role':'user','content':r['prompt']}],tokenize=False,add_generation_prompt=True)
            inp=processor(prompt,return_tensors='pt').to('cuda')
            with torch.no_grad(): outids=model.generate(**inp,max_new_tokens=350,do_sample=False)
            raw=processor.decode(outids[0,inp.input_ids.shape[1]:],skip_special_tokens=True)
            try:
                actual=parse_plan(raw,r['duration']);valid+=1
                correct+=int(actual==parse_plan(json.dumps(r['answer']),r['duration']))
            except ValueError: pass
        metrics['test'].update({'valid_plan_rate':valid/len(data['test']),'exact_plan_rate':correct/len(data['test'])})
    if kind=='detection':
        from torchmetrics.detection.mean_ap import MeanAveragePrecision
        from PIL import Image
        metric_map=MeanAveragePrecision(box_format='xyxy')
        model.eval()
        for r in data['test']:
            with Image.open(r['path']) as image:
                image=image.convert('RGB');w,h=image.size
                batch=processor(images=image,return_tensors='pt').to('cuda')
            with torch.no_grad(): outputs=model(**batch)
            pred=processor.post_process_object_detection(outputs,threshold=0.,target_sizes=torch.tensor([[h,w]],device='cuda'))[0]
            targets={'boxes':torch.tensor([[x,y,x+bw,y+bh] for x,y,bw,bh in (b['bbox'] for b in r['boxes'])]),'labels':torch.tensor([b['category_id'] for b in r['boxes']])}
            metric_map.update([{k:v.cpu() for k,v in pred.items()}],[targets])
        metrics['test']['map']=float(metric_map.compute()['map'])
    export=Path(out)/'export';trainer.save_model(str(export));processor.save_pretrained(str(export))
    return export,metrics
