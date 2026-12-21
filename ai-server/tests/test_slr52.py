import tempfile,unittest,zipfile,wave,io,json
import numpy as np
import subprocess
from pathlib import Path
from training.prepare_slr52 import prepare,split_for
class DatasetTests(unittest.TestCase):
 def test_speaker_split_and_real_wav(self):
    with tempfile.TemporaryDirectory() as d:
        root=Path(d); speakers={}
        for i in range(1000):
            s='speaker'+str(i); speakers.setdefault(split_for(s),s)
        rows=[]
        with zipfile.ZipFile(root/'data.zip','w') as archive:
            for i,(split,spk) in enumerate(speakers.items()):
                fid='utt'+str(i);rows.append(f'{fid}\t\t{spk}\t"ආයුබෝවන් {i}')
                b=io.BytesIO()
                with wave.open(b,'wb') as w:
                    w.setnchannels(1);w.setsampwidth(2);w.setframerate(16000)
                    w.writeframes((np.sin(np.arange(16000)*(i+1)/30)*1000).astype('<i2').tobytes())
                if i%2:
                    flac=subprocess.check_output(['ffmpeg','-v','error','-i','pipe:0','-f','flac','pipe:1'],input=b.getvalue());archive.writestr('nested/'+fid+'.flac',flac)
                else:archive.writestr('nested/'+fid+'.wav',b.getvalue())
        (root/'labels.tsv').write_text('\n'.join(rows),encoding='utf-8')
        result=prepare(root/'labels.tsv',root/'data.zip',root/'out',{'train':1,'validation':1,'test':1})
        self.assertEqual(result['counts'],{'train':1,'validation':1,'test':1})
        rows=[json.loads(x) for x in Path(result['manifest']).read_text().splitlines()]
        self.assertEqual(len({r['group'] for r in rows}),3)
        self.assertTrue(all((root/'out'/r['path']).is_file() for r in rows))
if __name__=='__main__':unittest.main()
