# UC-12 — Free browser voice agent (no Gemini key)

## Target user & setting
Demo / local dev without `GEMINI_API_KEY`. Uses the **browser Web Speech API** (Chrome/Edge) for STT + TTS; RippleOps `text_turn` still grounds answers and actions in the graph.

## Operational friction
Gemini Live is the production voice path but needs a paid/cloud key. Teams still need a hands-free mic demo for plant scripts.

## Goal
Speak UC-01 lines into the mic → free STT → `POST /api/turn` → graph/actions → free TTS speaks `spoken_text`. Same propose → confirm safety.

## Spoken script
Same as [UC-01](./UC-01-plant-compressor-seal.md). Prefer lang `te-IN` or `hi-IN` in the UI dropdown.

## Action execution path
Browser STT → gateway `/api/turn` → voice `text_turn` runner → graph search / inventory / propose / confirm → browser TTS.

## How to run
```bash
./dev.sh
open http://127.0.0.1:5173   # Chrome/Edge; allow mic
```
Leave `VITE_API_BASE` empty (default) so the UI calls `/api/*` through the Vite proxy — required for IDE / remote browsers that cannot reach `:8080` directly.

1. Allow microphone.
2. Set **STT/TTS lang** (te-IN / hi-IN / en-IN).
3. Click **Hold-free mic turn** and speak a demo line — or **Run full plant demo** (scripted text + optional free TTS).
4. Use **Mic interrupt** mid-flow for barge-in simulation (new recognition session).

## Success criteria
- [ ] Mic transcript appears in the textarea
- [ ] Agent reply spoken via free TTS when checkbox on
- [ ] Full plant demo creates WO only after confirm turn
- [ ] Works with empty `GEMINI_API_KEY` / `RIPPLEOPS_VOICE_MODE=text_turn`

## Limits vs Gemini Live
- Browser STT quality for Telugu/Hinglish varies by OS language pack.
- No true duplex barge-in into streaming audio (recognition is turn-based).
- Production path remains `live_audio` + `GEMINI_API_KEY`.
