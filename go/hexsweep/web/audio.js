(function () {
  class HexAudioEngine {
    constructor() {
      this.ctx = null;
      this.enabled = true;
      this.volume = 0.7;
    }

    configure(enabled, volume) {
      this.enabled = Boolean(enabled);
      if (typeof volume === "number" && !Number.isNaN(volume)) {
        this.volume = Math.max(0, Math.min(1, volume));
      }
    }

    ensureContext() {
      if (!this.enabled || this.volume <= 0.001) return null;
      const AudioCtx = window.AudioContext || window.webkitAudioContext;
      if (!AudioCtx) return null;
      if (!this.ctx) {
        this.ctx = new AudioCtx();
      }
      if (this.ctx.state === "suspended") {
        this.ctx.resume().catch(() => {});
      }
      return this.ctx;
    }

    play(eventName, extraCount) {
      if (!eventName || !this.enabled || this.volume <= 0.001) return;
      const ctx = this.ensureContext();
      if (!ctx) return;

      const t = ctx.currentTime;
      const v = this.volume;

      switch (eventName) {
        case "reveal":
          this._tone(ctx, t, "triangle", 520, 310, 0.048, 0.18 * v);
          break;
        case "cascade":
          this._cascade(ctx, t, v, extraCount || 6);
          break;
        case "chord":
          this._tone(ctx, t, "sine", 540, 720, 0.05, 0.16 * v);
          this._tone(ctx, t + 0.035, "triangle", 780, 920, 0.05, 0.12 * v);
          break;
        case "flag":
          this._tone(ctx, t, "triangle", 640, 940, 0.045, 0.19 * v);
          break;
        case "unflag":
          this._tone(ctx, t, "sine", 520, 330, 0.042, 0.15 * v);
          break;
        case "question":
          this._tone(ctx, t, "sine", 580, 640, 0.035, 0.13 * v);
          this._tone(ctx, t + 0.045, "sine", 740, 780, 0.035, 0.11 * v);
          break;
        case "win":
          this._winFanfare(ctx, t, v);
          break;
        case "lose":
          this._explosion(ctx, t, v);
          break;
        case "ui":
          this._tone(ctx, t, "sine", 620, 540, 0.024, 0.09 * v);
          break;
      }
    }

    _tone(ctx, startTime, type, freqStart, freqEnd, dur, peakGain) {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = type;
      osc.frequency.setValueAtTime(freqStart, startTime);
      osc.frequency.exponentialRampToValueAtTime(Math.max(20, freqEnd), startTime + dur);

      gain.gain.setValueAtTime(0.0001, startTime);
      gain.gain.linearRampToValueAtTime(peakGain, startTime + 0.006);
      gain.gain.exponentialRampToValueAtTime(0.0001, startTime + dur);

      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(startTime);
      osc.stop(startTime + dur + 0.01);
    }

    _cascade(ctx, t, v, count) {
      const notes = [440, 523.25, 587.33, 659.25, 783.99, 880];
      const steps = Math.min(notes.length, Math.max(3, Math.round(Math.log2(count + 2))));
      for (let i = 0; i < steps; i++) {
        const st = t + i * 0.028;
        this._tone(ctx, st, "sine", notes[i], notes[i] * 1.03, 0.065, 0.13 * v);
      }
    }

    _winFanfare(ctx, t, v) {
      const chord = [523.25, 659.25, 783.99, 1046.5, 1174.66];
      chord.forEach((freq, idx) => {
        const st = t + idx * 0.075;
        const dur = idx === chord.length - 1 ? 0.42 : 0.16;
        this._tone(ctx, st, "triangle", freq, freq * 1.005, dur, 0.18 * v);
      });
    }

    _explosion(ctx, t, v) {
      // Sub-bass impact thump
      this._tone(ctx, t, "sawtooth", 145, 32, 0.36, 0.34 * v);
      this._tone(ctx, t + 0.01, "sine", 95, 26, 0.42, 0.32 * v);

      // Filtered noise burst
      const sampleRate = ctx.sampleRate;
      const len = Math.floor(sampleRate * 0.38);
      const buf = ctx.createBuffer(1, len, sampleRate);
      const data = buf.getChannelData(0);
      for (let i = 0; i < len; i++) {
        data[i] = (Math.random() * 2 - 1) * Math.exp(-i / (sampleRate * 0.12));
      }

      const noise = ctx.createBufferSource();
      noise.buffer = buf;

      const filter = ctx.createBiquadFilter();
      filter.type = "lowpass";
      filter.frequency.setValueAtTime(1400, t);
      filter.frequency.exponentialRampToValueAtTime(140, t + 0.36);

      const gain = ctx.createGain();
      gain.gain.setValueAtTime(0.32 * v, t);
      gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.38);

      noise.connect(filter);
      filter.connect(gain);
      gain.connect(ctx.destination);
      noise.start(t);
      noise.stop(t + 0.39);
    }
  }

  window.HexAudio = new HexAudioEngine();
})();
