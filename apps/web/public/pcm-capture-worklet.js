// Captures microphone audio, resamples it to 16 kHz mono and posts 20 ms PCM16 frames to the main thread.
// Runs in the audio rendering thread; kept dependency-free so it can be served as a plain static file.
class PcmCapture extends AudioWorkletProcessor {
  constructor() {
    super();
    this.ratio = sampleRate / 16000; // input samples per output sample
    this.t = 0; // fractional read position carried between blocks
    this.prev = 0; // last input sample of the previous block
    this.frame = new Int16Array(320); // 20 ms at 16 kHz
    this.n = 0;
    this.sumSq = 0;
  }

  push(sample) {
    const s = Math.max(-1, Math.min(1, sample));
    this.frame[this.n++] = s < 0 ? s * 0x8000 : s * 0x7fff;
    this.sumSq += s * s;
    if (this.n === this.frame.length) {
      const rms = Math.sqrt(this.sumSq / this.n);
      const buf = this.frame.buffer.slice(0);
      this.port.postMessage({ pcm: buf, rms }, [buf]);
      this.n = 0;
      this.sumSq = 0;
    }
  }

  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (!ch || ch.length === 0) return true;
    let t = this.t;
    // Linear interpolation; needs ch[i0 + 1], so stop one sample short and carry the remainder.
    while (t + 1 < ch.length) {
      const i0 = Math.floor(t);
      const f = t - i0;
      const a = i0 < 0 ? this.prev : ch[i0];
      const b = ch[i0 + 1];
      this.push(a + (b - a) * f);
      t += this.ratio;
    }
    this.t = t - ch.length;
    this.prev = ch[ch.length - 1];
    return true;
  }
}

registerProcessor("pcm-capture", PcmCapture);
