# Dataset manifest format — JSON Lines
Each line is a separate JSON object. Include split (train, validation, test), group (speaker/source session/video, exclusive to a split), and rights="commercial-authorized" only after verifying actual permission. Maintain separate consent/license evidence. These examples show shape, not a real usable dataset.
- whisper: {"split":"train","group":"speaker-001","rights":"commercial-authorized","path":"audio/001.wav","text":"ආයුබෝවන්"}
  Use clean Sinhala audio/transcript pairs under 30 seconds, WAV recommended. Avoid the same speaker across splits.
- copilot: {"split":"train","group":"template-001","rights":"commercial-authorized","prompt":"Add Sinhala captions","duration":30,"answer":{"actions":[{"op":"caption","language":"si"}]}}
  Validate all plans, vary examples, include held-out prompt styles and language.
- smartcut: {"split":"train","group":"video-001","rights":"commercial-authorized","features":[0.2,0.8,0.4,0.1],"label":1}
  Four normalized features: motion, speech fraction, audio RMS, scene change; 1=keep, 0=cut. Feature extraction from actual clips is not implemented; supply prepared features. Both classes required in train. Synthetic test accuracy is not a production quality measure.
- detection: {"split":"train","group":"shoot-001","rights":"commercial-authorized","path":"images/001.jpg","boxes":[{"bbox":[10,20,50,60],"category_id":0}]}
  COCO xywh pixel boxes; contiguous class IDs starting at zero. Keep an external label map. Avoid near-duplicate video frames across splits. Model output needs this label map to display trained class names.
The validator checks paths, exact file hashes, source-group leakage, required fields and numeric ranges, not consent authenticity, semantic labels or near-duplicates. Each dataset needs all three nonempty splits.

## Evaluation gates
Whisper: Sinhala word and character error rates on held-out speakers; listen for names and timestamps.
Copilot: validation/test loss; generated-plan validity and exact match; manually inspect editing intent.
DETR: held-out mAP and loss; inspect false positives by class.
Smartcut: held-out accuracy and F1; review lost speech and unhelpful cuts.
Retain base revisions, dependency versions and export hashes. Set release thresholds after measuring baseline and user requirements.
