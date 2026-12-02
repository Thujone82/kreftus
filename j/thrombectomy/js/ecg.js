/**
 * ECGMonitor - Real-time physiological Lead II ECG + Cardiac Cycle driver.
 * Drives both the HUD oscilloscope trace AND the mechanical contraction
 * phase of the heart silhouette, tricuspid valve, and pulmonary valve.
 */
export class ECGMonitor {
  constructor(canvas, audio) {
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d');
    this.audio = audio;

    this.sampleCount = 180;
    this.samples = new Float32Array(this.sampleCount);
    this.pvcFlags = new Uint8Array(this.sampleCount);
    this.writeIndex = 0;
    this.sampleAccum = 0;
    this.sampleRate = 75; // samples/sec across ECG strip

    this.reset();
  }

  reset() {
    this.samples.fill(0);
    this.pvcFlags.fill(0);
    this.writeIndex = 0;
    this.sampleAccum = 0;

    this.heartRate = 88;
    this.targetHeartRate = 88;
    this.spo2 = 89;
    this.targetSpo2 = 89;
    this.mpap = 42;
    this.targetMpap = 42;

    this.phase = 0; // 0..1 within current cardiac cycle
    this.rWavePlayed = false;
    this.pvcActive = false;
    this.pvcTimer = 0;
    this.pvcCooldown = 0;
    this.pvcCount = 0;
    this.pvcAlarmTimer = 0;
    this.compensatoryPause = 0;

    // Mechanical cardiac values exported to renderer & physics:
    this.systole = 0;          // 0 (relaxed diastole) -> 1 (peak systolic squeeze)
    this.tricuspidOpen = 1;    // 1 open in diastole, 0 closed in systole
    this.pulmonaryOpen = 0;    // 1 open in systole, 0 closed in diastole
  }

  /** Trigger a Premature Ventricular Contraction (PVC) due to RV myocardial irritation */
  triggerPVC() {
    if (this.pvcCooldown > 0) return false;
    this.pvcActive = true;
    this.pvcTimer = 0;
    this.pvcCooldown = 0.65;
    this.pvcAlarmTimer = 1.6;
    this.pvcCount += 1;
    this.compensatoryPause = 0.32;
    this.audio.playHeartbeat(this.spo2, true);
    return true;
  }

  setPhysiologyTargets({ heartRate, spo2, mpap }) {
    if (heartRate !== undefined) this.targetHeartRate = heartRate;
    if (spo2 !== undefined) this.targetSpo2 = spo2;
    if (mpap !== undefined) this.targetMpap = mpap;
  }

  /** Evaluate Lead II voltage at cardiac phase p (0..1) */
  _normalWave(p) {
    // P wave around 0.14
    const pWave = 0.16 * Math.exp(-Math.pow((p - 0.14) / 0.032, 2));
    // Q dip at 0.255
    const qWave = -0.14 * Math.exp(-Math.pow((p - 0.255) / 0.011, 2));
    // Sharp R spike at 0.285
    const rWave = 1.05 * Math.exp(-Math.pow((p - 0.285) / 0.014, 2));
    // S trough at 0.315
    const sWave = -0.28 * Math.exp(-Math.pow((p - 0.315) / 0.014, 2));
    // T wave around 0.50
    const tWave = 0.28 * Math.exp(-Math.pow((p - 0.50) / 0.055, 2));
    return pWave + qWave + rWave + sWave + tWave;
  }

  /** Wide bizarre ectopic PVC morphology (t in 0..0.38s) */
  _pvcWave(t) {
    const u = t / 0.38;
    if (u < 0 || u > 1) return 0;
    const up = 1.25 * Math.exp(-Math.pow((u - 0.25) / 0.11, 2));
    const down = -0.95 * Math.exp(-Math.pow((u - 0.58) / 0.15, 2));
    return up + down;
  }

  update(dt) {
    // Smooth hemodynamic transitions
    this.heartRate += (this.targetHeartRate - this.heartRate) * Math.min(1, dt * 1.8);
    this.spo2 += (this.targetSpo2 - this.spo2) * Math.min(1, dt * 1.1);
    this.mpap += (this.targetMpap - this.mpap) * Math.min(1, dt * 1.1);

    if (this.pvcCooldown > 0) this.pvcCooldown = Math.max(0, this.pvcCooldown - dt);
    if (this.pvcAlarmTimer > 0) this.pvcAlarmTimer = Math.max(0, this.pvcAlarmTimer - dt);

    const beatsPerSec = this.heartRate / 60;
    let currentVoltage = 0;
    let isPvcSample = 0;

    if (this.pvcActive) {
      this.pvcTimer += dt;
      currentVoltage = this._pvcWave(this.pvcTimer);
      isPvcSample = 1;
      // Ectopic contraction spasm
      this.systole = Math.max(0, Math.sin(Math.min(1, this.pvcTimer / 0.32) * Math.PI)) * 0.85;
      if (this.pvcTimer >= 0.38) {
        this.pvcActive = false;
        this.phase = 0.02;
        this.rWavePlayed = false;
      }
    } else if (this.compensatoryPause > 0) {
      this.compensatoryPause = Math.max(0, this.compensatoryPause - dt);
      currentVoltage = 0;
      this.systole *= Math.pow(0.05, dt);
    } else {
      const prevPhase = this.phase;
      this.phase += dt * beatsPerSec;
      if (this.phase >= 1) {
        this.phase -= 1;
        this.rWavePlayed = false;
      }
      if (!this.rWavePlayed && prevPhase < 0.285 && this.phase >= 0.285) {
        this.rWavePlayed = true;
        this.audio.playHeartbeat(this.spo2, false);
      }
      currentVoltage = this._normalWave(this.phase);

      // Mechanical ventricular systole follows QRS (phase 0.28 -> 0.56)
      if (this.phase >= 0.28 && this.phase <= 0.58) {
        const s = (this.phase - 0.28) / 0.30;
        this.systole = Math.sin(s * Math.PI);
      } else {
        this.systole = 0;
      }
    }

    // Tricuspid valve opens during ventricular diastole; Pulmonary valve opens during systole
    this.tricuspidOpen = Math.max(0.15, 1 - this.systole * 0.92);
    this.pulmonaryOpen = Math.max(0.12, this.systole * 0.95);

    // Push discrete samples to scrolling strip
    this.sampleAccum += dt * this.sampleRate;
    while (this.sampleAccum >= 1) {
      this.sampleAccum -= 1;
      this.samples[this.writeIndex] = currentVoltage + (Math.random() - 0.5) * 0.02;
      this.pvcFlags[this.writeIndex] = isPvcSample;
      this.writeIndex = (this.writeIndex + 1) % this.sampleCount;
    }

    this.draw();
  }

  draw() {
    const ctx = this.ctx;
    const w = this.canvas.width;
    const h = this.canvas.height;
    ctx.clearRect(0, 0, w, h);

    // Subtle ECG grid
    ctx.strokeStyle = 'rgba(56, 214, 168, 0.09)';
    ctx.lineWidth = 1;
    ctx.beginPath();
    for (let x = 0; x < w; x += 22) {
      ctx.moveTo(x, 0);
      ctx.lineTo(x, h);
    }
    ctx.moveTo(0, h * 0.65);
    ctx.lineTo(w, h * 0.65);
    ctx.stroke();

    // Sweeping oscilloscope trace (with blanking gap right after write head)
    const baseline = h * 0.66;
    const amp = h * 0.52;
    const gap = 8;

    ctx.lineWidth = 1.75;
    ctx.lineJoin = 'round';

    for (let i = 1; i < this.sampleCount; i++) {
      const distAhead = (i - this.writeIndex + this.sampleCount) % this.sampleCount;
      if (distAhead < gap) continue;

      const prevIdx = (i - 1 + this.sampleCount) % this.sampleCount;
      const x0 = ((i - 1) / (this.sampleCount - 1)) * w;
      const x1 = (i / (this.sampleCount - 1)) * w;
      const y0 = baseline - this.samples[prevIdx] * amp;
      const y1 = baseline - this.samples[i] * amp;

      const ageAlpha = 0.25 + 0.75 * (1 - distAhead / this.sampleCount);
      if (this.pvcFlags[i]) {
        ctx.strokeStyle = `rgba(255, 77, 90, ${ageAlpha.toFixed(2)})`;
      } else {
        ctx.strokeStyle = `rgba(74, 255, 143, ${ageAlpha.toFixed(2)})`;
      }
      ctx.beginPath();
      ctx.moveTo(x0, y0);
      ctx.lineTo(x1, y1);
      ctx.stroke();
    }

    // Glowing phosphor write-head dot
    const headX = (this.writeIndex / (this.sampleCount - 1)) * w;
    const headVal = this.samples[(this.writeIndex - 1 + this.sampleCount) % this.sampleCount];
    const headY = baseline - headVal * amp;
    ctx.fillStyle = this.pvcAlarmTimer > 0 ? '#ff4d5a' : '#8affb7';
    ctx.beginPath();
    ctx.arc(headX, headY, 2.5, 0, Math.PI * 2);
    ctx.fill();
  }
}
