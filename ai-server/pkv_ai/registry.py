import hashlib,json,os,re
from pathlib import Path
BASE = {
 'whisper': {'source':'openai/whisper-small','license':'Apache-2.0'},
 'copilot': {'source':'Qwen/Qwen2.5-1.5B-Instruct','license':'Apache-2.0'},
 'detection': {'source':'facebook/detr-resnet-50','license':'Apache-2.0'},
}
def sha(path):
    with open(path,'rb') as f: return hashlib.file_digest(f,'sha256').hexdigest()
def atomic_json(path,data):
    path=Path(path); path.parent.mkdir(parents=True,exist_ok=True)
    tmp=path.with_suffix('.tmp')
    tmp.write_text(json.dumps(data,ensure_ascii=False,indent=2),encoding='utf-8'); os.replace(tmp,path)
def export(root, name, version, artifact, metrics, provenance):
    if not all(re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.-]{0,79}',s) for s in (name,version)):
        raise ValueError('invalid identifier')
    artifact=Path(artifact).resolve()
    files={str(p.relative_to(artifact)):sha(p) for p in sorted(artifact.rglob('*')) if p.is_file() and not p.is_symlink()}
    if not files: raise ValueError('empty artifact')
    dest=Path(root)/name/version/'manifest.json'
    if dest.exists(): raise FileExistsError(dest)
    atomic_json(dest,{'name':name,'version':version,'artifact':str(artifact),'files':files,'metrics':metrics,'provenance':provenance,'status':'candidate'})
    return dest
def verify(manifest):
    m=json.loads(Path(manifest).read_text()); base=Path(m['artifact']).resolve()
    if not m['files']: return False
    for rel,digest in m['files'].items():
        path=(base/rel).resolve()
        if not path.is_relative_to(base) or not path.is_file() or sha(path)!=digest: return False
    return True
