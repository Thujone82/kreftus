/**
 * Main Entrypoint for "PE Thrombectomy: Fluoroscopy Run"
 * Wires together VascularAnatomy, ECGMonitor, CathLabAudio, CatheterSystem,
 * FluoroRenderer, InputController, HUD telemetry, and Post-Procedure Scoring.
 */

import { VascularAnatomy, PE_CASES } from './anatomy.js';
import { CathLabAudio } from './audio.js';
import { HapticsEngine } from './haptics.js';
import { ECGMonitor } from './ecg.js';
import { CatheterSystem } from './physics.js';
import { FluoroRenderer } from './renderer.js';
import { InputController } from './controls.js';

const STAGE_TITLES = {
  1: 'STAGE 1 · VENOUS ASCENT',
  2: 'STAGE 2 · RIGHT HEART TRAVERSAL',
  3: 'STAGE 3 · PULMONARY ARTERIES',
  4: 'STAGE 4 · MECHANICAL THROMBECTOMY',
};

function formatTime(sec) {
  const s = Math.max(0, Math.floor(sec));
  const mm = String(Math.floor(s / 60)).padStart(2, '0');
  const ss = String(s % 60).padStart(2, '0');
  return `${mm}:${ss}`;
}

class PEThrombectomyGame {
  constructor() {
    this.selectedCaseId = 'rpa_lobar';
    this.running = false;
    this.paused = false;
    this.outcomeShown = false;
    this.elapsedSec = 0;
    this.lastFrameTime = performance.now();

    this._cacheDOM();

    this.audio = new CathLabAudio();
    this.haptics = new HapticsEngine();
    this.ecg = new ECGMonitor(this.el.ecgCanvas, this.audio);
    this.anatomy = new VascularAnatomy(this.selectedCaseId);
    this.catheter = new CatheterSystem(this.anatomy, this.ecg, this.audio, this.haptics);
    this.renderer = new FluoroRenderer(this.el.fluoroCanvas, this.anatomy, this.ecg);

    // Reliable iOS Safari AudioContext unlock on ANY user gesture (also recovers from iOS interruptions)
    const resumeAudioOnGesture = () => {
      if (this.audio.enabled) this.audio.unlock();
    };
    window.addEventListener('touchstart', resumeAudioOnGesture, { passive: true });
    window.addEventListener('pointerdown', resumeAudioOnGesture, { passive: true });
    window.addEventListener('keydown', resumeAudioOnGesture, { passive: true });
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden && this.audio.enabled) this.audio.unlock();
    });

    this.input = new InputController(
      {
        canvas: this.el.fluoroCanvas,
        btnAdvance: this.el.btnAdvance,
        btnRetract: this.el.btnRetract,
        btnContrast: this.el.btnContrast,
        btnDsaRun: this.el.btnDsaRun,
        btnAspirate: this.el.btnAspirate,
        btnModeWire: this.el.btnModeWire,
        btnModeCath: this.el.btnModeCath,
        advanceTitle: this.el.advanceTitle,
        retractTitle: this.el.retractTitle,
      },
      {
        onContrastPuff: () => {
          if (this.running && !this.paused && !this.outcomeShown) {
            this.catheter.puffContrast(false);
          }
        },
        onDSARun: () => {
          if (this.running && !this.paused && !this.outcomeShown) {
            this.catheter.takeDSARun();
          }
        },
        onTogglePhosphor: () => this.togglePhosphorMode(),
        onCalibrate: () => {
          this.haptics.deviceToggle();
          this.catheter.setAlert('GYROSCOPE ZERO-POINT CALIBRATED', 'info', 1.6);
        },
        onDeviceChange: (dev) => {
          this.audio.playDeviceClick(dev === 'catheter');
          this.haptics.deviceToggle();
          if (this.running && !this.outcomeShown) {
            this.catheter.setAlert(
              dev === 'catheter'
                ? 'CONTROL: RIGID 24F CATHETER — TRACK OVER WIRE RAIL'
                : 'CONTROL: FLEXIBLE 0.035" WIRE — STEER & ESTABLISH RAIL',
              'info',
              1.6
            );
          }
        },
      }
    );

    this._bindUI();
    this._loop = this._loop.bind(this);
    requestAnimationFrame(this._loop);
  }

  _cacheDOM() {
    const $ = (id) => document.getElementById(id);
    this.el = {
      fluoroCanvas: $('fluoro-canvas'),
      ecgCanvas: $('ecg-canvas'),
      ecgBox: $('ecg-box'),
      stageLabel: $('stage-label'),
      hudHr: $('hud-hr'),
      hudSpo2: $('hud-spo2'),
      hudFluoroTime: $('hud-fluoro-time'),
      hudDose: $('hud-dose'),
      hudContrast: $('hud-contrast'),
      hudMpap: $('hud-mpap'),
      hudStressBar: $('hud-stress-bar'),
      hudStressText: $('hud-stress-text'),
      hudVesselName: $('hud-vessel-name'),
      alertBanner: $('alert-banner'),
      steerPip: $('steer-pip'),
      steerModeLabel: $('steer-mode-label'),
      aspirationHud: $('aspiration-hud'),
      aspBarFill: $('asp-bar-fill'),
      aspPct: $('asp-pct'),
      aspAlign: $('asp-align'),
      prolapsePill: $('prolapse-pill'),
      prolapseState: $('prolapse-state'),
      railLabel: $('rail-label'),
      btnAdvance: $('btn-advance'),
      btnRetract: $('btn-retract'),
      btnContrast: $('btn-contrast'),
      btnDsaRun: $('btn-dsa-run'),
      btnAspirate: $('btn-aspirate'),
      btnModeWire: $('btn-mode-wire'),
      btnModeCath: $('btn-mode-cath'),
      advanceTitle: $('advance-title'),
      retractTitle: $('retract-title'),
      btnPhosphor: $('btn-phosphor'),
      btnCalibrate: $('btn-calibrate'),
      btnAudio: $('btn-audio'),
      btnHelp: $('btn-help'),
      btnScrubIn: $('btn-scrub-in'),
      btnCloseHelp: $('btn-close-help'),
      btnRetry: $('btn-retry'),
      btnChangeCase: $('btn-change-case'),
      splashOverlay: $('splash-overlay'),
      helpOverlay: $('help-overlay'),
      resultOverlay: $('result-overlay'),
      gyroStatusNote: $('gyro-status-note'),
      caseGrid: $('case-grid'),
      stageRail: $('stage-rail'),
      resultTag: $('result-tag'),
      resultTitle: $('result-title'),
      resultGrade: $('result-grade'),
      resultSummary: $('result-summary'),
      resTime: $('res-time'),
      resDose: $('res-dose'),
      resContrast: $('res-contrast'),
      resPvcs: $('res-pvcs'),
      resProlapse: $('res-prolapse'),
      resHemo: $('res-hemo'),
    };
  }

  _bindUI() {
    // Case selector buttons
    this.el.caseGrid.querySelectorAll('.case-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        this.el.caseGrid.querySelectorAll('.case-btn').forEach((b) => b.classList.remove('selected'));
        btn.classList.add('selected');
        this.selectedCaseId = btn.dataset.case;
      });
    });

    // Primary iOS Safari Gyroscope Permission Gate + Scrub In
    // CRITICAL FOR iOS SAFARI: requestGyroPermission() MUST be the VERY FIRST call
    // synchronously inside the click handler before any synthetic clicks or audio calls!
    this.el.btnScrubIn.addEventListener('click', async () => {
      const status = await this.input.requestGyroPermission();
      this.audio.unlock();
      this.haptics.deviceToggle();
      this.audio.playDeviceClick(false);
      this.el.gyroStatusNote.textContent = `Sensor status: ${status}`;
      this.startCase(this.selectedCaseId);
      this.el.splashOverlay.classList.add('hidden');
      if (status.includes('DENIED') || status.includes('HTTPS')) {
        this.catheter.setAlert(`GYRO: ${status} — TAP ZERO TO RETRY`, 'warn', 3.6);
      }
    });

    // Immediate + active-touch user-gesture Taptic pulses when holding Aspirate on iPhone!
    this.el.btnAspirate.addEventListener('pointerdown', () => {
      if (!this.el.btnAspirate.disabled) {
        this.audio.unlock();
        this.haptics.clotLock();
      }
    });
    this.el.btnAspirate.addEventListener('pointermove', () => {
      if (this.catheter && this.catheter.aspirating) {
        this.haptics.aspirateGesturePulse();
      }
    });

    // HUD Utility buttons
    this.el.btnPhosphor.addEventListener('click', () => this.togglePhosphorMode());

    this.el.btnCalibrate.addEventListener('click', async () => {
      // If gyro wasn't yet granted/active on iOS, tapping ZERO also requests permission!
      if (!this.input.gyroActive) {
        const status = await this.input.requestGyroPermission();
        this.input.calibrateZero();
        this.catheter.setAlert(`GYROSCOPE: ${status} · ZEROED`, 'info', 2.0);
        return;
      }
      this.input.calibrateZero();
      this.haptics.deviceToggle();
      this.catheter.setAlert('GYROSCOPE ZEROED TO CURRENT HOLDING ANGLE', 'info', 1.8);
    });

    this.el.btnAudio.addEventListener('click', () => {
      this.audio.unlock();
      const next = !this.audio.enabled;
      this.audio.setEnabled(next);
      this.haptics.enabled = next;
      if (next) this.audio.playDeviceClick(false);
      this.el.btnAudio.classList.toggle('active', next);
      this.el.btnAudio.textContent = next ? 'SFX' : 'MUTE';
    });

    this.el.btnHelp.addEventListener('click', () => {
      this.paused = true;
      this.el.helpOverlay.classList.remove('hidden');
    });

    this.el.btnCloseHelp.addEventListener('click', () => {
      this.paused = false;
      this.el.helpOverlay.classList.add('hidden');
    });

    this.el.btnRetry.addEventListener('click', () => {
      this.el.resultOverlay.classList.add('hidden');
      this.startCase(this.selectedCaseId);
    });

    this.el.btnChangeCase.addEventListener('click', () => {
      this.el.resultOverlay.classList.add('hidden');
      this.running = false;
      this.el.splashOverlay.classList.remove('hidden');
    });
  }

  togglePhosphorMode() {
    const isPhosphor = this.renderer.mode === 'phosphor';
    const next = isPhosphor ? 'mono' : 'phosphor';
    this.renderer.setMode(next);
    document.body.classList.toggle('mode-phosphor', next === 'phosphor');
    document.body.classList.toggle('mode-mono', next === 'mono');
    this.el.btnPhosphor.classList.toggle('active', next === 'phosphor');
    this.el.btnPhosphor.textContent = next === 'phosphor' ? 'MONO' : 'P20';
  }

  startCase(caseId) {
    this.selectedCaseId = caseId;
    this.anatomy = new VascularAnatomy(caseId);
    this.ecg.reset();
    this.catheter = new CatheterSystem(this.anatomy, this.ecg, this.audio, this.haptics);
    this.renderer.setAnatomy(this.anatomy);

    this.elapsedSec = 0;
    this.running = true;
    this.paused = false;
    this.outcomeShown = false;
    this.input.resetInputs();
    this.input.setActiveDevice('wire');
    this.input.calibrateZero();

    const cfg = PE_CASES[caseId];
    this.catheter.setAlert(`CASE: ${cfg.title.toUpperCase()} — TAKE DSA RUN OR PUFF CONTRAST TO MAP VESSELS`, 'info', 4.0);
  }

  _updateHUD(inputState) {
    const c = this.catheter;
    const e = this.ecg;

    // Stage badge & vertical rail
    this.el.stageLabel.textContent = STAGE_TITLES[c.currentStage] || STAGE_TITLES[1];
    this.el.stageRail.querySelectorAll('.rail-step').forEach((stepEl) => {
      const s = Number(stepEl.dataset.stage);
      stepEl.classList.toggle('active', s === c.currentStage);
      stepEl.classList.toggle('done', s < c.currentStage || (c.reperfused && s === 4));
    });

    // ECG Readouts & PVC alarm highlight
    this.el.hudHr.textContent = String(Math.round(e.heartRate));
    this.el.hudSpo2.textContent = String(Math.round(e.spo2));
    this.el.ecgBox.classList.toggle('pvc-alarm', e.pvcAlarmTimer > 0);

    // Fluoro, Radiation Dose, Contrast, mPAP
    this.el.hudFluoroTime.textContent = formatTime(c.fluoroTimeSec);
    this.el.hudDose.textContent = String(Math.round(c.radiationMgy));
    this.el.hudContrast.textContent = String(c.contrastVolumeMl);
    this.el.hudMpap.textContent = `mPAP ${Math.round(e.mpap)}`;

    // Wall Stress / Perforation Risk bar
    const stressPct = Math.round(c.wallStress);
    this.el.hudStressBar.style.width = `${stressPct}%`;
    if (stressPct > 70) {
      this.el.hudStressBar.style.background = '#ff4d5a';
      this.el.hudStressText.textContent = 'PERF RISK!';
    } else if (stressPct > 35) {
      this.el.hudStressBar.style.background = '#f5b942';
      this.el.hudStressText.textContent = 'ELEVATED';
    } else {
      this.el.hudStressBar.style.background = '#38d6a8';
      this.el.hudStressText.textContent = 'NOMINAL';
    }

    // Current vessel name, coaxial wire rail lead, & shaft prolapse indicator
    this.el.hudVesselName.textContent = c.currentVesselName;
    const leadCm = c.getWireLeadCm();
    const leadNodes = c.getWireLeadNodes();
    if (this.el.railLabel) {
      this.el.railLabel.textContent = leadNodes <= 2.3 ? 'NO WIRE RAIL' : `RAIL +${leadCm.toFixed(0)} cm`;
    }
    this.el.prolapsePill.classList.remove('warn', 'danger');
    if (c.prolapse > 0.6) {
      this.el.prolapsePill.classList.add('danger');
      this.el.prolapseState.textContent = 'PROLAPSED';
    } else if (c.prolapse > 0.3) {
      this.el.prolapsePill.classList.add('warn');
      this.el.prolapseState.textContent = 'LOOPING';
    } else if (leadNodes <= 2.3 && c.activeDevice === 'catheter') {
      this.el.prolapsePill.classList.add('warn');
      this.el.prolapseState.textContent = 'NEED RAIL';
    } else if (Math.abs(c.storedTorque) > 0.45) {
      this.el.prolapsePill.classList.add('warn');
      this.el.prolapseState.textContent = 'TORQUED';
    } else {
      this.el.prolapseState.textContent = 'STRAIGHT';
    }

    // Steering pip & active mode
    const pipLeft = 50 + inputState.steer * 44;
    this.el.steerPip.style.left = `${pipLeft.toFixed(1)}%`;
    this.el.steerModeLabel.textContent = inputState.modeLabel;

    // Alert Banner
    if (c.alertTimer > 0 && c.alertMessage) {
      this.el.alertBanner.textContent = c.alertMessage;
      this.el.alertBanner.className = `alert-banner ${c.alertLevel}`;
    } else {
      this.el.alertBanner.className = 'alert-banner hidden';
    }

    // DSA Run Button Live Status (acquiring / cooldown / ready)
    if (this.el.btnDsaRun) {
      this.el.btnDsaRun.classList.toggle('running', c.dsaActive);
      this.el.btnDsaRun.classList.toggle('cooldown', !c.dsaActive && c.dsaCooldown > 0);
      const dsaSub = this.el.btnDsaRun.querySelector('.dsa-fab-sub');
      if (dsaSub) {
        if (c.dsaActive) {
          dsaSub.textContent = 'INJECTING · 15 mL/s';
        } else if (c.dsaCooldown > 0) {
          dsaSub.textContent = `REFILL ${c.dsaCooldown.toFixed(1)}s`;
        } else {
          dsaSub.textContent = 'POWER INJ · 25 mL · [F]';
        }
      }
    }

    // Stage 4 Aspirate Button & Progress Overlay
    const aspReady = c.dockedAtClot && !c.reperfused;
    this.el.btnAspirate.disabled = !aspReady;
    this.el.btnAspirate.classList.toggle('disabled', !aspReady);
    this.el.btnAspirate.classList.toggle('ready', aspReady);
    const aspSub = this.el.btnAspirate.querySelector('.ctrl-sub');
    if (aspSub) {
      aspSub.textContent = aspReady ? 'HOLD · [E]' : 'DOCK 24F · [E]';
    }

    if (aspReady || (c.clotExtraction > 0 && !c.reperfused)) {
      this.el.aspirationHud.classList.remove('hidden');
      const pct = Math.round(c.clotExtraction * 100);
      this.el.aspBarFill.style.width = `${pct}%`;
      this.el.aspPct.textContent = `${pct}% EXTRACTED`;
      if (c.alignmentScore > 0.72) {
        this.el.aspAlign.textContent = 'ALIGN: OPTIMAL';
      } else if (c.alignmentScore > 0.42) {
        this.el.aspAlign.textContent = 'ALIGN: DRIFTING';
      } else {
        this.el.aspAlign.textContent = 'ALIGN: REALIGN TIP!';
      }
    } else {
      this.el.aspirationHud.classList.add('hidden');
    }
  }

  _showOutcome(success) {
    this.outcomeShown = true;
    this.input.resetInputs();
    this.audio.setFluoroPedal(false);
    this.audio.setAspiration(0);

    const c = this.catheter;
    const e = this.ecg;

    this.el.resTime.textContent = formatTime(c.fluoroTimeSec);
    this.el.resDose.textContent = `${Math.round(c.radiationMgy)} mGy`;
    this.el.resContrast.textContent = `${c.contrastVolumeMl} mL`;
    this.el.resPvcs.textContent = String(e.pvcCount);
    this.el.resProlapse.textContent = String(c.prolapseEvents);

    if (!success) {
      this.el.resultTag.textContent = 'PROCEDURAL COMPLICATION';
      this.el.resultTitle.textContent = 'Vessel Wall Perforation';
      this.el.resultGrade.textContent = '!';
      this.el.resultGrade.classList.add('fail');
      this.el.resultSummary.textContent =
        'Excessive forward force against a wedged vessel wall or prolapsed catheter shaft exceeded wall tolerance. Retract to straighten loops and steer gently into the lumen center.';
      this.el.resHemo.textContent = `mPAP ${Math.round(e.mpap)} · ${Math.round(e.spo2)}%`;
    } else {
      // Clinical IR Performance Score (100 points max)
      let score = 100;
      score -= Math.max(0, c.radiationMgy - 90) * 0.14;
      score -= Math.max(0, c.contrastVolumeMl - 32) * 0.45;
      score -= e.pvcCount * 6;
      score -= c.prolapseEvents * 5;

      let grade = 'S';
      let summary = 'Masterful IR technique! Complete TIMI 3 pulmonary reperfusion with ALARA radiation dose, crisp right-heart transit, and zero hemodynamic compromise.';
      if (score < 86) {
        grade = 'A';
        summary = 'Excellent mechanical thrombectomy! Complete clot extraction and rapid pulmonary pressure reduction with minor catheter friction.';
      }
      if (score < 72) {
        grade = 'B';
        summary = 'Successful distal reperfusion achieved. Watch RV wall contact and catheter looping next run to trim fluoro time and PVCs.';
      }
      if (score < 56) {
        grade = 'C';
        summary = 'Thrombus cleared and patient stabilized, though elevated contrast/radiation or ectopy occurred. Use short contrast puffs and retract early when wedged.';
      }

      this.el.resultTag.textContent = `TIMI 3 REPERFUSION · ${PE_CASES[this.selectedCaseId].title.toUpperCase()}`;
      this.el.resultTitle.textContent = 'Pulmonary Embolism Cleared';
      this.el.resultGrade.textContent = grade;
      this.el.resultGrade.classList.remove('fail');
      this.el.resultSummary.textContent = summary;
      this.el.resHemo.textContent = '21 mmHg · 98%';
    }

    this.el.resultOverlay.classList.remove('hidden');
  }

  _loop(now) {
    const dt = Math.min(0.05, Math.max(0.001, (now - this.lastFrameTime) / 1000));
    this.lastFrameTime = now;

    if (!this.paused) {
      this.elapsedSec += dt;
      this.ecg.update(dt);

      const inputState = this.input.getInputState();
      if (this.running && !this.outcomeShown) {
        this.catheter.update(dt, inputState, this.elapsedSec);
        if (this.catheter.perforated) {
          this._showOutcome(false);
        } else if (this.catheter.reperfused && this.catheter.reperfusionTimer >= 2.2) {
          this._showOutcome(true);
        }
      }

      this._updateHUD(inputState);
    }

    this.renderer.render(this.catheter, this.elapsedSec, dt);
    requestAnimationFrame(this._loop);
  }
}

// Expose instance on window for debugging & automated verification
window.peGame = new PEThrombectomyGame();

// Register offline-first Service Worker for Airplane-Mode iPhone Home Screen play
if ('serviceWorker' in navigator && window.location.protocol.startsWith('http')) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('./sw.js').catch(() => {});
  });
}
