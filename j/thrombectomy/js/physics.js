/**
 * CatheterPhysics - Realistic IR guidewire + 24F aspiration catheter physics:
 * - Multi-node flexible shaft constrained to smooth-min vascular SDF
 * - Angled J-tip steering with stored torque & catheter whip when pinned
 * - Proximal chamber looping / prolapse when pushing against obstruction
 * - RV wall / chordae myocardial irritation -> PVC triggers
 * - Radiopaque contrast dye plume advection with thrombus cutoff
 * - Stage 4 mechanical aspiration docking & alignment extraction
 */

function clamp(v, lo, hi) {
  return v < lo ? lo : v > hi ? hi : v;
}

function wrapAngle(a) {
  while (a > Math.PI) a -= Math.PI * 2;
  while (a < -Math.PI) a += Math.PI * 2;
  return a;
}

export class CatheterSystem {
  constructor(anatomy, ecg, audio, haptics = null) {
    this.anatomy = anatomy;
    this.ecg = ecg;
    this.audio = audio;
    this.haptics = haptics;
    this.segLen = 9.0; // anatomically scaled world units per shaft node
    this.reset();
  }

  reset() {
    const start = this.anatomy.entryPoint;
    this.nodes = [];
    const initCount = 12;
    for (let i = 0; i < initCount; i++) {
      this.nodes.push({
        x: start.x + Math.cos(start.angle) * (i * this.segLen),
        y: start.y + Math.sin(start.angle) * (i * this.segLen),
        vx: 0,
        vy: 0,
      });
    }

    this.tipAngle = start.angle; // radians, -PI/2 is straight up
    this.jTipDeflect = 0;        // visual angled J-tip bend (-1..1)
    this.storedTorque = 0;       // builds when steering while wedged
    this.prolapse = 0;           // 0..1 loop severity
    this.prolapseEvents = 0;
    this.prolapseCounted = false;

    this.wallStress = 0;         // 0..100 perforation risk
    this.wedged = false;
    this.inSideTrap = false;
    this.currentStage = 1;
    this.maxStageReached = 1;
    this.currentVesselName = 'COMMON FEMORAL V.';
    this.currentVesselId = 'cfv_iliac_ivc';

    // Coaxial independent 24F rigid aspiration catheter position along wire chain (continuous node index)
    // Wire is flexible; catheter is much more rigid and tracks over-the-wire (OTW).
    this.catheterProgress = 5.0; // starts near femoral sheath, behind wire tip (node 11)
    this.catheterPushing = false;
    this.wireAtClotNotCatheter = false;
    this.activeDevice = 'wire';  // 'wire' | 'catheter' (used for camera & HUD focus)

    // Contrast dye & Digital Subtraction Angiography (DSA) power-injection system
    this.contrastPuffs = [];
    this.contrastVolumeMl = 0;
    this.contrastCooldown = 0;
    this.contrastGlow = 0;       // 0..1 ambient opacification timer
    this.dsaActive = false;      // true during live power-injector DSA run
    this.dsaTimer = 0;           // remaining seconds of active DSA acquisition
    this.dsaEmitAccum = 0;       // continuous power-injection stream timer
    this.dsaCooldown = 0;        // cooldown between DSA runs
    this.dsaMaskAlpha = 0;       // 0..1 smooth digital bone-subtraction blend
    this.dsaRunCount = 0;

    // Stage 4 Thrombectomy state
    this.dockedAtClot = false;
    this.aspirating = false;
    this.clotExtraction = 0;     // 0..1
    this.alignmentScore = 1;     // 0..1
    this.suctionPhase = 0;
    this.gulpTimer = 0;
    this.clotDebris = [];
    this.reperfused = false;
    this.reperfusionTimer = 0;

    // Telemetry / alerts
    this.fluoroTimeSec = 0;
    this.radiationMgy = 0;
    this.alertMessage = '';
    this.alertLevel = 'info';
    this.alertTimer = 0;
    this.perforated = false;

    // Visual blood-flow / capillary blush particles after reperfusion
    this.reperfusionParticles = [];
  }

  getTip() {
    return this.nodes[this.nodes.length - 1];
  }

  /** Integer node index of the rigid 24F catheter tip along the coaxial wire */
  getCatheterIndex() {
    return clamp(Math.floor(this.catheterProgress), 1, Math.max(1, this.nodes.length - 2));
  }

  /** Continuous world position of the rigid 24F aspiration catheter tip */
  getCatheterTip() {
    const maxIdx = Math.max(1, this.nodes.length - 1);
    const clamped = clamp(this.catheterProgress, 1, maxIdx);
    const i0 = Math.floor(clamped);
    const i1 = Math.min(maxIdx, i0 + 1);
    const f = clamped - i0;
    const a = this.nodes[i0];
    const b = this.nodes[i1];
    return {
      x: a.x + (b.x - a.x) * f,
      y: a.y + (b.y - a.y) * f,
    };
  }

  /** Distance (in nodes) the flexible wire leads ahead of the rigid 24F catheter */
  getWireLeadNodes() {
    return Math.max(0, this.nodes.length - 1 - this.catheterProgress);
  }

  /** Approximate clinical wire lead length in cm for HUD display */
  getWireLeadCm() {
    return Math.max(0, this.getWireLeadNodes() * 0.85);
  }

  setAlert(msg, level = 'info', duration = 2.0) {
    // Do not downgrade an active danger alert to info
    if (this.alertTimer > 0 && this.alertLevel === 'danger' && level === 'info') return;
    this.alertMessage = msg;
    this.alertLevel = level;
    this.alertTimer = duration;
  }

  /** Inject a small hand-puff radiopaque contrast bolus from the 24F catheter tip */
  puffContrast(isFreeReperfusionFlush = false) {
    if (!isFreeReperfusionFlush && this.contrastCooldown > 0) return false;
    const tip = this.getCatheterTip();
    if (!isFreeReperfusionFlush) {
      this.contrastCooldown = 0.85;
      this.contrastVolumeMl += 8;
      this.audio.playContrastPuff();
      if (this.haptics) this.haptics.contrastPuff();
    }
    this.contrastGlow = Math.min(1, this.contrastGlow + 0.85);
    this.anatomy.discoverAt(tip.x, tip.y, 26, 0.55);

    const count = isFreeReperfusionFlush ? 75 : 36;
    const query = this.anatomy.queryPoint(tip.x, tip.y, this.ecg.systole);
    const cathIdx = this.getCatheterIndex();
    const prevNode = this.nodes[Math.max(0, cathIdx - 1)];
    const cathAngle = Math.atan2(tip.y - prevNode.y, tip.x - prevNode.x);

    for (let i = 0; i < count; i++) {
      const spreadAngle = cathAngle + (Math.random() - 0.5) * 0.95;
      const ejectSpeed = (isFreeReperfusionFlush ? 145 : 75) + Math.random() * 55;
      this.contrastPuffs.push({
        x: tip.x + (Math.random() - 0.5) * 6,
        y: tip.y + (Math.random() - 0.5) * 6,
        vx: Math.cos(spreadAngle) * ejectSpeed + query.flowX * 0.45,
        vy: Math.sin(spreadAngle) * ejectSpeed + query.flowY * 0.45,
        radius: 10 + Math.random() * 10,
        life: 0,
        maxLife: (isFreeReperfusionFlush ? 4.4 : 2.3) + Math.random() * 0.6,
        alpha: 0.9,
        isDSA: isFreeReperfusionFlush,
        powerBoost: isFreeReperfusionFlush ? 1.85 : 1.0,
      });
    }
    return true;
  }

  /**
   * Take DSA Run: Simulates a high-pressure cath-lab Digital Subtraction Angiography
   * power injection (25 mL at 15 mL/s) from the 24F catheter tip.
   * Subtracts bony background during acquisition and permanently discovers every
   * vessel opacified downstream!
   */
  takeDSARun() {
    if (this.dsaActive || this.dsaCooldown > 0 || this.perforated) return false;
    this.dsaActive = true;
    this.dsaTimer = 2.6;
    this.dsaEmitAccum = 0;
    this.dsaCooldown = 3.2;
    this.dsaRunCount += 1;
    this.contrastVolumeMl += 25;
    this.radiationMgy += 18;
    this.contrastGlow = 1.0;

    if (this.audio.playDSARun) this.audio.playDSARun();
    else this.audio.playContrastPuff();
    if (this.haptics && this.haptics.dsaPowerInject) this.haptics.dsaPowerInject();

    this.setAlert('DSA RUN — POWER INJECTION 15 mL/s · MAPPING VESSELS', 'info', 2.6);
    this._emitDSABurst(26);
    return true;
  }

  _emitDSABurst(count = 16) {
    const tip = this.getCatheterTip();
    const query = this.anatomy.queryPoint(tip.x, tip.y, this.ecg.systole);
    const cathIdx = this.getCatheterIndex();
    const prevNode = this.nodes[Math.max(0, cathIdx - 1)];
    const cathAngle = Math.atan2(tip.y - prevNode.y, tip.x - prevNode.x);

    this.anatomy.discoverAt(tip.x, tip.y, 38, 0.75);

    // High-pressure power injector blasts dense contrast far down the vascular tree
    // and fans slightly at bifurcations so side branches & bilateral PAs illuminate!
    for (let i = 0; i < count; i++) {
      const spreadAngle = cathAngle + (Math.random() - 0.5) * 1.4;
      const ejectSpeed = 135 + Math.random() * 115;
      this.contrastPuffs.push({
        x: tip.x + (Math.random() - 0.5) * 8,
        y: tip.y + (Math.random() - 0.5) * 8,
        vx: Math.cos(spreadAngle) * ejectSpeed + query.flowX * 0.85,
        vy: Math.sin(spreadAngle) * ejectSpeed + query.flowY * 0.85,
        radius: 12 + Math.random() * 10,
        life: 0,
        maxLife: 3.6 + Math.random() * 1.0,
        alpha: 0.98,
        isDSA: true,
        powerBoost: 1.95,
      });
    }
  }

  /** Main physics step */
  update(dt, input, elapsedSec) {
    if (this.perforated) return;

    if (this.contrastCooldown > 0) this.contrastCooldown = Math.max(0, this.contrastCooldown - dt);
    if (this.dsaCooldown > 0) this.dsaCooldown = Math.max(0, this.dsaCooldown - dt);
    if (this.contrastGlow > 0) this.contrastGlow = Math.max(0, this.contrastGlow - dt * 0.27);
    if (this.alertTimer > 0) this.alertTimer = Math.max(0, this.alertTimer - dt);
    this.anatomy.decayLiveContrast(dt);

    // Active DSA power-injection stream & smooth digital subtraction mask envelope
    if (this.dsaActive) {
      this.dsaTimer -= dt;
      this.dsaEmitAccum += dt;
      if (this.dsaTimer > 0.7 && this.dsaEmitAccum >= 0.085) {
        this.dsaEmitAccum = 0;
        this._emitDSABurst(14);
      }
      this.dsaMaskAlpha = Math.min(1, this.dsaMaskAlpha + dt * 4.5);
      if (this.dsaTimer <= 0) {
        this.dsaActive = false;
      }
    } else {
      this.dsaMaskAlpha = Math.max(0, this.dsaMaskAlpha - dt * 1.8);
    }

    // Resolve independent Wire vs Rigid 24F Catheter inputs
    const wireAdvance = input.wireAdvance !== undefined ? input.wireAdvance : !!input.advance;
    const wireRetract = input.wireRetract !== undefined ? input.wireRetract : !!input.retract;
    const cathAdvance = !!input.catheterAdvance;
    const cathRetract = !!input.catheterRetract;
    this.activeDevice = input.activeDevice || (cathAdvance || cathRetract ? 'catheter' : 'wire');

    // Update fluoro exposure (active pedal when advancing/retracting either device, puffing, or aspirating)
    const activePedal =
      wireAdvance || wireRetract || cathAdvance || cathRetract || input.aspirate || this.contrastGlow > 0.15;
    this.audio.setFluoroPedal(activePedal && !this.reperfused);
    if (!this.reperfused) {
      const doseRate = activePedal ? 3.2 : 0.45;
      if (activePedal) this.fluoroTimeSec += dt;
      this.radiationMgy += doseRate * dt;
    }

    const tip = this.getTip();
    const cathTip = this.getCatheterTip();
    const systole = this.ecg.systole;
    const tipQuery = this.anatomy.queryPoint(tip.x, tip.y, systole);
    const cathQuery = this.anatomy.queryPoint(cathTip.x, cathTip.y, systole);

    // HUD displays the active device's current anatomical vessel
    const focusQuery = this.activeDevice === 'catheter' ? cathQuery : tipQuery;
    this.currentVesselName = focusQuery.vesselName;
    this.currentVesselId = focusQuery.vesselId;
    this.inSideTrap = tipQuery.isSideTrap;

    // Update stage progression (tracks furthest anatomical stage reached by wire/catheter)
    const furthestStage = Math.max(tipQuery.stage, cathQuery.stage);
    if (this.dockedAtClot || this.reperfused) {
      this.currentStage = 4;
    } else {
      this.currentStage = furthestStage;
    }
    if (this.currentStage > this.maxStageReached) {
      this.maxStageReached = this.currentStage;
      if (this.currentStage === 2) {
        this.setAlert('STAGE 2: RIGHT HEART — LEAD WITH WIRE, THEN TRACK 24F CATHETER', 'info', 3.4);
      } else if (this.currentStage === 3) {
        this.setAlert('STAGE 3: PA TREE — ADVANCE WIRE INTO BRANCH, TRACK 24F CATH TO CLOT', 'info', 3.6);
      }
    }

    // Dynamic ECG physiology targets based on anatomical location
    const inRV = tipQuery.isRV || cathQuery.isRV;
    if (this.reperfused) {
      this.ecg.setPhysiologyTargets({ heartRate: 76, spo2: 98, mpap: 21 });
    } else if (inRV) {
      this.ecg.setPhysiologyTargets({ heartRate: 112, spo2: 88, mpap: 44 });
    } else if (this.currentStage >= 3) {
      const relief = this.clotExtraction * 18;
      this.ecg.setPhysiologyTargets({
        heartRate: 96 - this.clotExtraction * 14,
        spo2: 89 + this.clotExtraction * 8,
        mpap: 42 - relief,
      });
    } else {
      this.ecg.setPhysiologyTargets({ heartRate: 88, spo2: 89, mpap: 42 });
    }

    // ========= 1. FLEXIBLE WIRE STEERING, STORED TORQUE & CATHETER WHIP =========
    const steer = clamp(input.steer, -1, 1);
    const pitchBias = clamp(input.pitch || 0, -1, 1);
    this.jTipDeflect += (steer - this.jTipDeflect) * Math.min(1, dt * 12);

    // Steering is slightly damped when the rigid catheter is right up against the J-tip
    const wireLead = this.getWireLeadNodes();
    const steerFreedom = clamp(0.45 + wireLead * 0.14, 0.45, 1.0);
    const turnRate = 2.75 * steerFreedom;

    if (this.wedged) {
      this.storedTorque = clamp(this.storedTorque + steer * dt * 2.4, -1.6, 1.6);
      this.tipAngle = wrapAngle(this.tipAngle + steer * turnRate * 0.22 * dt);
    } else {
      if (Math.abs(this.storedTorque) > 0.22) {
        const whip = this.storedTorque * 4.8 * dt;
        this.tipAngle = wrapAngle(this.tipAngle + whip);
        this.storedTorque *= Math.pow(0.04, dt);
        if (Math.abs(this.storedTorque) > 0.6) {
          this.audio.playWhipTick();
          if (this.haptics) this.haptics.whipSnap();
        }
      } else {
        this.storedTorque *= Math.pow(0.1, dt);
      }
      this.tipAngle = wrapAngle(this.tipAngle + steer * turnRate * dt);
    }

    // Subtle natural vessel guidance when advancing wire straight
    const flowAngle = Math.atan2(tipQuery.flowY, tipQuery.flowX);
    const angleDiff = wrapAngle(flowAngle - this.tipAngle);
    if (Math.abs(steer) < 0.12 && wireAdvance && !this.wedged && !tipQuery.isChamber) {
      this.tipAngle = wrapAngle(this.tipAngle + angleDiff * Math.min(1, dt * 1.15));
    }

    // ========= 2. INDEPENDENT FLEXIBLE WIRE ADVANCE / RETRACT =========
    let blockedThisStep = false;
    const clot = this.anatomy.caseConfig;
    const clotActiveRadius = clot.clotRadius * (1 - this.clotExtraction * 0.72) + 8;

    const fineFactor = 1 - Math.max(0, pitchBias) * 0.35;
    const prolapsePenalty = Math.max(0.14, 1 - this.prolapse * 0.92);
    const wireAdvanceSpeed = 112 * fineFactor * prolapsePenalty;
    const wireRetractSpeed = 128;

    if (wireRetract) {
      this.prolapse = Math.max(0, this.prolapse - dt * 1.9);
      if (this.prolapse < 0.2) this.prolapseCounted = false;
      this.wedged = false;
      this.storedTorque *= Math.pow(0.02, dt);
      this.wallStress = Math.max(0, this.wallStress - dt * 32);

      // Keep minimum length so wire never retracts completely behind the rigid catheter tip
      const cathCeil = Math.min(Math.ceil(this.catheterProgress), this.nodes.length - 2);
      const minNodes = Math.max(10, cathCeil + 3);
      if (this.nodes.length > minNodes) {
        const pullDist = wireRetractSpeed * dt;
        // Pull ONLY the free distal wire strictly beyond the stationary 24F catheter mouth!
        const startPullIdx = cathCeil + 1;
        for (let i = this.nodes.length - 1; i >= startPullIdx; i--) {
          const curr = this.nodes[i];
          const prev = this.nodes[i - 1];
          const dx = prev.x - curr.x;
          const dy = prev.y - curr.y;
          const d = Math.hypot(dx, dy) || 1;
          const frac = i === this.nodes.length - 1 ? 1.0 : 0.65;
          const step = Math.min(d * 0.7, pullDist * frac);
          curr.x += (dx / d) * step;
          curr.y += (dy / d) * step;
        }

        while (this.nodes.length > minNodes) {
          const a = this.nodes[cathCeil];
          const b = this.nodes[cathCeil + 1];
          if (b && Math.hypot(b.x - a.x, b.y - a.y) < this.segLen * 0.55) {
            this.nodes.splice(cathCeil + 1, 1);
          } else {
            break;
          }
        }

        const nTip = this.getTip();
        const nTipQ = this.anatomy.queryPoint(nTip.x, nTip.y, systole);
        const lumenFlowAngle = Math.atan2(nTipQ.flowY, nTipQ.flowX);
        const nPrev = this.nodes[Math.max(0, this.nodes.length - 3)];
        const shaftAngle = Math.atan2(nTip.y - nPrev.y, nTip.x - nPrev.x);
        const targetStraight =
          Math.abs(wrapAngle(shaftAngle - lumenFlowAngle)) < Math.PI * 0.65
            ? shaftAngle
            : lumenFlowAngle;
        this.tipAngle = wrapAngle(
          this.tipAngle + wrapAngle(targetStraight - this.tipAngle) * Math.min(1, dt * 6.5)
        );
      } else if (this.catheterProgress > 5.5) {
        this.setAlert('WIRE AT CATHETER MOUTH — RETRACT 24F CATHETER TO PULL BACK FURTHER', 'info', 1.6);
      }
    } else if (wireAdvance && !this.aspirating) {
      const stepDist = wireAdvanceSpeed * dt;
      const candX = tip.x + Math.cos(this.tipAngle) * stepDist;
      const candY = tip.y + Math.sin(this.tipAngle) * stepDist;

      // Flexible wire can cross slightly past proximal clot edge to establish rail,
      // stopping gently inside the clot body so operator can track the 24F catheter over it!
      const candClotDist = Math.hypot(candX - clot.clotCenter.x, candY - clot.clotCenter.y);
      if (!this.reperfused && candClotDist < clotActiveRadius * 0.55) {
        blockedThisStep = true;
        this.setAlert('WIRE ANCHORED AT PE — SWITCH TO CATH [2/↑] & ADVANCE TO DOCK!', 'info', 2.0);
      }

      const valveCheck = this.anatomy.checkValveResistance(candX, candY, this.ecg, elapsedSec);
      if (!blockedThisStep && valveCheck.blocked) {
        blockedThisStep = true;
        tip.x += valveCheck.pushBackX * 12 * dt;
        tip.y += valveCheck.pushBackY * 12 * dt;
        if (valveCheck.valve.type === 'tricuspid') {
          this.setAlert('TRICUSPID CLOSED — ADVANCE WIRE ON DIASTOLE', 'warn', 1.2);
        } else if (valveCheck.valve.type === 'pulmonary') {
          this.setAlert('PULMONARY VALVE — ADVANCE WIRE ON SYSTOLE', 'warn', 1.2);
        } else {
          this.setAlert('VENOUS VALVE CUSP — STEER CENTER LUMEN', 'warn', 1.2);
        }
      }

      const candQ = this.anatomy.queryPoint(candX, candY, systole);
      const wallMargin = -4.5;
      if (!blockedThisStep && candQ.sdf > wallMargin) {
        const normal = this.anatomy.getWallNormal(candX, candY, systole);
        const dotIntoWall = Math.cos(this.tipAngle) * normal.x + Math.sin(this.tipAngle) * normal.y;

        if (dotIntoWall > 0.62) {
          blockedThisStep = true;
          this.wallStress = Math.min(100, this.wallStress + (16 + this.prolapse * 22) * dt);
          if (candQ.isSideTrap) {
            this.setAlert(`WEDGED IN ${candQ.vesselName} — RETRACT WIRE & STEER OUT`, 'warn', 1.8);
          }
        } else {
          const slideX = Math.cos(this.tipAngle) - dotIntoWall * normal.x;
          const slideY = Math.sin(this.tipAngle) - dotIntoWall * normal.y;
          tip.x += slideX * stepDist * 0.72;
          tip.y += slideY * stepDist * 0.72;
          tip.x -= normal.x * (candQ.sdf - wallMargin + 0.8);
          tip.y -= normal.y * (candQ.sdf - wallMargin + 0.8);
          this.wallStress = Math.min(100, this.wallStress + 5.5 * dt);
        }
      } else if (!blockedThisStep) {
        tip.x = candX;
        tip.y = candY;
      }

      // Feed new shaft node only when stretched to ~1.85x segLen (prevents compression zig-zag)
      const prev = this.nodes[this.nodes.length - 2];
      const stretch = Math.hypot(tip.x - prev.x, tip.y - prev.y);
      if (stretch >= this.segLen * 1.85 && this.nodes.length < 260) {
        const midX = prev.x + (tip.x - prev.x) * 0.5;
        const midY = prev.y + (tip.y - prev.y) * 0.5;
        this.nodes.splice(this.nodes.length - 1, 0, { x: midX, y: midY, vx: 0, vy: 0 });
      }
    }

    // ========= 3. INDEPENDENT RIGID 24F CATHETER OVER-THE-WIRE (OTW) ADVANCE / RETRACT =========
    this.catheterPushing = false;
    const maxCathProgress = Math.max(2, this.nodes.length - 2.2);
    if (cathRetract) {
      // Retract rigid 24F catheter smoothly back over the wire (keeps distal wire anchored!)
      const cathRetractRate = 11.5; // nodes/sec
      this.catheterProgress = Math.max(2.0, this.catheterProgress - cathRetractRate * dt);
      this.prolapse = Math.max(0, this.prolapse - dt * 2.1);
      if (this.prolapse < 0.2) this.prolapseCounted = false;
      this.wallStress = Math.max(0, this.wallStress - dt * 24);
    } else if (cathAdvance && !this.aspirating) {
      this.catheterPushing = true;
      const cIdx = this.getCatheterIndex();
      const leadAvailable = this.nodes.length - 1 - this.catheterProgress;

      // Measure local bend sharpness along the wire right ahead of the rigid catheter
      let bendAngle = 0;
      if (cIdx >= 2 && cIdx + 2 < this.nodes.length) {
        const p0 = this.nodes[cIdx - 2];
        const p1 = this.nodes[cIdx];
        const p2 = this.nodes[cIdx + 2];
        const a1 = Math.atan2(p1.y - p0.y, p1.x - p0.x);
        const a2 = Math.atan2(p2.y - p1.y, p2.x - p1.x);
        bendAngle = Math.abs(wrapAngle(a2 - a1));
      }

      // Check clot face obstruction for the wide 24F catheter mouth
      const nextCathPos = this.getCatheterTip();
      const distCathToClot = Math.hypot(
        nextCathPos.x - clot.clotCenter.x,
        nextCathPos.y - clot.clotCenter.y
      );

      if (!this.reperfused && distCathToClot < clotActiveRadius + 6) {
        blockedThisStep = true;
        this.setAlert('24F CATHETER AT THROMBUS FACE — HOLD ASPIRATE [E]!', 'success', 1.6);
      } else if (leadAvailable <= 2.25) {
        // Trying to push rigid 24F catheter past wire tip with NO distal wire rail!
        blockedThisStep = true;
        this.wallStress = Math.min(100, this.wallStress + 22 * dt);
        this.prolapse = Math.min(1, this.prolapse + dt * 0.42);
        this.setAlert('NO WIRE RAIL — ADVANCE FLEXIBLE WIRE FIRST!', 'warn', 1.6);
      } else {
        // Rigid 24F catheter tracks slower than wire and resists sharp curves (real OTW friction!)
        const bendResistance = clamp(1 - bendAngle * 0.48, 0.34, 1.0);
        const valveCheck = this.anatomy.checkValveResistance(
          nextCathPos.x,
          nextCathPos.y,
          this.ecg,
          elapsedSec
        );
        const valveFactor = valveCheck.blocked ? 0.25 : 1.0;
        if (valveCheck.blocked) {
          this.wallStress = Math.min(100, this.wallStress + 11 * dt);
          if (valveCheck.valve.type === 'tricuspid') {
            this.setAlert('24F CATHETER AT TRICUSPID — TRACK DURING DIASTOLE', 'warn', 1.2);
          } else if (valveCheck.valve.type === 'pulmonary') {
            this.setAlert('24F CATHETER AT PULMONARY VALVE — TRACK ON SYSTOLE', 'warn', 1.2);
          }
        }

        // Rigid catheter exerts outward radial load on tight turns
        if (bendAngle > 0.55) {
          this.wallStress = Math.min(100, this.wallStress + bendAngle * 10 * dt);
          // Lack of good distal wire purchase (< 5 nodes) risks slight prolapse on tight bends
          if (leadAvailable < 5.0) {
            this.prolapse = Math.min(1, this.prolapse + dt * 0.32);
          }
        }

        const cathAdvanceRate = 8.4 * bendResistance * valveFactor * prolapsePenalty;
        this.catheterProgress = Math.min(maxCathProgress, this.catheterProgress + cathAdvanceRate * dt);
      }
    }

    // Clamp catheterProgress safely to valid wire range
    this.catheterProgress = clamp(this.catheterProgress, 2.0, Math.max(2.0, this.nodes.length - 2.0));

    // ========= 4. STAGE 4 DOCKING CHECK (REQUIRES 24F ASPIRATION CATHETER AT CLOT!) =========
    const updatedCathTip = this.getCatheterTip();
    const distCathToDock = Math.hypot(
      updatedCathTip.x - clot.dockPoint.x,
      updatedCathTip.y - clot.dockPoint.y
    );
    const distCathToClot = Math.hypot(
      updatedCathTip.x - clot.clotCenter.x,
      updatedCathTip.y - clot.clotCenter.y
    );
    const distWireToDock = Math.hypot(tip.x - clot.dockPoint.x, tip.y - clot.dockPoint.y);
    const distWireToClot = Math.hypot(tip.x - clot.clotCenter.x, tip.y - clot.clotCenter.y);

    const canDock =
      !this.reperfused &&
      this.prolapse < 0.48 &&
      (distCathToDock < 38 || distCathToClot < clotActiveRadius + 22);

    this.wireAtClotNotCatheter =
      !canDock && !this.reperfused && (distWireToDock < 38 || distWireToClot < clotActiveRadius + 22);

    if (canDock && !this.dockedAtClot) {
      this.dockedAtClot = true;
      this.audio.playClotLock();
      if (this.haptics) this.haptics.clotLock();
      this.setAlert('24F CATHETER ENGAGED AT CLOT — HOLD ASPIRATE!', 'success', 3.0);
    } else if (!canDock) {
      this.dockedAtClot = false;
      if (this.wireAtClotNotCatheter && this.alertTimer <= 0) {
        this.setAlert('WIRE AT PE — TRACK 24F CATHETER OVER WIRE [CATH / ↑] TO ASPIRATE', 'info', 2.2);
      }
    }

    // ========= 5. PROLAPSE / LOOPING LOGIC =========
    this.wedged = blockedThisStep;
    if (blockedThisStep && (wireAdvance || cathAdvance) && !this.dockedAtClot) {
      this.prolapse = Math.min(1, this.prolapse + dt * 0.52);
      if (this.prolapse > 0.58) {
        if (!this.prolapseCounted) {
          this.prolapseEvents += 1;
          this.prolapseCounted = true;
          this.audio.playWhipTick();
          if (this.haptics) this.haptics.whipSnap();
        }
        this.setAlert('CATHETER PROLAPSING — RETRACT TO STRAIGHTEN!', 'danger', 1.6);
      }
    } else if (!wireAdvance && !cathAdvance) {
      this.prolapse = Math.max(0, this.prolapse - dt * 0.16);
    }

    // ========= 6. RV MYOCARDIUM IRRITATION & PVC TRIGGER =========
    if (inRV && !this.reperfused) {
      const rvTipCheck = this.anatomy.checkRVIrritation(tip.x, tip.y, systole);
      const rvCathCheck = this.anatomy.checkRVIrritation(updatedCathTip.x, updatedCathTip.y, systole);
      const roughWirePush = wireAdvance && systole > 0.62 && (tipQuery.sdf > -10 || blockedThisStep);
      // Heavy rigid 24F catheter pushing in the RV during systole irritates myocardium more strongly!
      const roughCathPush = cathAdvance && cathQuery.isRV && systole > 0.52 && cathQuery.sdf > -15;

      if (
        (rvTipCheck.irritated && (wireAdvance || systole > 0.52)) ||
        (rvCathCheck.irritated && cathAdvance) ||
        roughWirePush ||
        roughCathPush
      ) {
        const triggered = this.ecg.triggerPVC();
        this.wallStress = Math.min(100, this.wallStress + (roughCathPush ? 16 : 12) * dt);
        if (triggered) {
          tip.x -= 4.5;
          if (this.haptics) this.haptics.pvcThump();
          this.setAlert('PVC ARRHYTHMIA! EASE OFF RV WALL / RETRACT', 'danger', 2.0);
        }
      }
    }

    // Passive wall stress recovery
    if (!blockedThisStep && !wireAdvance && !cathAdvance) {
      this.wallStress = Math.max(0, this.wallStress - dt * 11);
    } else if (!blockedThisStep) {
      this.wallStress = Math.max(0, this.wallStress - dt * 3.5);
    }

    if (this.wallStress >= 100) {
      this.perforated = true;
      this.audio.setFluoroPedal(false);
      this.audio.setAspiration(0);
      this.audio.playComplicationAlarm();
      if (this.haptics) this.haptics.complication();
      return;
    }

    // ========= 7. STAGE 4 MECHANICAL THROMBECTOMY ASPIRATION =========
    if (this.dockedAtClot && input.aspirate && !this.reperfused) {
      this.aspirating = true;
      this.suctionPhase += dt;
      this.gulpTimer += dt;

      const wobble = Math.sin(this.suctionPhase * 3.7) * 0.65 + Math.cos(this.suctionPhase * 2.1) * 0.45;
      this.tipAngle = wrapAngle(this.tipAngle + wobble * dt * 1.15);

      const toClotAngle = Math.atan2(clot.clotCenter.y - updatedCathTip.y, clot.clotCenter.x - updatedCathTip.x);
      const alignErr = Math.abs(wrapAngle(toClotAngle - this.tipAngle));
      this.alignmentScore = clamp(1 - alignErr / 1.15, 0, 1);

      // Gently seat the 24F catheter mouth at the proximal thrombus face during vacuum engagement
      const cIdx = this.getCatheterIndex();
      const cNode = this.nodes[cIdx];
      cNode.x += (clot.dockPoint.x - cNode.x) * Math.min(1, dt * 1.8);
      cNode.y += (clot.dockPoint.y - cNode.y) * Math.min(1, dt * 1.8);

      const extractRate = 0.08 + 0.20 * this.alignmentScore;
      this.clotExtraction = Math.min(1, this.clotExtraction + extractRate * dt);
      this.audio.setAspiration(0.45 + 0.55 * this.alignmentScore);
      if (this.haptics) {
        this.haptics.updateAspiration(dt, true, this.alignmentScore, this.clotExtraction);
      }

      // Rhythmic satisfying "clot-chunk gulp" audio pop + haptic thump as thrombus breaks free!
      const gulpInterval = Math.max(0.24, 0.52 - this.clotExtraction * 0.24);
      if (this.gulpTimer >= gulpInterval) {
        this.gulpTimer = 0;
        this.audio.playClotGulp(this.clotExtraction);
        if (this.haptics) this.haptics.clotGulp();
      }

      if (Math.random() < 0.65) {
        this.clotDebris.push({
          x: clot.clotCenter.x + (Math.random() - 0.5) * 26,
          y: clot.clotCenter.y + (Math.random() - 0.5) * 26,
          r: 2.5 + Math.random() * 4.2,
          t: 0,
        });
      }

      if (this.clotExtraction >= 1) {
        this.reperfused = true;
        this.aspirating = false;
        this.audio.setAspiration(0);
        this.audio.playReperfusionChime();
        if (this.haptics) this.haptics.reperfusionBurst();
        this.setAlert('THROMBUS CLEARED — DISTAL REPERFUSION RESTORED!', 'success', 5.0);
        this.puffContrast(true);
        this._spawnReperfusionBlush();
      }
    } else {
      this.aspirating = false;
      this.gulpTimer = 0;
      this.audio.setAspiration(0);
      if (this.haptics) {
        this.haptics.updateAspiration(dt, false, 0, 0);
      }
    }

    if (this.reperfused) {
      this.reperfusionTimer += dt;
    }

    // ========= 8. COAXIAL RIGID CATHETER vs FLEXIBLE WIRE SHAFT SOLVER =========
    // Lock the rigid 24F catheter completely stationary whenever the user is NOT actively
    // advancing/retracting the catheter (so advancing the wire NEVER drags the catheter!)
    const lockCatheter = !cathAdvance && !cathRetract && !this.aspirating;
    this._solveShaftConstraints(systole, dt, wireRetract || cathRetract, lockCatheter);

    // ========= 9. UPDATE CONTRAST PLUME & DEBRIS =========
    this._updateContrast(dt, systole);
    this._updateClotDebris(dt);
  }

  _solveShaftConstraints(systole, dt, isRetracting = false, lockCatheter = false) {
    const start = this.anatomy.entryPoint;
    const n = this.nodes.length;
    if (n < 3) return;
    const cathIdx = this.getCatheterIndex();

    // When advancing/retracting ONLY the flexible wire, freeze nodes [0..ceil(catheterProgress)]
    // completely so getCatheterTip() has ZERO (0.000 px) drift while the wire glides freely out!
    const anchorIdx = lockCatheter ? Math.min(Math.ceil(this.catheterProgress), n - 2) : 0;
    const pinnedX = this.nodes[anchorIdx].x;
    const pinnedY = this.nodes[anchorIdx].y;

    // Cardiac sway & prolapse bowing (only affects free movable nodes!)
    for (let i = Math.max(1, anchorIdx + 1); i < n - 1; i++) {
      const node = this.nodes[i];
      const q = this.anatomy.queryPoint(node.x, node.y, systole);
      const isRigidCatheter = i <= cathIdx;
      if (q.isRV) {
        node.x -= systole * (isRigidCatheter ? 7 : 20) * dt;
      }
      if (!isRetracting && this.prolapse > 0.08 && q.isChamber) {
        const bowDirX = q.vesselId === 'right_atrium' ? -1 : 1;
        const bowDirY = q.vesselId === 'right_atrium' ? 0.3 : 0.45;
        const bowFactor = isRigidCatheter ? 0.72 : 1.15;
        node.x += bowDirX * this.prolapse * 110 * bowFactor * dt;
        node.y += bowDirY * this.prolapse * 80 * bowFactor * dt;
      }
    }

    // Iterative distance + flexural rigidity + vessel wall containment
    const iterations = isRetracting ? 10 : 8;
    for (let iter = 0; iter < iterations; iter++) {
      this.nodes[0].x = start.x;
      this.nodes[0].y = start.y;
      if (lockCatheter) {
        this.nodes[anchorIdx].x = pinnedX;
        this.nodes[anchorIdx].y = pinnedY;
      }

      // Distance constraints strictly from anchorIdx forward (parked catheter shaft is untouched!)
      for (let i = anchorIdx; i < n - 1; i++) {
        const a = this.nodes[i];
        const b = this.nodes[i + 1];
        const dx = b.x - a.x;
        const dy = b.y - a.y;
        const dist = Math.hypot(dx, dy) || 0.001;
        const target = this.segLen * (1 + (isRetracting ? 0 : this.prolapse * 0.14));
        const diff = (dist - target) / dist;

        if (i === anchorIdx) {
          b.x -= dx * diff;
          b.y -= dy * diff;
        } else if (i + 1 === n - 1) {
          a.x += dx * diff * (isRetracting ? 0.5 : 0.85);
          a.y += dy * diff * (isRetracting ? 0.5 : 0.85);
          if (isRetracting) {
            b.x -= dx * diff * 0.5;
            b.y -= dy * diff * 0.5;
          }
        } else {
          a.x += dx * diff * 0.5;
          a.y += dy * diff * 0.5;
          b.x -= dx * diff * 0.5;
          b.y -= dy * diff * 0.5;
        }
      }

      // Differential Flexural Rigidity:
      // - Rigid 24F Aspiration Catheter (i <= cathIdx): VERY stiff (0.62) + wide-span straightening!
      // - Flexible 0.035" Glidewire (i > cathIdx): supple & nimble (0.09, or 0.42 when retracting)!
      for (let i = Math.max(1, anchorIdx + 1); i < n - 1; i++) {
        const isRigidCatheter = i <= cathIdx;
        const prev = this.nodes[i - 1];
        const curr = this.nodes[i];
        const next = this.nodes[i + 1];
        const midX = (prev.x + next.x) * 0.5;
        const midY = (prev.y + next.y) * 0.5;
        const stiff = isRigidCatheter ? 0.62 : isRetracting ? 0.42 : 0.09;
        curr.x += (midX - curr.x) * stiff;
        curr.y += (midY - curr.y) * stiff;

        // Extra long-span beam rigidity for the 24F large-bore catheter shaft!
        if (isRigidCatheter && i >= 2 && i + 2 <= cathIdx) {
          const prev2 = this.nodes[i - 2];
          const next2 = this.nodes[i + 2];
          const spanMidX = (prev2.x + next2.x) * 0.5;
          const spanMidY = (prev2.y + next2.y) * 0.5;
          curr.x += (spanMidX - curr.x) * 0.28;
          curr.y += (spanMidY - curr.y) * 0.28;
        }
      }

      // Keep movable nodes safely inside the vessel lumen
      for (let i = Math.max(1, anchorIdx + 1); i < n; i++) {
        const node = this.nodes[i];
        const q = this.anatomy.queryPoint(node.x, node.y, systole);
        const margin = i <= cathIdx ? -4.2 : -2.4;
        if (q.sdf > margin) {
          const norm = this.anatomy.getWallNormal(node.x, node.y, systole);
          const push = q.sdf - margin;
          node.x -= norm.x * push;
          node.y -= norm.y * push;
        }
      }
    }
  }

  _updateContrast(dt, systole) {
    const clot = this.anatomy.caseConfig;
    const clotBlockR = clot.clotRadius * (1 - this.clotExtraction * 0.85) + 4;

    for (let i = this.contrastPuffs.length - 1; i >= 0; i--) {
      const p = this.contrastPuffs[i];
      p.life += dt;
      if (p.life >= p.maxLife) {
        this.contrastPuffs.splice(i, 1);
        continue;
      }

      const q = this.anatomy.queryPoint(p.x, p.y, systole);
      const pulseBoost = (q.stage >= 2 ? 0.65 + 1.15 * systole : 1.0) * (p.powerBoost || 1.0);

      // At major bifurcations during DSA power injection, scatter particles laterally
      // so both RPA and LPA (and lobar branches) fill symmetrically!
      let targetVx = q.flowX * pulseBoost;
      let targetVy = q.flowY * pulseBoost;
      if (p.isDSA && Math.abs(p.y - 505) < 38 && Math.abs(p.x - 26) < 42) {
        // Pulmonary artery T5 bifurcation split into RPA (left) & LPA (right)!
        const branchSign = i % 2 === 0 ? -1 : 1;
        targetVx += branchSign * 175;
        targetVy *= 0.4;
      }

      p.vx += (targetVx - p.vx) * Math.min(1, dt * 3.4);
      p.vy += (targetVy - p.vy) * Math.min(1, dt * 3.4);

      // Swirling turbulence (stronger during high-pressure power injection)
      const turb = p.isDSA ? 115 : 52;
      p.vx += (Math.random() - 0.5) * turb * dt;
      p.vy += (Math.random() - 0.5) * turb * dt;

      // Blocked by thrombus -> dye pools & swirls at proximal face (meniscus cutoff!)
      if (!this.reperfused) {
        const dx = p.x - clot.clotCenter.x;
        const dy = p.y - clot.clotCenter.y;
        const d = Math.hypot(dx, dy);
        if (d < clotBlockR + 10) {
          const nx = dx / (d || 1);
          const ny = dy / (d || 1);
          p.vx = nx * 24 + (Math.random() - 0.5) * 35;
          p.vy = ny * 24 + (Math.random() - 0.5) * 35;
          this.anatomy.clotDiscovery = Math.min(1, this.anatomy.clotDiscovery + dt * 1.4);
        }
      }

      p.x += p.vx * dt;
      p.y += p.vy * dt;

      // Keep dye within vessel walls
      if (q.sdf > -3) {
        const norm = this.anatomy.getWallNormal(p.x, p.y, systole);
        p.x -= norm.x * (q.sdf + 3);
        p.y -= norm.y * (q.sdf + 3);
        p.vx *= 0.55;
        p.vy *= 0.55;
      }

      // Permanently DISCOVER vessels wherever radiopaque contrast washes!
      this.anatomy.discoverAt(p.x, p.y, p.isDSA ? 22 : 14, p.isDSA ? dt * 3.6 : dt * 2.1);

      p.radius += (p.isDSA ? 3.5 : 4.2) * dt;
      const frac = p.life / p.maxLife;
      p.alpha = frac < 0.1 ? frac / 0.1 : Math.pow(1 - (frac - 0.1) / 0.9, 1.3);
    }
  }

  _updateClotDebris(dt) {
    const mouth = this.getCatheterTip();
    for (let i = this.clotDebris.length - 1; i >= 0; i--) {
      const d = this.clotDebris[i];
      d.t += dt * 3.2;
      d.x += (mouth.x - d.x) * Math.min(1, dt * 10.0);
      d.y += (mouth.y - d.y) * Math.min(1, dt * 10.0);
      if (d.t >= 1 || Math.hypot(mouth.x - d.x, mouth.y - d.y) < 6) {
        this.clotDebris.splice(i, 1);
      }
    }
  }

  _spawnReperfusionBlush() {
    this.reperfusionParticles = [];
    for (const c of this.anatomy.capsules) {
      if (!c.isDistalTarget) continue;
      for (let k = 0; k < 10; k++) {
        const t = k / 10;
        this.reperfusionParticles.push({
          x: c.ax + (c.bx - c.ax) * t + (Math.random() - 0.5) * 14,
          y: c.ay + (c.by - c.ay) * t + (Math.random() - 0.5) * 14,
          r: 12 + Math.random() * 16,
          delay: t * 0.7 + Math.random() * 0.35,
        });
      }
    }
  }
}
