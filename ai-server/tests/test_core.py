import unittest,tempfile,json,subprocess,os
from pathlib import Path
from pkv_ai.contracts import parse_plan
from pkv_ai.registry import export,verify
from pkv_ai.media import asset,analyze
from training.data import read_manifest
from training.smartcut import train
class Test(unittest.TestCase):
    def test_plan(self):
        self.assertEqual(parse_plan('{"actions":[{"op":"caption","language":"si"}]}').actions[0].language,'si')
        for raw in ['{"actions":[{"op":"shell"}]}','{"actions":[{"op":"remove_range","start":3,"end":2}]}','{"actions":[{"op":"remove_range","start":0,"end":20}]}']:
            with self.assertRaises(ValueError):parse_plan(raw,10)
    def test_registry(self):
        with tempfile.TemporaryDirectory() as t:
            base=Path(t);a=base/'export';a.mkdir();f=a/'weights';f.write_text('abc')
            m=export(base/'registry','model','v1',a,{},{});self.assertTrue(verify(m))
            f.write_text('changed');self.assertFalse(verify(m))
    def test_asset(self):
        with tempfile.TemporaryDirectory() as t:
            base=Path(t);(base/'file').touch()
            self.assertEqual(asset(base,'file'),base/'file')
            with self.assertRaises(ValueError):asset(base,'../file')
    def test_silence(self):
        with tempfile.TemporaryDirectory() as t:
            wav=Path(t)/'silent.wav'
            subprocess.run(['ffmpeg','-v','error','-f','lavfi','-i','anullsrc=r=16000:cl=mono','-t','2',str(wav)],check=True)
            found=analyze(wav,'silence')
            self.assertTrue(found);self.assertAlmostEqual(found[0]['end'],2,places=1)
    def test_scene(self):
        with tempfile.TemporaryDirectory() as t:
            vid=Path(t)/'scene.mp4'
            subprocess.run(['ffmpeg','-v','error','-f','lavfi','-i','color=black:s=160x120:d=1','-f','lavfi','-i','color=white:s=160x120:d=1','-filter_complex','[0:v][1:v]concat=n=2:v=1:a=0','-c:v','mpeg4',str(vid)],check=True)
            result=analyze(vid,'scene')
            self.assertTrue(any(abs(x['time']-1)<.2 for x in result))
    def data(self):
        return [{'split':s,'rights':'commercial-authorized','group':f'{s}{i}','features':[float(i%2),.1+j*.01+i*.002,float(i%2),0.],'label':i%2} for j,s in enumerate(['train','validation','test']) for i in range(8)]
    def test_training(self):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t)/'manifest.jsonl';p.write_text('\n'.join(map(json.dumps,self.data())))
            d=read_manifest(p,'smartcut')
            _,m=train(d,Path(t)/'run',steps=15)
            _,m=train(d,Path(t)/'run',steps=100,resume=True)
            self.assertGreaterEqual(m['test']['accuracy'],.9)
            self.assertEqual(json.loads((Path(t)/'run/checkpoint.json').read_text())['step'],100)
    def test_leakage(self):
        with tempfile.TemporaryDirectory() as t:
            p=Path(t)/'manifest.jsonl';rows=self.data();rows[8]['group']=rows[0]['group'];p.write_text('\n'.join(map(json.dumps,rows)))
            with self.assertRaises(ValueError):read_manifest(p,'smartcut')
    def test_api_routes(self):
        from pkv_ai.api import app
        self.assertIn('/v1/analyze',[getattr(r,'path',None) for r in app.routes])
        from fastapi.testclient import TestClient
        from unittest.mock import patch
        with patch.dict(os.environ,{'PKV_API_TOKEN':'test-token'}):
            c=TestClient(app)
            self.assertEqual(c.get('/health').status_code,200)
            self.assertEqual(c.get('/v1/models').status_code,401)
            h={'Authorization':'Bearer test-token'}
            self.assertEqual(c.get('/v1/models',headers=h).status_code,200)
            self.assertEqual(c.post('/v1/analyze',headers=h,json={'kind':'copilot','prompt':'test'}).status_code,422)
    def test_existing_editor_provider_bridge(self):
        from fastapi.testclient import TestClient
        from unittest.mock import patch
        from pkv_ai.api import app
        from pkv_ai.editor_bridge import MODEL
        with patch.dict(os.environ,{'PKV_API_TOKEN':'test-token'}), patch('pkv_ai.editor_bridge.generate',return_value=('{"summary":"demo","operations":[]}',12,9)):
            c=TestClient(app);h={'Authorization':'Bearer test-token'}
            self.assertEqual(c.get('/v1/models',headers=h).json()['data'][0]['id'],MODEL)
            resp=c.post('/v1/chat/completions',headers=h,json={'model':MODEL,'messages':[{'role':'system','content':'Use core schema'},{'role':'user','content':'sample'}],'stream':True})
            self.assertEqual(resp.status_code,200);self.assertIn('data: [DONE]',resp.text);self.assertIn('completion_tokens',resp.text)
    def test_caption_srt(self):
        from pkv_ai.captions import srt
        result=srt([(0,1.5,'ආයුබෝවන්'),(2,3,'Hello')])
        self.assertIn('00:00:00,000 --> 00:00:01,500',result);self.assertIn('ආයුබෝවන්',result)
if __name__=='__main__':unittest.main()
