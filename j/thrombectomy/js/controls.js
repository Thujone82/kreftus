/**
 * InputController - Unified iPhone Gyroscope (DeviceOrientationEvent with iOS
 * permission gate + zero calibration), Multi-Touch Ergonomic Thumb Controls,
 * Desktop Keyboard Controls, and Canvas Drag Fallback.
 */

function clamp(v, lo, hi) {
  return v < lo ? lo : v > hi ? hi : v;
}

export class InputController {
  constructor(elements, callbacks) {
    this.el = elements;
    this.cb = callbacks;

    this.gyroSupported =
      typeof window.DeviceOrientationEvent !== 'undefined' ||
      typeof window.DeviceMotionEvent !== 'undefined';
    this.gyroActive = false;
    this.gyroPermissionGranted = false;
    this.hasSensorSample = false;
    this.gyroCalibrated = false;
    this.zeroRollDeg = 0;
    this.zeroPitchDeg = 45;
    this.rawRollDeg = 0;
    this.rawPitchDeg = 45;
    this.currentDeltaDeg = 0;
    this.usingMotionGravity = false;
    this.gyroSteer = 0;
    this.gyroPitch = 0;

    // Keyboard state
    this.keys = new Set();

    // Touch button state
    this.touchAdvance = false;
    this.touchRetract = false;
    this.touchAspirate = false;

    // Independent active device selector ('wire' | 'catheter')
    this.activeDevice = 'wire';

    // Optional canvas horizontal drag fallback
    this.dragActive = false;
    this.dragOriginX = 0;
    this.dragSteer = 0;

    this._onOrientation = this._handleOrientation.bind(this);
    this._onMotion = this._handleMotion.bind(this);
    this._bindButtons();
    this._bindKeyboard();
    this._bindCanvasDrag();
  }

  setActiveDevice(device) {
    this.activeDevice = device === 'catheter' ? 'catheter' : 'wire';
    if (this.el.btnModeWire) {
      this.el.btnModeWire.classList.toggle('active', this.activeDevice === 'wire');
    }
    if (this.el.btnModeCath) {
      this.el.btnModeCath.classList.toggle('active', this.activeDevice === 'catheter');
    }
    if (this.el.btnAdvance) {
      this.el.btnAdvance.classList.toggle('cath-mode', this.activeDevice === 'catheter');
    }
    if (this.el.advanceTitle) {
      this.el.advanceTitle.textContent = this.activeDevice === 'catheter' ? 'ADV 24F' : 'ADV WIRE';
    }
    if (this.el.retractTitle) {
      this.el.retractTitle.textContent = this.activeDevice === 'catheter' ? 'RET 24F' : 'RET WIRE';
    }
    if (this.cb.onDeviceChange) {
      this.cb.onDeviceChange(this.activeDevice);
    }
  }

  /**
   * MUST be called as the VERY FIRST action inside a direct user click/tap handler on iOS Safari!
   * Requests both DeviceOrientationEvent and DeviceMotionEvent permissions simultaneously
   * so gravity-vector roll works with zero gimbal lock at ANY holding angle (flat to vertical).
   */
  async requestGyroPermission() {
    if (!this.gyroSupported) {
      return 'KEYS / TOUCH MODE';
    }

    const isSecure =
      window.isSecureContext ||
      window.location.protocol === 'https:' ||
      window.location.hostname === 'localhost' ||
      window.location.hostname === '127.0.0.1';
    if (!isSecure) {
      return 'HTTPS REQUIRED FOR GYRO';
    }

    try {
      const promises = [];
      const hasOrientReq =
        typeof window.DeviceOrientationEvent !== 'undefined' &&
        typeof window.DeviceOrientationEvent.requestPermission === 'function';
      const hasMotionReq =
        typeof window.DeviceMotionEvent !== 'undefined' &&
        typeof window.DeviceMotionEvent.requestPermission === 'function';

      if (hasOrientReq) {
        promises.push(
          window.DeviceOrientationEvent.requestPermission().catch(() => 'denied')
        );
      }
      if (hasMotionReq) {
        promises.push(
          window.DeviceMotionEvent.requestPermission().catch(() => 'denied')
        );
      }

      if (promises.length > 0) {
        const results = await Promise.all(promises);
        if (results.includes('granted')) {
          this.gyroPermissionGranted = true;
          this._startGyroListeners();
          return 'GYRO ACTIVE';
        }
        return 'GYRO DENIED · CHECK SAFARI SETTINGS';
      } else {
        this.gyroPermissionGranted = true;
        this._startGyroListeners();
        return 'GYRO READY / KEYS';
      }
    } catch (err) {
      console.warn('Gyro permission error:', err);
      return 'KEYS / TOUCH MODE';
    }
  }

  _startGyroListeners() {
    window.removeEventListener('deviceorientation', this._onOrientation, true);
    window.removeEventListener('devicemotion', this._onMotion, true);
    window.addEventListener('deviceorientation', this._onOrientation, true);
    window.addEventListener('devicemotion', this._onMotion, true);
    this.gyroCalibrated = false;
    this.gravitySign = /iPad|iPhone|iPod/i.test(navigator.userAgent || '') ? 1 : -1;
    this.lastLatGravity = 0;
  }

  calibrateZero() {
    if (!this.hasSensorSample) {
      this.gyroCalibrated = false;
      this.gyroSteer = 0;
      this.gyroPitch = 0;
      return;
    }
    this.zeroRollDeg = this.rawRollDeg;
    this.zeroPitchDeg = this.rawPitchDeg;
    this.gyroCalibrated = true;
    this.gyroSteer = 0;
    this.gyroPitch = 0;
    this.currentDeltaDeg = 0;
  }

  resetInputs() {
    this.keys.clear();
    this.touchAdvance = false;
    this.touchRetract = false;
    this.touchAspirate = false;
    this.dragActive = false;
    this.dragSteer = 0;
    if (this.el.btnAdvance) this.el.btnAdvance.classList.remove('pressed');
    if (this.el.btnRetract) this.el.btnRetract.classList.remove('pressed');
    if (this.el.btnAspirate) this.el.btnAspirate.classList.remove('pressed');
  }

  _applyTiltSample(rollDeg, pitchDeg) {
    this.rawRollDeg = rollDeg;
    this.rawPitchDeg = pitchDeg;
    this.hasSensorSample = true;
    this.gyroActive = true;

    if (!this.gyroCalibrated) {
      this.zeroRollDeg = rollDeg;
      this.zeroPitchDeg = pitchDeg;
      this.gyroCalibrated = true;
      return;
    }

    const dRoll = rollDeg - this.zeroRollDeg;
    const dPitch = pitchDeg - this.zeroPitchDeg;
    this.currentDeltaDeg = dRoll;

    // Small 2.0 deg deadzone, full deflection at ±22 deg tilt (responsive & smooth!)
    const dz = 2.0;
    let normSteer = 0;
    if (Math.abs(dRoll) > dz) {
      normSteer = clamp((dRoll - Math.sign(dRoll) * dz) / 22, -1, 1);
    }
    const normPitch = clamp(dPitch / 30, -1, 1);

    this.gyroSteer += (normSteer - this.gyroSteer) * 0.34;
    this.gyroPitch += (normPitch - this.gyroPitch) * 0.24;
  }

  /**
   * Primary iPhone steering sensor: gravity vector from DeviceMotionEvent.
   * Zero Euler gimbal lock whether phone is held flat, at 45°, or upright at 90°!
   */
  _handleMotion(e) {
    const g = e.accelerationIncludingGravity;
    if (!g || (g.x === null && g.y === null)) return;
    const gx = g.x || 0;
    const gy = g.y || 0;
    const gz = g.z || 0;
    const mag = Math.hypot(gx, gy, gz);
    if (mag < 1.0) return;

    const orient = (screen.orientation && screen.orientation.angle) || window.orientation || 0;
    let lat = gx;
    let fwd = gy;
    if (orient === 90) {
      lat = -gy;
      fwd = gx;
    } else if (orient === -90 || orient === 270) {
      lat = gy;
      fwd = -gx;
    }

    this.lastLatGravity = lat;
    const sign = this.gravitySign || 1;
    const rollDeg = Math.asin(clamp((lat * sign) / mag, -1, 1)) * (180 / Math.PI);
    const pitchDeg = Math.asin(clamp((-fwd * sign) / mag, -1, 1)) * (180 / Math.PI);

    this.usingMotionGravity = true;
    this._applyTiltSample(rollDeg, pitchDeg);
  }

  /** Fallback orientation sensor & automatic gravity-sign verification */
  _handleOrientation(e) {
    if (e.gamma === null || e.beta === null) return;

    const angle = (screen.orientation && screen.orientation.angle) || window.orientation || 0;
    let gamma = e.gamma;
    let beta = e.beta;
    if (angle === 90) {
      gamma = e.beta;
      beta = -e.gamma;
    } else if (angle === -90 || angle === 270) {
      gamma = -e.beta;
      beta = e.gamma;
    }

    // Cross-verify gravity sign when phone is not near gimbal lock (|beta| < 65)
    if (this.usingMotionGravity) {
      if (Math.abs(beta) < 65 && Math.abs(gamma) > 10 && Math.abs(this.lastLatGravity) > 1.2) {
        const expectedSign = Math.sign(gamma) * Math.sign(this.lastLatGravity);
        if (expectedSign !== 0 && expectedSign !== this.gravitySign) {
          this.gravitySign = expectedSign;
          this.gyroCalibrated = false;
        }
      }
      return;
    }

    this._applyTiltSample(gamma, beta);
  }

  _bindHoldButton(btn, onChange) {
    if (!btn) return;
    const down = (e) => {
      e.preventDefault();
      if (btn.disabled) return;
      if (btn.setPointerCapture && e.pointerId !== undefined) {
        try { btn.setPointerCapture(e.pointerId); } catch (_) {}
      }
      btn.classList.add('pressed');
      onChange(true);
    };
    const up = (e) => {
      if (e) e.preventDefault();
      btn.classList.remove('pressed');
      onChange(false);
    };
    btn.addEventListener('pointerdown', down);
    btn.addEventListener('pointerup', up);
    btn.addEventListener('pointercancel', up);
    btn.addEventListener('lostpointercapture', up);
  }

  _bindButtons() {
    this._bindHoldButton(this.el.btnAdvance, (v) => {
      this.touchAdvance = v;
    });
    this._bindHoldButton(this.el.btnRetract, (v) => {
      this.touchRetract = v;
    });
    this._bindHoldButton(this.el.btnAspirate, (v) => {
      this.touchAspirate = v;
    });

    if (this.el.btnContrast) {
      this.el.btnContrast.addEventListener('pointerdown', (e) => {
        e.preventDefault();
        this.el.btnContrast.classList.add('pressed');
        this.cb.onContrastPuff();
        setTimeout(() => this.el.btnContrast.classList.remove('pressed'), 160);
      });
    }

    if (this.el.btnDsaRun) {
      this.el.btnDsaRun.addEventListener('pointerdown', (e) => {
        e.preventDefault();
        this.el.btnDsaRun.classList.add('pressed');
        if (this.cb.onDSARun) this.cb.onDSARun();
        setTimeout(() => this.el.btnDsaRun.classList.remove('pressed'), 200);
      });
    }

    if (this.el.btnModeWire) {
      this.el.btnModeWire.addEventListener('pointerdown', (e) => {
        e.preventDefault();
        this.setActiveDevice('wire');
      });
    }
    if (this.el.btnModeCath) {
      this.el.btnModeCath.addEventListener('pointerdown', (e) => {
        e.preventDefault();
        this.setActiveDevice('catheter');
      });
    }
  }

  _bindKeyboard() {
    window.addEventListener('keydown', (e) => {
      if (['Space', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Tab'].includes(e.code)) {
        e.preventDefault();
      }
      this.keys.add(e.code);

      if (e.code === 'Tab' && !e.repeat) {
        this.setActiveDevice(this.activeDevice === 'wire' ? 'catheter' : 'wire');
      } else if (e.code === 'Digit1' && !e.repeat) {
        this.setActiveDevice('wire');
      } else if (e.code === 'Digit2' && !e.repeat) {
        this.setActiveDevice('catheter');
      } else if (e.code === 'KeyC' && !e.repeat) {
        this.cb.onContrastPuff();
        if (this.el.btnContrast) {
          this.el.btnContrast.classList.add('pressed');
          setTimeout(() => this.el.btnContrast.classList.remove('pressed'), 160);
        }
      } else if (e.code === 'KeyF' && !e.repeat) {
        if (this.cb.onDSARun) this.cb.onDSARun();
        if (this.el.btnDsaRun) {
          this.el.btnDsaRun.classList.add('pressed');
          setTimeout(() => this.el.btnDsaRun.classList.remove('pressed'), 200);
        }
      } else if (e.code === 'KeyG' && !e.repeat) {
        this.cb.onTogglePhosphor();
      } else if (e.code === 'KeyR' && !e.repeat) {
        this.calibrateZero();
        if (this.cb.onCalibrate) this.cb.onCalibrate();
      }
    });

    window.addEventListener('keyup', (e) => {
      this.keys.delete(e.code);
    });

    window.addEventListener('blur', () => {
      this.keys.clear();
      this.touchAdvance = false;
      this.touchRetract = false;
      this.touchAspirate = false;
      this.dragActive = false;
      this.dragSteer = 0;
    });
  }

  _bindCanvasDrag() {
    const canvas = this.el.canvas;
    if (!canvas) return;
    canvas.addEventListener('pointerdown', (e) => {
      this.dragActive = true;
      this.dragOriginX = e.clientX;
      this.dragSteer = 0;
    });
    canvas.addEventListener('pointermove', (e) => {
      if (!this.dragActive) return;
      this.dragSteer = clamp((e.clientX - this.dragOriginX) / 70, -1, 1);
    });
    const endDrag = () => {
      this.dragActive = false;
      this.dragSteer = 0;
    };
    canvas.addEventListener('pointerup', endDrag);
    canvas.addEventListener('pointercancel', endDrag);
  }

  getInputState() {
    let keySteer = 0;
    if (this.keys.has('ArrowLeft') || this.keys.has('KeyA')) keySteer -= 1;
    if (this.keys.has('ArrowRight') || this.keys.has('KeyD')) keySteer += 1;

    // Priority: Keyboard -> Canvas Drag -> Gyroscope
    let steer = 0;
    let modeLabel = 'KEYS / DRAG';
    if (keySteer !== 0) {
      steer = keySteer;
      modeLabel = 'KEYBOARD STEER';
    } else if (this.dragActive) {
      steer = this.dragSteer;
      modeLabel = 'TOUCH DRAG';
    } else if (this.gyroActive) {
      steer = this.gyroSteer;
      const deg = Math.round(this.currentDeltaDeg);
      const sign = deg > 0 ? '+' : '';
      modeLabel = `GYRO ${sign}${deg}°`;
    }

    const primaryAdvance = this.touchAdvance || this.keys.has('Space');
    const primaryRetract = this.touchRetract || this.keys.has('ShiftLeft') || this.keys.has('ShiftRight');
    const aspirate = this.touchAspirate || this.keys.has('KeyE');

    // Direct independent desktop shortcuts for rigid 24F catheter (ArrowUp/W advance, ArrowDown/S retract)
    const directCathAdv = this.keys.has('ArrowUp') || this.keys.has('KeyW');
    const directCathRet = this.keys.has('ArrowDown') || this.keys.has('KeyS');

    const wireAdvance = this.activeDevice === 'wire' && primaryAdvance;
    const wireRetract = this.activeDevice === 'wire' && primaryRetract;
    const catheterAdvance = (this.activeDevice === 'catheter' && primaryAdvance) || directCathAdv;
    const catheterRetract = (this.activeDevice === 'catheter' && primaryRetract) || directCathRet;

    // Reflect active visual focus if using direct ↑/↓ catheter keys
    const effectiveDevice = directCathAdv || directCathRet ? 'catheter' : this.activeDevice;

    // Sync button pressed visual states with desktop keys
    if (this.el.btnAdvance) this.el.btnAdvance.classList.toggle('pressed', primaryAdvance);
    if (this.el.btnRetract) this.el.btnRetract.classList.toggle('pressed', primaryRetract);
    if (this.el.btnAspirate && !this.el.btnAspirate.disabled) {
      this.el.btnAspirate.classList.toggle('pressed', aspirate);
    }

    return {
      steer,
      pitch: this.gyroPitch,
      activeDevice: effectiveDevice,
      wireAdvance,
      wireRetract,
      catheterAdvance,
      catheterRetract,
      advance: primaryAdvance,
      retract: primaryRetract,
      aspirate,
      modeLabel: `${effectiveDevice === 'catheter' ? '24F CATH' : 'WIRE'} · ${modeLabel}`,
    };
  }
}
