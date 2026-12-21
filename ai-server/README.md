# PKV AI Studio — Free-first AI starter (0.1.0)

මෙය existing Go/C++ project එක replace නොකර පසුව integrate කළ හැකි standalone module එකකි. Original repository එක GitHub connected search හෝ workspace එකෙන් හමු නොවූ නිසා original source audit/build සිදු කර නැත. කිසිදු existing file එකක් වෙනස් කර නැත.

## Windows development
Python 3.11/3.12 හා FFmpeg PATH එකට ස්ථාපනය කරන්න. PowerShell:

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements.txt
mkdir media
$env:PKV_MEDIA_ROOT = (Resolve-Path media).Path
$env:PKV_API_TOKEN = [guid]::NewGuid().ToString("N")
.\.venv\Scripts\python.exe -m uvicorn pkv_ai.api:app --host 127.0.0.1 --port 8000
```

Put a user-authorized file in media/. In another terminal use the same token:
```powershell
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8000/v1/analyze -Headers @{Authorization="Bearer YOUR_TOKEN"} -ContentType application/json -Body '{"kind":"silence","asset":"sample.wav"}'
```
Open http://127.0.0.1:8000/docs for OpenAPI. Dockerfile is CPU base only.
To activate pretrained models install requirements-gpu.txt in a suitable isolated environment (PyTorch CPU/CUDA installation varies by device). The model-enabled API loads weights on demand from Hugging Face and requires initial downloads and enough free disk/RAM. This is not an internet-facing production service. Do not expose publicly; add HTTPS, per-user isolation, queue, upload quotas, cancellation, monitoring before doing so.

## Training on free Kaggle or Colab
1. Upload ZIP and approved manifest + media. Choose a free GPU runtime (smartcut uses CPU).
2. Open the corresponding notebook in notebooks/. Set PROJECT_ZIP, DATASET_MANIFEST, OUTPUT. Kaggle uses /kaggle/input and /kaggle/working; Colab uses /content or explicitly mounted Drive. Do not select paid compute. Internet may require Kaggle account verification.
3. Run cells. First run uses 100 optimizer steps; change only after checking available quota. Save full checkpoint directories before expiry (Kaggle save output or download; Google Drive optionally). If session expires, restore full output directory then RESUME=True and increase STEPS. Use a unique VERSION on later exports; a version is immutable. No automatic upload or billing.
4. Use metrics.json and the registry manifest to review the candidate. Export contains saved model/processor or LoRA adapter; keep the base model for LoRA. Registry hashes verify file integrity, not accuracy or license eligibility. No automatic deployment of candidates.
5. Production inference on GPU is separate from training. Free notebooks are not permanent API servers.

## Editor integration
Request JSON to POST /v1/analyze with Bearer token. Accepted kinds: silence, scene, whisper, detection, copilot. Assets are relative paths under configured media root; copilot takes prompt and duration. Use shared local media directory for first integration. Return results are advisory; Go must independently validate against actual timeline duration, project bounds, and current timeline revision, then offer preview/apply/undo. Never execute text from a model. API contract is provisional until original Go command schema is inspected.
Whisper returns segments in seconds (final end may be null); scene/silence return suggested timestamps; detection returns bounding boxes for an image; copilot returns validated actions. No timeline edits are applied by this module. Trained candidates are exported but loading them into the API is a future integration step.

## Tests and limits
`python -m unittest discover -s tests -v`
Real FFmpeg synthetic media tests + NumPy logistic model training/resume; no real customer datasets or real pretrained weights downloaded. GPU notebooks are syntax checked only. Dependencies, GPU memory fit, WER/mAP and real fine-tuning must be tested in an actual free notebook. No cloud jobs were submitted.
See docs/DATASETS.md and docs/LICENSES.md.

## Integration with the existing PKV AI Studio repository
The Go assistant already supports OpenAI-compatible SSE. In Tools → AI providers choose OpenAI or compatible, set endpoint to http://127.0.0.1:8000/v1, model to Qwen/Qwen2.5-1.5B-Instruct, and API key to your PKV_API_TOKEN. Do not use the default paid endpoint. Start Python manually and set PKV_ALLOW_MODEL_DOWNLOAD=1 only when you explicitly want the initial model download; unset it after caching. The Python bridge returns generated text in SSE format; it is buffered, not live token streaming. The existing Go assistant supplies its authoritative operation schemas, performs dry run and requires approval. The experimental simple copilot training schema is not yet the Go operation schema; its LoRA exports are not served by the compatibility bridge. No edits or renderer files are modified.

For source-relative local Sinhala subtitles, install requirements-caption.txt; run:
```powershell
python -m pkv_ai.captions sample.mp4 sample.srt --language si --allow-download
pkv-video captions import demo.json sample.srt
```
Use --allow-download only for initial approved download; omit thereafter. The tool never overwrites existing SRT files. Import assumes source timestamps equal timeline timestamps (untrimmed source at timeline zero). For edited projects export the composed audio first or manually align captions.

This branch was reviewed through GitHub file access. The shell clone was unavailable due to certificate validation, so Go/C++/frontend builds and real desktop provider interaction were not performed. Python SSE response is tested with a controlled generated response; actual weights and speech model are not exercised.
