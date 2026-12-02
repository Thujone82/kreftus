/**
 * HapticsEngine - High-intensity tactile feedback across iPhone & Android:
 * - Android / Web Vibration API: heavy continuous vacuum chugging patterns +
 *   strong clot-gulp slams & reperfusion burst
 * - iPhone Safari (iOS 17.4+): 3-switch alternating <input type="checkbox" switch>
 *   Taptic Engine pool firing rapid-fire hardware pulses during aspiration +
 *   active touch-gesture reinforcement
 * - High-punch visual micro-rumble amplitude exported to fluoroscopy viewport
 */
export class HapticsEngine {
  constructor() {
    this.enabled = true;
    this.hasVibrate = typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function';
    this.iosLabels = [];
    this.iosPoolIdx = 0;

    // Tactile visual rumble state
    this.rumbleAmplitude = 0;
    this.aspPulseTimer = 0;
    this.lastIosTapMs = 0;

    this._initIosTapticPool();
  }

  _initIosTapticPool() {
    if (typeof document === 'undefined') return;
    try {
      const wrap = document.createElement('div');
      wrap.setAttribute('aria-hidden', 'true');
      wrap.style.cssText =
        'position:fixed;top:-9999px;left:-9999px;width:1px;height:1px;opacity:0.001;pointer-events:none;overflow:hidden;';

      // 3 alternating native iOS switch elements prevent single-element debounce during rapid aspiration bursts!
      for (let i = 0; i < 3; i++) {
        const id = `ir-ios-taptic-switch-${i}`;
        const input = document.createElement('input');
        input.type = 'checkbox';
        input.id = id;
        input.setAttribute('switch', '');
        input.tabIndex = -1;

        const label = document.createElement('label');
        label.htmlFor = id;
        label.appendChild(input);
        wrap.appendChild(label);
        this.iosLabels.push(label);
      }
      document.body.appendChild(wrap);
    } catch (_) {}
  }

  _fireIosTaptic(minGapMs = 28) {
    if (!this.iosLabels.length) return;
    const now = performance.now();
    if (now - this.lastIosTapMs < minGapMs) return;
    this.lastIosTapMs = now;
    try {
      const label = this.iosLabels[this.iosPoolIdx];
      this.iosPoolIdx = (this.iosPoolIdx + 1) % this.iosLabels.length;
      label.click();
    } catch (_) {}
  }

  _trigger(vibratePattern, iosPulses = 1, visualKick = 0, iosSpacingMs = 45) {
    if (!this.enabled) return;
    if (visualKick > 0) {
      this.rumbleAmplitude = Math.min(1.35, Math.max(this.rumbleAmplitude, visualKick));
    }

    if (this.hasVibrate) {
      try {
        navigator.vibrate(vibratePattern);
      } catch (_) {}
    }

    if (iosPulses >= 1) {
      this._fireIosTaptic(24);
      for (let i = 1; i < iosPulses; i++) {
        setTimeout(() => this._fireIosTaptic(22), i * iosSpacingMs);
      }
    }
  }

  /**
   * Direct user-gesture Taptic kick (called during active touchmove/pointerdown on Aspirate)
   * Guarantees maximum iOS Safari Taptic responsiveness!
   */
  aspirateGesturePulse() {
    if (!this.enabled) return;
    this._fireIosTaptic(34);
    if (this.hasVibrate) {
      try { navigator.vibrate(55); } catch (_) {}
    }
  }

  /**
   * High-intensity continuous vacuum aspiration haptics (called each frame while aspirating).
   * Ramps up speed and strength as thrombus extraction climbs 0% -> 100%!
   */
  updateAspiration(dt, active, alignment = 1, progress = 0) {
    this.rumbleAmplitude = Math.max(0, this.rumbleAmplitude - dt * 4.2);

    if (!active || !this.enabled) {
      this.aspPulseTimer = 0;
      return;
    }

    // Strong continuous vacuum chassis rumble floor while holding Aspirate
    const baseRumble = 0.45 + alignment * 0.42 + progress * 0.38;
    this.rumbleAmplitude = Math.max(this.rumbleAmplitude, baseRumble);

    // Rapid heavy chugging vacuum motor pulses (~82ms -> ~44ms crescendo!)
    const interval = 0.082 - progress * 0.038;
    this.aspPulseTimer += dt;
    if (this.aspPulseTimer >= interval) {
      this.aspPulseTimer = 0;
      const pulseMs = Math.round(52 + alignment * 30 + progress * 26);
      this._trigger([pulseMs, 16], 2, baseRumble + 0.18, 32);
    }
  }

  /** Heavy, juicy slam whenever a clot chunk gets gulped into the 24F catheter */
  clotGulp() {
    this._trigger([135, 22, 105], 3, 1.25, 34);
  }

  /** Crisp double-tap when 24F catheter locks onto the thrombus face */
  clotLock() {
    this._trigger([35, 30, 65], 2, 0.5, 48);
  }

  /** Celebratory crescendo haptic burst upon 100% TIMI 3 reperfusion! */
  reperfusionBurst() {
    this._trigger([85, 28, 110, 28, 165, 32, 240], 5, 1.35, 48);
  }

  /** Power-injector rumble when taking a DSA run */
  dsaPowerInject() {
    this._trigger([45, 30, 70, 30, 90, 30, 70], 3, 0.45, 75);
  }

  /** Irregular ventricular ectopic double-thump on PVC */
  pvcThump() {
    this._trigger([48, 55, 75], 2, 0.6, 55);
  }

  /** Soft hydraulic detent on contrast puff */
  contrastPuff() {
    this._trigger([22, 20, 32], 1, 0.22);
  }

  /** Crisp detent click when toggling WIRE / CATH or calibrating */
  deviceToggle() {
    this._trigger(16, 1, 0);
  }

  /** Sharp snap on catheter whip or prolapse onset */
  whipSnap() {
    this._trigger(36, 1, 0.36);
  }

  /** Emergency vibration on vessel perforation */
  complication() {
    this._trigger([110, 55, 110, 55, 180], 4, 1.2, 55);
  }
}
