/**
 * CathLabAudio - Web Audio API synthesizer tuned for iPhone & desktop speakers.
 * Handles iOS Safari AudioContext unlock, audioSession='playback' (plays even
 * with silent switch), interrupted-state auto-resume, and crisp cath-lab acoustics:
 * - Pulse-oximeter R-wave beep (pitch tracks SpO2; distinct ectopy alarm on PVC)
 * - Audible C-arm fluoroscopy pedal hum (harmonic-rich for phone speakers)
 * - Contrast bolus hydraulic injection whoosh
 * - Vacuum aspiration pump + turbulent suction + clot-chunk "gulp" pops
 * - Wire/Catheter toggle click, clot-lock tone, whip tick, reperfusion chime
 */
export class CathLabAudio {
  constructor() {
    this.ctx = null;
    this.master = null;
    this.enabled = true;
    this.initialized = false;
    this.unlocked = false;

    // Continuous nodes (vacuum aspiration loop only; wire/catheter advance is silent)
    this.aspMasterGain = null;
    this.aspBand = null;
    this.aspMotor = null;
    this._silentUnlockEl = null;
  }

  /**
   * Call directly inside ANY user gesture (touchstart, pointerdown, click, keydown).
   * Safely creates, resumes, and unlocks Web Audio on iOS Safari & Chrome.
   */
  unlock() {
    // iOS 17+ Safari: switch audioSession from 'ambient' to 'playback' so game
    // audio works reliably on iPhone even when the hardware ringer switch is silent!
    try {
      if (navigator.audioSession && navigator.audioSession.type !== 'playback') {
        navigator.audioSession.type = 'playback';
      }
    } catch (_) {}

    if (!this.initialized) {
      this._buildGraph();
    }

    if (this.ctx && this.ctx.state !== 'running') {
      this.ctx.resume().catch(() => {});
    }

    // Play a 1-sample silent buffer + silent WAV <audio> prime so iOS WebKit
    // unlocks audio hardware reliably (even if silent switch is toggled)
    if (this.ctx && !this.unlocked) {
      try {
        const buf = this.ctx.createBuffer(1, 1, this.ctx.sampleRate);
        const src = this.ctx.createBufferSource();
        src.buffer = buf;
        src.connect(this.ctx.destination);
        src.start(0);
        this.unlocked = true;
      } catch (_) {}
    }

    if (!this._silentUnlockEl && typeof Audio !== 'undefined') {
      try {
        // Minimal 1-sample silent PCM WAV data URI
        const el = new Audio(
          'data:audio/wav;base64,UklGRigAAABXQVZFZm10IBIAAAABAAEARKwAAIhYAQACABAAAABkYXRhAgAAAAEA'
        );
        el.setAttribute('playsinline', '');
        el.volume = 0.01;
        el.play().catch(() => {});
        this._silentUnlockEl = el;
      } catch (_) {}
    }
  }

  // Alias kept for compatibility
  init() {
    this.unlock();
  }

  _buildGraph() {
    const AudioCtx = window.AudioContext || window.webkitAudioContext;
    if (!AudioCtx) return;

    this.ctx = new AudioCtx();
    this.initialized = true;

    // Master limiter/compressor so mobile speakers sound crisp without clipping
    const comp = this.ctx.createDynamicsCompressor();
    comp.threshold.value = -10;
    comp.knee.value = 12;
    comp.ratio.value = 4;
    comp.attack.value = 0.004;
    comp.release.value = 0.12;

    const master = this.ctx.createGain();
    master.gain.value = 0.92;
    master.connect(comp);
    comp.connect(this.ctx.destination);
    this.master = master;

    // 1. Vacuum Aspiration Suction Loop (pulsating vacuum pump + turbulent fluid hiss)
    const bufferSize = this.ctx.sampleRate * 2;
    const noiseBuffer = this.ctx.createBuffer(1, bufferSize, this.ctx.sampleRate);
    const data = noiseBuffer.getChannelData(0);
    for (let i = 0; i < bufferSize; i++) {
      data[i] = Math.random() * 2 - 1;
    }

    const noiseSrc = this.ctx.createBufferSource();
    noiseSrc.buffer = noiseBuffer;
    noiseSrc.loop = true;

    const aspBand = this.ctx.createBiquadFilter();
    aspBand.type = 'bandpass';
    aspBand.frequency.value = 880;
    aspBand.Q.value = 1.6;

    const aspMotor = this.ctx.createOscillator();
    aspMotor.type = 'sawtooth';
    aspMotor.frequency.value = 165;

    const aspMotorFilter = this.ctx.createBiquadFilter();
    aspMotorFilter.type = 'lowpass';
    aspMotorFilter.frequency.value = 460;

    const aspMotorGain = this.ctx.createGain();
    aspMotorGain.gain.value = 0.34;

    // Rhythmic vacuum pump flutter (11 Hz)
    const aspLfo = this.ctx.createOscillator();
    aspLfo.frequency.value = 11.0;
    const aspLfoGain = this.ctx.createGain();
    aspLfoGain.gain.value = 280;
    aspLfo.connect(aspLfoGain);
    aspLfoGain.connect(aspBand.frequency);

    const aspMaster = this.ctx.createGain();
    aspMaster.gain.value = 0.0;

    noiseSrc.connect(aspBand);
    aspBand.connect(aspMaster);
    aspMotor.connect(aspMotorFilter);
    aspMotorFilter.connect(aspMotorGain);
    aspMotorGain.connect(aspMaster);
    aspMaster.connect(this.master);

    noiseSrc.start();
    aspMotor.start();
    aspLfo.start();

    this.aspMasterGain = aspMaster;
    this.aspBand = aspBand;
    this.aspMotor = aspMotor;
  }

  _ready() {
    if (!this.enabled || !this.ctx || !this.master) return false;
    if (this.ctx.state !== 'running') {
      this.ctx.resume().catch(() => {});
      return false;
    }
    return true;
  }

  setEnabled(enabled) {
    this.enabled = enabled;
    if (!enabled && this.ctx) {
      const now = this.ctx.currentTime;
      if (this.aspMasterGain) this.aspMasterGain.gain.setTargetAtTime(0, now, 0.03);
    } else if (enabled) {
      this.unlock();
    }
  }

  /** Crisp cath-lab pulse-oximeter R-wave beep */
  playHeartbeat(spo2 = 90, isPVC = false) {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;

    if (isPVC) {
      // Distinct premature ectopic arrhythmia double-tone alarm
      const osc = this.ctx.createOscillator();
      const gain = this.ctx.createGain();
      osc.type = 'sawtooth';
      osc.frequency.setValueAtTime(510, now);
      osc.frequency.exponentialRampToValueAtTime(300, now + 0.16);

      const filt = this.ctx.createBiquadFilter();
      filt.type = 'lowpass';
      filt.frequency.value = 1200;

      gain.gain.setValueAtTime(0.001, now);
      gain.gain.linearRampToValueAtTime(0.24, now + 0.012);
      gain.gain.exponentialRampToValueAtTime(0.001, now + 0.19);

      osc.connect(filt);
      filt.connect(gain);
      gain.connect(this.master);
      osc.start(now);
      osc.stop(now + 0.21);
      return;
    }

    // Standard pulse-ox pitch scales cleanly with SpO2 (88% -> ~640 Hz, 99% -> ~860 Hz)
    const freq = 600 + Math.max(0, Math.min(15, spo2 - 85)) * 18;
    const osc = this.ctx.createOscillator();
    const gain = this.ctx.createGain();
    osc.type = 'sine';
    osc.frequency.setValueAtTime(freq, now);

    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.linearRampToValueAtTime(0.14, now + 0.007);
    gain.gain.exponentialRampToValueAtTime(0.0008, now + 0.095);

    osc.connect(gain);
    gain.connect(this.master);
    osc.start(now);
    osc.stop(now + 0.11);
  }

  /** Intentionally silent — no hum/sound effect when advancing wire or catheter */
  setFluoroPedal() {}

  /** Control vacuum aspiration suction intensity (0..1) */
  setAspiration(level) {
    if (!this.ctx || !this.aspMasterGain) return;
    const now = this.ctx.currentTime;
    const lvl = Math.max(0, Math.min(1, level));
    const target = this.enabled && this.ctx.state === 'running' ? lvl * 0.36 : 0.0;
    this.aspMasterGain.gain.setTargetAtTime(target, now, 0.035);
    if (this.aspMotor && lvl > 0) {
      this.aspMotor.frequency.setTargetAtTime(135 + lvl * 85, now, 0.05);
    }
  }

  /** High-pressure cath-lab DSA Power Injector roar + 6 FPS cine-frame capture ticks */
  playDSARun() {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    const dur = 2.35;

    // 1. High-flow power-injector hydraulic jet sweep
    const bufferSize = Math.floor(this.ctx.sampleRate * dur);
    const buf = this.ctx.createBuffer(1, bufferSize, this.ctx.sampleRate);
    const ch = buf.getChannelData(0);
    for (let i = 0; i < bufferSize; i++) {
      const env = Math.sin(Math.min(1, i / (bufferSize * 0.14)) * (Math.PI / 2)) *
        Math.pow(1 - Math.max(0, (i / bufferSize - 0.65) / 0.35), 1.4);
      ch[i] = (Math.random() * 2 - 1) * env;
    }

    const src = this.ctx.createBufferSource();
    src.buffer = buf;

    const filter = this.ctx.createBiquadFilter();
    filter.type = 'bandpass';
    filter.frequency.setValueAtTime(1550, now);
    filter.frequency.exponentialRampToValueAtTime(480, now + dur);
    filter.Q.value = 1.0;

    const gain = this.ctx.createGain();
    gain.gain.setValueAtTime(0.001, now);
    gain.gain.linearRampToValueAtTime(0.36, now + 0.1);
    gain.gain.exponentialRampToValueAtTime(0.001, now + dur);

    src.connect(filter);
    filter.connect(gain);
    gain.connect(this.master);
    src.start(now);

    // 2. Authentic 6 FPS DSA X-ray cine-frame acquisition ticks
    for (let k = 0; k < 14; k++) {
      const t = now + k * 0.165;
      const osc = this.ctx.createOscillator();
      const g = this.ctx.createGain();
      osc.type = 'square';
      osc.frequency.setValueAtTime(k === 0 ? 1150 : 880, t);
      g.gain.setValueAtTime(0.0001, t);
      g.gain.linearRampToValueAtTime(0.055, t + 0.004);
      g.gain.exponentialRampToValueAtTime(0.0008, t + 0.032);
      osc.connect(g);
      g.connect(this.master);
      osc.start(t);
      osc.stop(t + 0.036);
    }
  }

  /** Fun wet vacuum "thlup / gulp" pop when thrombus chunks enter the 24F catheter */
  playClotGulp(progress = 0.5) {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    const osc = this.ctx.createOscillator();
    const gain = this.ctx.createGain();
    osc.type = 'triangle';
    const base = 260 + progress * 220 + Math.random() * 60;
    osc.frequency.setValueAtTime(base * 0.65, now);
    osc.frequency.exponentialRampToValueAtTime(base * 1.55, now + 0.065);

    gain.gain.setValueAtTime(0.001, now);
    gain.gain.linearRampToValueAtTime(0.22, now + 0.012);
    gain.gain.exponentialRampToValueAtTime(0.001, now + 0.08);

    osc.connect(gain);
    gain.connect(this.master);
    osc.start(now);
    osc.stop(now + 0.085);
  }

  /** Contrast bolus hydraulic injection whoosh */
  playContrastPuff() {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    const dur = 0.52;
    const bufferSize = Math.floor(this.ctx.sampleRate * dur);
    const buf = this.ctx.createBuffer(1, bufferSize, this.ctx.sampleRate);
    const ch = buf.getChannelData(0);
    for (let i = 0; i < bufferSize; i++) {
      ch[i] = (Math.random() * 2 - 1) * Math.sin((i / bufferSize) * Math.PI);
    }

    const src = this.ctx.createBufferSource();
    src.buffer = buf;

    const filter = this.ctx.createBiquadFilter();
    filter.type = 'bandpass';
    filter.frequency.setValueAtTime(1350, now);
    filter.frequency.exponentialRampToValueAtTime(380, now + dur);
    filter.Q.value = 1.1;

    const gain = this.ctx.createGain();
    gain.gain.setValueAtTime(0.001, now);
    gain.gain.linearRampToValueAtTime(0.32, now + 0.06);
    gain.gain.exponentialRampToValueAtTime(0.001, now + dur);

    src.connect(filter);
    filter.connect(gain);
    gain.connect(this.master);
    src.start(now);
  }

  /** Subtle mechanical detent click when switching WIRE/CATH or locking onto clot */
  playDeviceClick(isCatheter = false) {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    const osc = this.ctx.createOscillator();
    const gain = this.ctx.createGain();
    osc.type = 'sine';
    osc.frequency.setValueAtTime(isCatheter ? 480 : 720, now);
    osc.frequency.exponentialRampToValueAtTime(isCatheter ? 340 : 940, now + 0.04);
    gain.gain.setValueAtTime(0.001, now);
    gain.gain.linearRampToValueAtTime(0.14, now + 0.005);
    gain.gain.exponentialRampToValueAtTime(0.001, now + 0.048);
    osc.connect(gain);
    gain.connect(this.master);
    osc.start(now);
    osc.stop(now + 0.055);
  }

  /** Satisfying double-chirp when 24F catheter engages the thrombus face */
  playClotLock() {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    [587.33, 880.0].forEach((freq, i) => {
      const t = now + i * 0.075;
      const osc = this.ctx.createOscillator();
      const gain = this.ctx.createGain();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(freq, t);
      gain.gain.setValueAtTime(0.001, t);
      gain.gain.linearRampToValueAtTime(0.18, t + 0.01);
      gain.gain.exponentialRampToValueAtTime(0.001, t + 0.14);
      osc.connect(gain);
      gain.connect(this.master);
      osc.start(t);
      osc.stop(t + 0.15);
    });
  }

  /** Snap/warning when catheter prolapses or whips */
  playWhipTick() {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    const osc = this.ctx.createOscillator();
    const gain = this.ctx.createGain();
    osc.type = 'triangle';
    osc.frequency.setValueAtTime(340, now);
    osc.frequency.exponentialRampToValueAtTime(150, now + 0.07);
    gain.gain.setValueAtTime(0.16, now);
    gain.gain.exponentialRampToValueAtTime(0.001, now + 0.075);
    osc.connect(gain);
    gain.connect(this.master);
    osc.start(now);
    osc.stop(now + 0.08);
  }

  /** Bright clinical harmonic chime upon distal reperfusion */
  playReperfusionChime() {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    const notes = [523.25, 659.25, 783.99, 1046.5]; // C5 E5 G5 C6
    notes.forEach((freq, idx) => {
      const t = now + idx * 0.105;
      const osc = this.ctx.createOscillator();
      const gain = this.ctx.createGain();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(freq, t);
      gain.gain.setValueAtTime(0.001, t);
      gain.gain.linearRampToValueAtTime(0.22, t + 0.018);
      gain.gain.exponentialRampToValueAtTime(0.001, t + 0.58);
      osc.connect(gain);
      gain.connect(this.master);
      osc.start(t);
      osc.stop(t + 0.62);
    });
  }

  /** Complication / perforation alarm */
  playComplicationAlarm() {
    if (!this._ready()) return;
    const now = this.ctx.currentTime;
    for (let i = 0; i < 3; i++) {
      const t = now + i * 0.19;
      const osc = this.ctx.createOscillator();
      const gain = this.ctx.createGain();
      osc.type = 'sawtooth';
      osc.frequency.setValueAtTime(580, t);
      gain.gain.setValueAtTime(0.18, t);
      gain.gain.exponentialRampToValueAtTime(0.001, t + 0.14);
      osc.connect(gain);
      gain.connect(this.master);
      osc.start(t);
      osc.stop(t + 0.16);
    }
  }
}
