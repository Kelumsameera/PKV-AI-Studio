# PKV Sinhala Whisper Kaggle pilot
Notebook: notebooks/kaggle_sinhala_whisper_slr52.ipynb
Source: https://openslr.org/52/ (185K utterances total, CC BY-SA 4.0; one archive ~915 MB). Original source only. Prepare a bounded speaker-disjoint subset, canonical PCM and exact normalized transcript duplicate checks, Sinhala text filtering. It is not a production dataset audit. ShareAlike distribution applicability to exported weights requires review.
1. Sign in on Kaggle; verify account if GPU access requires it. Check actual free quota.
2. Create private notebook, File > Import Notebook, choose this .ipynb. Set GPU and Internet on. Do not attach paid services.
3. Run all. Model is Whisper small, encoder frozen, decoder fine-tuned, effective batch 4, 30 steps. Baseline/test WER and CER against same held-out sample; 32 clips only, not a release benchmark.
4. Every 10 steps checkpoint; retain latest two. Save private output and stop session. For resume attach prior private notebook output, set RESUME_DIR and STEPS higher than checkpoint. Exact hashes and model revision are checked.
5. Use export-step-N after reviewing metrics; candidate not automatically deployed. Avoid rehosting dataset or publishing model until release license is reviewed.
Local tests used generated WAVs; actual archive structure, download and CUDA training remain to be verified in Kaggle. No cloud training launched until authenticated.
