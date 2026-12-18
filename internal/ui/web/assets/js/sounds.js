// Background sounds (like iOS "Background Sounds"): procedurally generated,
// seamlessly looping noise played with the Web Audio API.

const SECONDS = 8;

function white() { return Math.random() * 2 - 1; }

function generate(kind, sampleRate) {
  const n = Math.floor(sampleRate * SECONDS);
  const fade = Math.floor(sampleRate * 0.5);
  const raw = new Float32Array(n + fade);
  let b0 = 0, b1 = 0, b2 = 0, b3 = 0, b4 = 0, b5 = 0, b6 = 0, brown = 0, drop = 0;
  for (let i = 0; i < raw.length; i++) {
    const w = white();
    // Pink noise (Paul Kellet's refined filter).
    b0 = 0.99886 * b0 + w * 0.0555179;
    b1 = 0.99332 * b1 + w * 0.0750759;
    b2 = 0.96900 * b2 + w * 0.1538520;
    b3 = 0.86650 * b3 + w * 0.3104856;
    b4 = 0.55000 * b4 + w * 0.5329522;
    b5 = -0.7616 * b5 - w * 0.0168980;
    const pink = (b0 + b1 + b2 + b3 + b4 + b5 + b6 + w * 0.5362) * 0.11;
    b6 = w * 0.115926;
    brown = (brown + 0.02 * w) / 1.02;
    const t = i / sampleRate;
    let v;
    switch (kind) {
      case 'bright':
        v = w * 0.28;
        break;
      case 'dark':
        v = brown * 3.2;
        break;
      case 'ocean': {
        const swell = 0.55 + 0.45 * Math.sin((2 * Math.PI * t) / SECONDS - Math.PI / 2);
        v = (brown * 3.0 + pink * 0.35) * (0.25 + 0.75 * swell * swell);
        break;
      }
      case 'rain': {
        if (Math.random() < 0.0009) drop = 0.6 + Math.random() * 0.4;
        drop *= 0.992;
        v = pink * 0.75 + w * drop * 0.18;
        break;
      }
      case 'stream': {
        const ripple = 0.8 + 0.2 * Math.sin(2 * Math.PI * t * 0.5) * Math.sin(2 * Math.PI * t * 0.125);
        v = (pink * 0.6 + brown * 1.6) * ripple;
        break;
      }
      default: // balanced
        v = pink * 0.9;
    }
    raw[i] = v;
  }
  // Seamless loop: cross-fade the tail into the head.
  const out = new Float32Array(n);
  for (let i = 0; i < n; i++) out[i] = raw[i];
  for (let i = 0; i < fade; i++) {
    const a = i / fade;
    out[i] = raw[i] * a + raw[n + i] * (1 - a);
  }
  return out;
}

export const SOUND_KINDS = ['balanced', 'bright', 'dark', 'ocean', 'rain', 'stream'];

export class Sounds {
  constructor() {
    this.ctx = null;
    this.src = null;
    this.gain = null;
    this.cache = new Map();
    this.kind = 'balanced';
    this.volume = 0.35;
    this.playing = false;
  }

  _buffer(kind) {
    if (!this.cache.has(kind)) {
      const ctx = this.ctx;
      const buf = ctx.createBuffer(2, Math.floor(ctx.sampleRate * SECONDS), ctx.sampleRate);
      buf.copyToChannel(generate(kind, ctx.sampleRate), 0);
      buf.copyToChannel(generate(kind, ctx.sampleRate), 1);
      this.cache.set(kind, buf);
    }
    return this.cache.get(kind);
  }

  async play(kind = this.kind) {
    this.kind = kind;
    if (!this.ctx) {
      this.ctx = new (window.AudioContext || window.webkitAudioContext)();
      this.gain = this.ctx.createGain();
      this.gain.gain.value = 0;
      this.gain.connect(this.ctx.destination);
    }
    await this.ctx.resume();
    const old = this.src;
    const src = this.ctx.createBufferSource();
    src.buffer = this._buffer(kind);
    src.loop = true;
    src.connect(this.gain);
    src.start();
    this.src = src;
    const now = this.ctx.currentTime;
    this.gain.gain.cancelScheduledValues(now);
    this.gain.gain.setTargetAtTime(this.volume, now, 0.25);
    if (old) setTimeout(() => { try { old.stop(); } catch { /* already stopped */ } }, 60);
    this.playing = true;
  }

  stop() {
    if (!this.ctx || !this.src) return;
    const src = this.src;
    const now = this.ctx.currentTime;
    this.gain.gain.cancelScheduledValues(now);
    this.gain.gain.setTargetAtTime(0, now, 0.15);
    setTimeout(() => { try { src.stop(); } catch { /* already stopped */ } }, 700);
    this.src = null;
    this.playing = false;
  }

  setVolume(v) {
    this.volume = v;
    if (this.ctx && this.playing) this.gain.gain.setTargetAtTime(v, this.ctx.currentTime, 0.1);
  }
}

// Live Listen: plays this device's microphone into the headphones, like
// Apple's Live Listen (which uses the iPhone's microphone).
export class LiveListen {
  constructor() {
    this.ctx = null;
    this.stream = null;
    this.gain = null;
    this.volume = 1;
    this.active = false;
  }

  async start() {
    if (this.active) return;
    this.stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: false, noiseSuppression: true, autoGainControl: true },
      video: false,
    });
    this.ctx = new (window.AudioContext || window.webkitAudioContext)({ latencyHint: 'interactive' });
    const src = this.ctx.createMediaStreamSource(this.stream);
    this.gain = this.ctx.createGain();
    this.gain.gain.value = this.volume;
    src.connect(this.gain).connect(this.ctx.destination);
    await this.ctx.resume();
    this.active = true;
  }

  stop() {
    this.stream?.getTracks().forEach((t) => t.stop());
    this.ctx?.close();
    this.stream = null;
    this.ctx = null;
    this.active = false;
  }

  setVolume(v) {
    this.volume = v;
    if (this.gain) this.gain.gain.setTargetAtTime(v, this.ctx.currentTime, 0.05);
  }
}
