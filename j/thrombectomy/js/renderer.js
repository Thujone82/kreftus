/**
 * FluoroRenderer - Anatomically proportioned C-arm Fluoroscopy & Digital Subtraction
 * Angiography (DSA) renderer for "PE Thrombectomy: Fluoroscopy Run".
 *
 * Bony landmarks:
 * - Exact 12 Thoracic vertebrae (T1-T12) + 5 Lumbar vertebrae (L1-L5) + Sacrum
 * - Exact 12 pairs of human ribs (true 1-7, false 8-10, floating 11-12) + Clavicles
 * - Anatomical Pelvis (iliac wings, SI joints, acetabula, obturator rings, femoral heads)
 * - Bilateral Kidney shadows (T12-L3), Respiring Hemidiaphragms (T9-T10), Beating Heart (T5-T9)
 *
 * Vascular Discovery & DSA:
 * - Undiscovered vessels & thrombus are INVISIBLE on plain fluoroscopy
 * - Contrast puffs & "Take DSA Run" power injections permanently discover vessels as a roadmap
 * - During active "Take DSA Run", bony anatomy digitally subtracts away like real cath-lab DSA!
 */

import { VERTEBRAE } from './anatomy.js';

function clamp(v, lo, hi) {
  return v < lo ? lo : v > hi ? hi : v;
}

export class FluoroRenderer {
  constructor(canvas, anatomy, ecg) {
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d');
    this.anatomy = anatomy;
    this.ecg = ecg;

    this.mode = 'mono'; // 'mono' | 'phosphor'
    this.camX = anatomy.entryPoint.x + 30;
    this.camY = anatomy.entryPoint.y - 105;
    this.camZoom = 1.05;

    // Pre-generate tileable X-ray quantum mottle noise texture
    this.noiseCanvas = document.createElement('canvas');
    this.noiseCanvas.width = 160;
    this.noiseCanvas.height = 160;
    const nctx = this.noiseCanvas.getContext('2d');
    const img = nctx.createImageData(160, 160);
    for (let i = 0; i < img.data.length; i += 4) {
      const v = Math.random() * 255;
      img.data[i] = v;
      img.data[i + 1] = v;
      img.data[i + 2] = v;
      img.data[i + 3] = 17;
    }
    nctx.putImageData(img, 0, 0);
  }

  setMode(mode) {
    this.mode = mode;
  }

  setAnatomy(anatomy) {
    this.anatomy = anatomy;
    this.camX = anatomy.entryPoint.x + 35;
    this.camY = anatomy.entryPoint.y - 100;
  }

  resize() {
    const parent = this.canvas.parentElement;
    if (!parent) return;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const w = parent.clientWidth;
    const h = parent.clientHeight;
    if (this.canvas.width !== Math.floor(w * dpr) || this.canvas.height !== Math.floor(h * dpr)) {
      this.canvas.width = Math.floor(w * dpr);
      this.canvas.height = Math.floor(h * dpr);
    }
  }

  render(catheter, timeSec, dt) {
    this.resize();
    const ctx = this.ctx;
    const w = this.canvas.width;
    const h = this.canvas.height;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    // Smooth C-arm panning camera following the active device (Wire or 24F Catheter)
    const tip = catheter.getTip();
    const cathTip = catheter.getCatheterTip();
    const focusPt = catheter.activeDevice === 'catheter' ? cathTip : tip;
    let targetX = focusPt.x + (catheter.activeDevice === 'wire' ? Math.cos(catheter.tipAngle) * 34 : 0);
    let targetY = focusPt.y + (catheter.activeDevice === 'wire' ? Math.sin(catheter.tipAngle) * 34 : -20);
    let targetZoom = Math.min(w, h) / (460 * dpr);

    // Pull camera back gently during active DSA Run or Stage 3 so full vascular tree is visible!
    if (catheter.dsaActive) {
      targetZoom *= 0.80;
      targetX = focusPt.x * 0.55;
      targetY = focusPt.y - 45;
    } else if (catheter.currentStage === 3) {
      targetZoom *= 0.84;
      targetX = focusPt.x * 0.72 + (this.anatomy.clotDiscovery > 0.2 ? this.anatomy.caseConfig.clotCenter.x * 0.28 : 0);
      targetY = focusPt.y * 0.82 + 540 * 0.18;
    } else if (catheter.dockedAtClot || catheter.reperfused) {
      targetZoom *= 1.06;
      targetX = this.anatomy.caseConfig.clotCenter.x * 0.6 + cathTip.x * 0.4;
      targetY = this.anatomy.caseConfig.clotCenter.y * 0.6 + cathTip.y * 0.4;
    }

    targetZoom = clamp(targetZoom, 0.56, 1.42) * dpr;

    this.camX += (targetX - this.camX) * Math.min(1, dt * 4.5);
    this.camY += (targetY - this.camY) * Math.min(1, dt * 4.5);
    this.camZoom += (targetZoom - this.camZoom) * Math.min(1, dt * 3.0);

    const isPhosphor = this.mode === 'phosphor';
    const dsa = catheter.dsaMaskAlpha || 0;
    const pal = isPhosphor
      ? {
          bgCenter: dsa > 0.15 ? '#a9e2b0' : '#95d69c',
          bgEdge: dsa > 0.15 ? '#4c8656' : '#275731',
          bone: 'rgba(18, 46, 22, 0.20)',
          boneEdge: 'rgba(14, 38, 18, 0.27)',
          heartShadow: 'rgba(18, 52, 24, 0.22)',
          vesselRoad: '12, 42, 18',
          vesselEdge: '10, 38, 16',
          contrast: '6, 24, 9',
          wire: '#041206',
          catheter: '#07220d',
          clotFill: 'rgba(195, 248, 200, 0.82)',
          clotRim: 'rgba(8, 30, 12, 0.88)',
          overlayInk: 'rgba(10, 35, 14, 0.78)',
        }
      : {
          bgCenter: dsa > 0.15 ? '#dce2e6' : '#cfd6da',
          bgEdge: dsa > 0.15 ? '#a2acb3' : '#7b868d',
          bone: 'rgba(38, 44, 49, 0.18)',
          boneEdge: 'rgba(28, 34, 38, 0.26)',
          heartShadow: 'rgba(30, 37, 42, 0.21)',
          vesselRoad: '24, 32, 38',
          vesselEdge: '16, 24, 30',
          contrast: '10, 14, 18',
          wire: '#080b0e',
          catheter: '#12181d',
          clotFill: 'rgba(222, 228, 232, 0.82)',
          clotRim: 'rgba(12, 18, 22, 0.88)',
          overlayInk: 'rgba(20, 28, 32, 0.78)',
        };

    // 1. Dark outer collimator mask
    ctx.fillStyle = isPhosphor ? '#030804' : '#050708';
    ctx.fillRect(0, 0, w, h);

    const iiRadius = Math.min(w, h) * 0.485;
    const cx = w * 0.5;
    const cy = h * 0.5;

    ctx.save();
    ctx.beginPath();
    ctx.arc(cx, cy, iiRadius, 0, Math.PI * 2);
    ctx.clip();

    // 2. X-ray Beam Field Radial Gradient
    const bgGrad = ctx.createRadialGradient(cx, cy, iiRadius * 0.08, cx, cy, iiRadius);
    bgGrad.addColorStop(0, pal.bgCenter);
    bgGrad.addColorStop(0.78, pal.bgCenter);
    bgGrad.addColorStop(1, pal.bgEdge);
    ctx.fillStyle = bgGrad;
    ctx.fillRect(cx - iiRadius, cy - iiRadius, iiRadius * 2, iiRadius * 2);

    // 3. World Transform (with strong tactile vacuum micro-rumble during aspiration & clot gulps!)
    const rumble = catheter.haptics ? catheter.haptics.rumbleAmplitude : 0;
    const shakeX = rumble > 0.02 ? (Math.random() - 0.5) * rumble * 7.5 * dpr : 0;
    const shakeY = rumble > 0.02 ? (Math.random() - 0.5) * rumble * 7.5 * dpr : 0;
    ctx.save();
    ctx.translate(cx + shakeX, cy + shakeY);
    ctx.scale(this.camZoom, this.camZoom);
    ctx.translate(-this.camX, -this.camY);

    // 3a. Proportional Human Bony & Soft-Tissue Anatomy (digitally subtracted during DSA Run!)
    ctx.save();
    ctx.globalAlpha = 1 - dsa * 0.84;
    this._drawSkeletalAndThorax(ctx, pal, timeSec);
    ctx.restore();

    // 3b. Discovered Vascular Roadmap (undiscovered vessels are INVISIBLE!)
    this._drawDiscoveredVessels(ctx, pal, catheter, timeSec, dsa);

    // 3c. Radiopaque Contrast Dye Plumes (hand puff & high-pressure DSA power injection!)
    this._drawContrastPlumes(ctx, pal, catheter);

    // 3d. Distal Reperfusion Lung Blush (Stage 4 Victory!)
    if (catheter.reperfused) {
      this._drawReperfusionBlush(ctx, pal, catheter);
    }

    // 3e. Discovered Valve Leaflets
    this._drawValves(ctx, pal, timeSec);

    // 3f. Target PE Thrombus (revealed once contrast/DSA washes up to it!)
    this._drawThrombus(ctx, pal, catheter, timeSec);

    // 3g. Clot Micro-debris sucked into 24F catheter mouth
    this._drawClotDebris(ctx, pal, catheter);

    // 3h. Coaxial Rigid 24F Aspiration Catheter + Flexible 0.035" Glidewire
    this._drawCatheterAndWire(ctx, pal, catheter, timeSec);

    // 3i. Discovered Anatomical Labels
    this._drawWorldLabels(ctx, pal);

    ctx.restore(); // End world transform

    // 4. Authentic Pulsed X-Ray Quantum Mottle Noise
    ctx.save();
    ctx.globalAlpha = dsa > 0.2 ? 0.55 : 0.42;
    const ox = (Math.random() * 160) | 0;
    const oy = (Math.random() * 160) | 0;
    const pat = ctx.createPattern(this.noiseCanvas, 'repeat');
    if (pat) {
      ctx.translate(-ox, -oy);
      ctx.fillStyle = pat;
      ctx.fillRect(ox, oy, w, h);
    }
    ctx.restore();

    // 5. Image Intensifier Inner Rim Vignette & Crosshair Reticle
    const vig = ctx.createRadialGradient(cx, cy, iiRadius * 0.72, cx, cy, iiRadius);
    vig.addColorStop(0, 'rgba(0,0,0,0)');
    vig.addColorStop(1, 'rgba(0,0,0,0.44)');
    ctx.fillStyle = vig;
    ctx.fillRect(cx - iiRadius, cy - iiRadius, iiRadius * 2, iiRadius * 2);

    this._drawIntensifierReticle(ctx, cx, cy, iiRadius, dpr, pal, catheter);

    ctx.restore(); // End circular II clip

    // Crisp outer collimator bezel ring
    ctx.strokeStyle =
      catheter.dsaActive
        ? 'rgba(79, 195, 247, 0.75)'
        : isPhosphor
        ? 'rgba(82, 255, 136, 0.32)'
        : 'rgba(180, 205, 220, 0.25)';
    ctx.lineWidth = (catheter.dsaActive ? 3 : 2) * dpr;
    ctx.beginPath();
    ctx.arc(cx, cy, iiRadius, 0, Math.PI * 2);
    ctx.stroke();

    // 6. Left-edge Anatomical Depth Progress Minimap (Wire + Rigid 24F Catheter)
    this._drawMinimap(ctx, w, h, dpr, catheter, isPhosphor);
  }

  /**
   * Draws anatomically proportioned human skeleton & soft-tissue landmarks:
   * - Exact 12 Thoracic vertebrae (T1-T12) + 5 Lumbar vertebrae (L1-L5)
   * - Exact 12 pairs of human ribs (Ribs 1-12) + Clavicles
   * - Sacrum, Iliac Wings, Acetabula, Obturator Foramina, Femoral Heads & Necks
   * - Bilateral Kidneys (T12-L3), Respiring Hemidiaphragms (T9-T10), Beating Heart (T5-T9)
   */
  _drawSkeletalAndThorax(ctx, pal, timeSec) {
    const systole = this.ecg.systole;
    const breath = Math.sin(timeSec * 1.15) * 7.5;

    // --- 1. BONY PELVIS, SACRUM & BILATERAL FEMORAL HEADS (L5 -> y=1810, see Image 2!) ---
    ctx.save();
    ctx.fillStyle = pal.bone;
    ctx.strokeStyle = pal.boneEdge;
    ctx.lineWidth = 2.4;

    // Triangular Sacrum & Coccyx below L5 (y = 1390..1600)
    ctx.beginPath();
    ctx.moveTo(-54, 1394);
    ctx.lineTo(54, 1394);
    ctx.quadraticCurveTo(46, 1500, 14, 1590);
    ctx.lineTo(-14, 1590);
    ctx.quadraticCurveTo(-46, 1500, -54, 1394);
    ctx.closePath();
    ctx.fill();
    ctx.stroke();

    // Bilateral Iliac Wings (pelvic brim sweeping from L4-L5 out to x = ±225) & Pubic Arch
    for (const s of [-1, 1]) {
      ctx.beginPath();
      ctx.moveTo(s * 50, 1405);
      ctx.bezierCurveTo(s * 115, 1315, s * 228, 1335, s * 226, 1458);
      ctx.bezierCurveTo(s * 224, 1545, s * 185, 1605, s * 168, 1665);
      ctx.bezierCurveTo(s * 145, 1715, s * 86, 1738, s * 12, 1718);
      ctx.bezierCurveTo(s * 42, 1660, s * 78, 1618, s * 78, 1555);
      ctx.bezierCurveTo(s * 76, 1495, s * 56, 1455, s * 50, 1405);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();

      // Obturator foramen cutout ring
      ctx.beginPath();
      ctx.ellipse(s * 82, 1692, 26, 18, s * -0.25, 0, Math.PI * 2);
      ctx.stroke();

      // Femoral Head (right femoral head sits right at x = -152, y = 1692; CFV passes over medial edge!)
      ctx.beginPath();
      ctx.arc(s * 154, 1692, 34, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();

      // Femoral Neck & Greater Trochanter descending into proximal femur shaft
      ctx.beginPath();
      ctx.moveTo(s * 174, 1672);
      ctx.quadraticCurveTo(s * 225, 1696, s * 238, 1756);
      ctx.lineTo(s * 232, 1845);
      ctx.lineTo(s * 190, 1845);
      ctx.lineTo(s * 182, 1765);
      ctx.quadraticCurveTo(s * 156, 1735, s * 140, 1720);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
    }
    ctx.restore();

    // --- 2. EXACT 12 PAIRS OF HUMAN RIBS (RIBS 1 - 12 anchored to T1 - T12) + CLAVICLES ---
    ctx.save();
    ctx.strokeStyle = pal.bone;
    ctx.lineCap = 'round';
    const thoracic = VERTEBRAE.filter((v) => v.ribPair > 0);
    // Lateral chest wall half-width profile for Ribs 1..12 (classic bell/barrel thorax!)
    const ribSpans = [138, 184, 224, 256, 280, 296, 304, 300, 284, 258, 206, 156];

    for (let i = 0; i < thoracic.length; i++) {
      const v = thoracic[i];
      const ribNum = v.ribPair; // 1..12
      const span = ribSpans[i];
      const bShift = breath * (0.15 + (i / 11) * 0.75);
      const y0 = v.y - 4 + bShift;

      // Posterior rib arch (thicker, angling gently upward then sweeping laterally)
      ctx.lineWidth = ribNum <= 10 ? 11 : 9;
      ctx.globalAlpha = 0.85;
      for (const s of [-1, 1]) {
        const drop = ribNum <= 10 ? 48 + i * 7 : 54 + (ribNum - 11) * 16;
        ctx.beginPath();
        ctx.moveTo(s * (v.w * 0.45), y0);
        ctx.bezierCurveTo(
          s * (span * 0.48), y0 - 24,
          s * (span * 0.96), y0 - 6,
          s * span, y0 + drop
        );
        ctx.stroke();

        // Anterior rib continuation sweeping medially downward for True (1-7) & False (8-10) ribs
        if (ribNum <= 10) {
          ctx.lineWidth = 7.5;
          ctx.globalAlpha = 0.42;
          const endX = ribNum <= 7 ? s * (38 + (ribNum - 1) * 4) : s * (88 + (ribNum - 7) * 24);
          const endY = y0 + drop + (ribNum <= 7 ? 62 : 76);
          ctx.beginPath();
          ctx.moveTo(s * span, y0 + drop);
          ctx.quadraticCurveTo(s * (span * 0.62), endY + 8, endX, endY);
          ctx.stroke();
          ctx.lineWidth = 11;
          ctx.globalAlpha = 0.85;
        }
      }
    }

    // Bilateral Clavicles arching over T1-T2 (y ≈ 265..295)
    ctx.globalAlpha = 0.95;
    ctx.lineWidth = 13;
    for (const s of [-1, 1]) {
      ctx.beginPath();
      ctx.moveTo(s * 18, 294);
      ctx.bezierCurveTo(s * 95, 256, s * 178, 250, s * 255, 278);
      ctx.stroke();
    }
    ctx.restore();

    // --- 3. EXACT 17 VERTEBRAL BODIES: T1-T12 + L1-L5 (with Pedicles & Spinous Processes) ---
    ctx.save();
    for (let i = 0; i < VERTEBRAE.length; i++) {
      const v = VERTEBRAE[i];
      ctx.fillStyle = pal.bone;
      ctx.strokeStyle = pal.boneEdge;
      ctx.lineWidth = 1.8;

      // Vertebral body with slightly concave waist
      ctx.beginPath();
      ctx.roundRect(-v.w * 0.5, v.y - v.h * 0.5, v.w, v.h, 8);
      ctx.fill();
      ctx.stroke();

      // Transverse processes (prominent in lumbar spine L1-L5, see Image 2!)
      if (v.ribPair === 0) {
        const tpLen = v.w * 0.72;
        ctx.beginPath();
        ctx.moveTo(-v.w * 0.5, v.y - 5);
        ctx.lineTo(-tpLen, v.y - 2);
        ctx.lineTo(-v.w * 0.5, v.y + 8);
        ctx.moveTo(v.w * 0.5, v.y - 5);
        ctx.lineTo(tpLen, v.y - 2);
        ctx.lineTo(v.w * 0.5, v.y + 8);
        ctx.stroke();
      }

      // Pedicles ("owl eyes") & Spinous process teardrop
      ctx.beginPath();
      ctx.ellipse(-v.w * 0.28, v.y - 6, 4.5, 7, 0, 0, Math.PI * 2);
      ctx.ellipse(v.w * 0.28, v.y - 6, 4.5, 7, 0, 0, Math.PI * 2);
      ctx.stroke();

      ctx.beginPath();
      ctx.ellipse(0, v.y + 8, 3.6, 8.5, 0, 0, Math.PI * 2);
      ctx.fill();

      // Subtle vertebral level reference markers (T1, T5, T8, T12, L2, L5)
      if (['T1', 'T5', 'T8', 'T12', 'L2', 'L5'].includes(v.label)) {
        ctx.fillStyle = pal.overlayInk;
        ctx.globalAlpha = 0.36;
        ctx.font = '700 8px "SF Mono", ui-monospace, monospace';
        ctx.textAlign = 'center';
        ctx.fillText(v.label, 0, v.y - 4);
        ctx.globalAlpha = 1;
      }
    }
    ctx.restore();

    // --- 4. BILATERAL KIDNEY SHADOWS (T12 - L3; Right slightly lower than Left - Image 2!) ---
    ctx.save();
    ctx.fillStyle = pal.bone;
    ctx.strokeStyle = pal.boneEdge;
    ctx.lineWidth = 1.6;
    ctx.globalAlpha = 0.58;
    // Right kidney (viewer left: x ≈ -155, y ≈ 1085)
    ctx.beginPath();
    ctx.ellipse(-154, 1088, 36, 62, 0.14, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();
    // Left kidney (viewer right: x ≈ +158, y ≈ 1052)
    ctx.beginPath();
    ctx.ellipse(158, 1052, 36, 62, -0.14, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();
    ctx.restore();

    // --- 5. RESPIRING HEMIDIAPHRAGMS (Right dome T9-T10 slightly higher than Left T10!) ---
    ctx.save();
    ctx.fillStyle = pal.heartShadow;
    ctx.globalAlpha = 0.72;
    ctx.beginPath();
    ctx.moveTo(-310, 865 + breath);
    ctx.quadraticCurveTo(-155, 765 + breath, 0, 808 + breath);
    ctx.quadraticCurveTo(155, 795 + breath, 310, 885 + breath);
    ctx.lineTo(310, 965);
    ctx.lineTo(-310, 965);
    ctx.closePath();
    ctx.fill();
    ctx.restore();

    // --- 6. BEATING CARDIAC / MEDIASTINAL SILHOUETTE (Exactly at T5 - T9, left of midline!) ---
    ctx.save();
    const scaleX = 1 - systole * 0.068;
    const scaleY = 1 - systole * 0.045;
    ctx.translate(22, 660 + breath * 0.45);
    ctx.scale(scaleX, scaleY);
    ctx.fillStyle = pal.heartShadow;
    ctx.strokeStyle = pal.boneEdge;
    ctx.lineWidth = 2.4;
    ctx.beginPath();
    // Upper mediastinum / aortic knob -> Right atrium border (T6-T9) -> RV/LV Apex (T9) -> MPA waist (T5)
    ctx.moveTo(-58, -88);
    ctx.bezierCurveTo(-92, -12, -92, 82, -40, 128);
    ctx.bezierCurveTo(32, 152, 128, 134, 132, 62);
    ctx.bezierCurveTo(136, -6, 86, -84, 34, -142);
    ctx.bezierCurveTo(-10, -162, -46, -135, -58, -88);
    ctx.closePath();
    ctx.fill();
    ctx.stroke();
    ctx.restore();
  }

  /**
   * Renders ONLY vessels that have been DISCOVERED via contrast puff or Take DSA Run!
   * Undiscovered vessels remain completely invisible on raw fluoroscopy.
   */
  _drawDiscoveredVessels(ctx, pal, catheter, timeSec, dsa) {
    const systole = this.ecg.systole;
    ctx.save();
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';

    for (let i = 0; i < this.anatomy.capsules.length; i++) {
      const c = this.anatomy.capsules[i];
      const vis = c.discovered;
      if (vis <= 0.02) continue; // UNDISCOVERED -> stays hidden until explored with contrast/DSA!

      const isOccludedBranch = !catheter.reperfused && c.isDistalTarget;
      const ar = c.isRV ? c.ar * (1 - systole * 0.20) : c.ar;
      const br = c.isRV ? c.br * (1 - systole * 0.20) : c.br;
      const avgR = (ar + br) * 0.5;

      // Persistent subtle angiographic roadmap fill + dramatic dark opacification during live contrast/DSA!
      const liveBoost = c.liveContrast * (0.48 + dsa * 0.32);
      const fillAlpha = isOccludedBranch
        ? vis * 0.08
        : clamp(vis * 0.17 + liveBoost, 0, 0.84);

      ctx.strokeStyle = isOccludedBranch
        ? `rgba(255, 255, 255, ${fillAlpha.toFixed(3)})`
        : `rgba(${pal.vesselRoad}, ${fillAlpha.toFixed(3)})`;
      ctx.lineWidth = avgR * 2;
      ctx.beginPath();
      ctx.moveTo(c.ax, c.ay);
      ctx.lineTo(c.bx, c.by);
      ctx.stroke();

      // Crisp permanent roadmap vessel wall edges once discovered!
      const edgeAlpha = clamp(vis * 0.44 + c.liveContrast * 0.35, 0, 0.85);
      ctx.strokeStyle = `rgba(${pal.vesselEdge}, ${edgeAlpha.toFixed(3)})`;
      ctx.lineWidth = 1.45;
      const nx = -c.ty;
      const ny = c.tx;
      ctx.beginPath();
      ctx.moveTo(c.ax + nx * ar, c.ay + ny * ar);
      ctx.lineTo(c.bx + nx * br, c.by + ny * br);
      ctx.moveTo(c.ax - nx * ar, c.ay - ny * ar);
      ctx.lineTo(c.bx - nx * br, c.by - ny * br);
      ctx.stroke();
    }

    // Highlight RV Myocardium / Chordae arrhythmogenic border subtly when in Stage 2 (once RV is discovered or PVC fires)
    if (catheter.currentStage === 2) {
      const pulse = 0.3 + 0.35 * Math.sin(timeSec * 6);
      const isAlarm = this.ecg.pvcAlarmTimer > 0;
      for (const z of this.anatomy.rvIrritationZones) {
        ctx.strokeStyle = isAlarm
          ? `rgba(220, 38, 52, ${0.45 + pulse * 0.4})`
          : `rgba(180, 95, 20, ${0.18 + pulse * 0.12})`;
        ctx.lineWidth = 1.8;
        ctx.setLineDash([4, 4]);
        ctx.beginPath();
        ctx.arc(z.x - systole * 7, z.y, z.r * 0.72, 0, Math.PI * 2);
        ctx.stroke();
      }
      ctx.setLineDash([]);
    }

    ctx.restore();
  }

  _drawContrastPlumes(ctx, pal, catheter) {
    if (!catheter.contrastPuffs.length) return;
    ctx.save();
    for (const p of catheter.contrastPuffs) {
      const peak = p.isDSA ? 0.78 : 0.62;
      const a = clamp(p.alpha * peak, 0, 0.82);
      const grad = ctx.createRadialGradient(p.x, p.y, 1, p.x, p.y, p.radius);
      grad.addColorStop(0, `rgba(${pal.contrast}, ${a.toFixed(3)})`);
      grad.addColorStop(0.62, `rgba(${pal.contrast}, ${(a * 0.58).toFixed(3)})`);
      grad.addColorStop(1, `rgba(${pal.contrast}, 0)`);
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(p.x, p.y, p.radius, 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.restore();
  }

  _drawReperfusionBlush(ctx, pal, catheter) {
    ctx.save();
    for (const rp of catheter.reperfusionParticles) {
      const t = catheter.reperfusionTimer - rp.delay;
      if (t <= 0) continue;
      const alpha = Math.min(0.62, t * 0.78) * Math.max(0.28, 1 - t * 0.08);
      const r = rp.r * (0.6 + Math.min(1, t * 1.1) * 0.7);
      const grad = ctx.createRadialGradient(rp.x, rp.y, 1, rp.x, rp.y, r);
      grad.addColorStop(0, `rgba(${pal.contrast}, ${alpha.toFixed(3)})`);
      grad.addColorStop(1, `rgba(${pal.contrast}, 0)`);
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(rp.x, rp.y, r, 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.restore();
  }

  _drawValves(ctx, pal, timeSec) {
    ctx.save();
    ctx.strokeStyle = pal.catheter;
    ctx.lineWidth = 2.0;
    ctx.lineCap = 'round';

    for (const v of this.anatomy.valves) {
      // Only show valve leaflets once their surrounding vessel has been discovered!
      const q = this.anatomy.queryPoint(v.x, v.y, this.ecg.systole);
      const disc = q.capsule ? q.capsule.discovered : 0;
      if (disc < 0.15) continue;

      let openFrac = 0.65;
      if (v.type === 'venous') {
        openFrac = 0.58 + 0.14 * Math.sin(timeSec * 3.2 + v.y * 0.01);
      } else if (v.type === 'tricuspid') {
        openFrac = 0.25 + 0.72 * this.ecg.tricuspidOpen;
      } else if (v.type === 'pulmonary') {
        openFrac = 0.22 + 0.75 * this.ecg.pulmonaryOpen;
      }

      const px = -v.ny;
      const py = v.nx;
      const wallL_x = v.x - px * v.radius;
      const wallL_y = v.y - py * v.radius;
      const wallR_x = v.x + px * v.radius;
      const wallR_y = v.y + py * v.radius;

      const tipGap = v.radius * openFrac * 0.78;
      const swing = 9 + openFrac * 10;
      const tipL_x = v.x - px * tipGap + v.nx * swing;
      const tipL_y = v.y - py * tipGap + v.ny * swing;
      const tipR_x = v.x + px * tipGap + v.nx * swing;
      const tipR_y = v.y + py * tipGap + v.ny * swing;

      ctx.globalAlpha = disc * (v.type === 'venous' ? 0.42 : 0.68);
      ctx.beginPath();
      ctx.moveTo(wallL_x, wallL_y);
      ctx.quadraticCurveTo(
        (wallL_x + tipL_x) * 0.5 + v.nx * 3,
        (wallL_y + tipL_y) * 0.5 + v.ny * 3,
        tipL_x,
        tipL_y
      );
      ctx.moveTo(wallR_x, wallR_y);
      ctx.quadraticCurveTo(
        (wallR_x + tipR_x) * 0.5 + v.nx * 3,
        (wallR_y + tipR_y) * 0.5 + v.ny * 3,
        tipR_x,
        tipR_y
      );
      ctx.stroke();
    }
    ctx.restore();
  }

  _drawThrombus(ctx, pal, catheter, timeSec) {
    if (catheter.reperfused) return;
    // Thrombus remains hidden until contrast/DSA discovers it (or catheter physically docks!)
    const vis = Math.max(this.anatomy.clotDiscovery, catheter.dockedAtClot ? 1.0 : 0);
    if (vis <= 0.08) return;

    const clot = this.anatomy.caseConfig;
    const rem = 1 - catheter.clotExtraction;
    if (rem <= 0.02) return;

    const cathTip = catheter.getCatheterTip();
    const angle = Math.atan2(clot.clotDir.y, clot.clotDir.x);

    ctx.save();
    ctx.globalAlpha = clamp(vis, 0, 1);
    const pullShift = catheter.aspirating ? Math.sin(timeSec * 28) * 2.8 - 5 : 0;
    ctx.translate(
      clot.clotCenter.x + clot.clotDir.x * pullShift,
      clot.clotCenter.y + clot.clotDir.y * pullShift
    );
    ctx.rotate(angle);

    const rx = clot.clotLength * 0.5 * (0.35 + 0.65 * rem);
    const ry = clot.clotRadius * (0.32 + 0.68 * rem);

    // Classic angiographic intraluminal filling defect (pale radiolucent core + dark meniscus cutoff!)
    ctx.fillStyle = pal.clotFill;
    ctx.strokeStyle = pal.clotRim;
    ctx.lineWidth = 2.2 + catheter.contrastGlow * 1.6;

    ctx.beginPath();
    ctx.moveTo(-rx, 0);
    ctx.bezierCurveTo(-rx * 0.85, -ry * 1.08, rx * 0.45, -ry * 1.02, rx, -ry * 0.3);
    ctx.bezierCurveTo(rx * 1.15, 0, rx * 0.95, ry * 0.85, rx * 0.2, ry * 0.96);
    ctx.bezierCurveTo(-rx * 0.55, ry * 1.08, -rx * 0.92, ry * 0.6, -rx, 0);
    ctx.closePath();
    ctx.fill();
    ctx.stroke();

    // Subtle fibrin strand markings
    ctx.strokeStyle = 'rgba(20, 26, 30, 0.36)';
    ctx.lineWidth = 1.1;
    ctx.beginPath();
    ctx.moveTo(-rx * 0.5, -ry * 0.35);
    ctx.quadraticCurveTo(0, 0, rx * 0.4, -ry * 0.2);
    ctx.moveTo(-rx * 0.45, ry * 0.3);
    ctx.quadraticCurveTo(0.1 * rx, ry * 0.1, rx * 0.5, ry * 0.35);
    ctx.stroke();
    ctx.restore();

    // Docking Target Beacon once thrombus has been discovered by contrast/DSA
    const pulse = 0.5 + 0.5 * Math.sin(timeSec * 4.5);
    const dist = Math.hypot(cathTip.x - clot.dockPoint.x, cathTip.y - clot.dockPoint.y);
    ctx.save();
    ctx.globalAlpha = clamp(vis, 0, 1);
    ctx.strokeStyle = catheter.dockedAtClot
      ? `rgba(40, 225, 160, ${0.65 + pulse * 0.3})`
      : `rgba(215, 45, 58, ${0.42 + pulse * 0.38})`;
    ctx.lineWidth = 1.8;
    ctx.setLineDash([5, 4]);
    ctx.beginPath();
    ctx.arc(clot.dockPoint.x, clot.dockPoint.y, 16 + pulse * 4, 0, Math.PI * 2);
    ctx.stroke();
    ctx.setLineDash([]);

    if (dist > 30) {
      ctx.fillStyle = pal.overlayInk;
      ctx.font = 'bold 10px "SF Mono", ui-monospace, monospace';
      ctx.textAlign = 'center';
      ctx.fillText('PE THROMBUS', clot.clotCenter.x, clot.clotCenter.y - clot.clotRadius - 12);
    }
    ctx.restore();
  }

  _drawClotDebris(ctx, pal, catheter) {
    if (!catheter.clotDebris.length) return;
    ctx.save();
    ctx.fillStyle = pal.clotRim;
    for (const d of catheter.clotDebris) {
      ctx.beginPath();
      ctx.arc(d.x, d.y, d.r * 0.82, 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.restore();
  }

  _drawCatheterAndWire(ctx, pal, catheter, timeSec) {
    const nodes = catheter.nodes;
    if (nodes.length < 2) return;
    const cathIdx = catheter.getCatheterIndex();
    const cathTip = catheter.getCatheterTip();

    ctx.save();
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';

    const traceSmoothPath = (pts) => {
      if (pts.length < 2) return;
      ctx.beginPath();
      ctx.moveTo(pts[0].x, pts[0].y);
      if (pts.length === 2) {
        ctx.lineTo(pts[1].x, pts[1].y);
        return;
      }
      for (let i = 1; i < pts.length - 1; i++) {
        const xc = (pts[i].x + pts[i + 1].x) * 0.5;
        const yc = (pts[i].y + pts[i + 1].y) * 0.5;
        ctx.quadraticCurveTo(pts[i].x, pts[i].y, xc, yc);
      }
      ctx.lineTo(pts[pts.length - 1].x, pts[pts.length - 1].y);
    };

    const cathPts = nodes.slice(0, cathIdx + 1);
    cathPts.push(cathTip);
    const wirePts = [cathTip, ...nodes.slice(cathIdx + 1)];

    // 1. Prolapse / Looping Highlight Halo
    if (catheter.prolapse > 0.3) {
      ctx.strokeStyle =
        catheter.prolapse > 0.6
          ? `rgba(235, 50, 62, ${0.25 + 0.25 * Math.sin(timeSec * 12)})`
          : 'rgba(240, 165, 32, 0.28)';
      ctx.lineWidth = 12;
      traceSmoothPath(cathPts);
      ctx.stroke();
    }

    // 2. Proportionate Large-Bore Rigid 24F Aspiration Catheter (matches Reference Images 4C/D & 5C/D!)
    ctx.strokeStyle = pal.catheter;
    ctx.lineWidth = 5.4;
    traceSmoothPath(cathPts);
    ctx.stroke();

    // Bright inner hollow lumen highlight
    ctx.strokeStyle = this.mode === 'phosphor' ? 'rgba(145, 215, 152, 0.48)' : 'rgba(208, 216, 222, 0.48)';
    ctx.lineWidth = 1.8;
    ctx.stroke();

    // Active catheter highlight shimmer when user is actively controlling 24F catheter
    if (catheter.activeDevice === 'catheter') {
      ctx.strokeStyle = 'rgba(245, 185, 66, 0.32)';
      ctx.lineWidth = 9.0;
      traceSmoothPath(cathPts.slice(Math.max(0, cathPts.length - 6)));
      ctx.stroke();
    }

    // 3. Radiopaque Platinum-Iridium Distal 24F Catheter Marker Band
    const cPrev = cathPts[Math.max(0, cathPts.length - 2)];
    const cAngle = Math.atan2(cathTip.y - cPrev.y, cathTip.x - cPrev.x);
    ctx.save();
    ctx.translate(cathTip.x, cathTip.y);
    ctx.rotate(cAngle);
    ctx.fillStyle = '#020405';
    ctx.fillRect(-4.5, -3.8, 7.6, 7.6);
    ctx.strokeStyle = catheter.activeDevice === 'catheter' ? 'rgba(245, 185, 66, 0.88)' : 'rgba(255,255,255,0.22)';
    ctx.lineWidth = 1.0;
    ctx.strokeRect(-4.5, -3.8, 7.6, 7.6);

    // Intense pulsing vacuum suction funnel & shockwaves when aspirating!
    if (catheter.aspirating) {
      const wave1 = (timeSec * 4.5) % 1;
      const wave2 = (timeSec * 4.5 + 0.5) % 1;
      ctx.strokeStyle = 'rgba(40, 240, 170, 0.92)';
      ctx.lineWidth = 2.0;
      ctx.beginPath();
      ctx.arc(5, 0, 8 + Math.sin(timeSec * 36) * 2.5, -0.8, 0.8);
      ctx.stroke();

      for (const wv of [wave1, wave2]) {
        const rIn = 24 * (1 - wv) + 4;
        ctx.strokeStyle = `rgba(40, 240, 170, ${(wv * 0.78).toFixed(2)})`;
        ctx.lineWidth = 1.5;
        ctx.beginPath();
        ctx.arc(8, 0, rIn, -0.9, 0.9);
        ctx.stroke();
      }
    }
    ctx.restore();

    if (catheter.getWireLeadNodes() > 3.0) {
      ctx.fillStyle = pal.overlayInk;
      ctx.globalAlpha = catheter.activeDevice === 'catheter' ? 0.92 : 0.58;
      ctx.font = '800 8.5px "SF Mono", ui-monospace, monospace';
      ctx.textAlign = 'left';
      ctx.fillText('24F', cathTip.x + 9, cathTip.y + 3);
      ctx.globalAlpha = 1;
    }

    // 4. Flexible 0.035" Steerable Glidewire
    ctx.strokeStyle = pal.wire;
    ctx.lineWidth = 1.75;
    traceSmoothPath(wirePts);
    ctx.stroke();

    // 5. Radiopaque Angled J-Tip & Subtle Aiming Vector
    const tip = catheter.getTip();
    const ang = catheter.tipAngle;
    const jLen = 13;
    const bend = catheter.jTipDeflect * 0.55;

    ctx.save();
    ctx.translate(tip.x, tip.y);
    ctx.rotate(ang);

    ctx.strokeStyle = catheter.wedged ? 'rgba(230, 50, 62, 0.72)' : 'rgba(12, 24, 28, 0.34)';
    ctx.lineWidth = 1.2;
    ctx.setLineDash([3.5, 3.5]);
    ctx.beginPath();
    ctx.moveTo(jLen, 0);
    ctx.lineTo(jLen + 20, 0);
    ctx.stroke();
    ctx.setLineDash([]);

    ctx.strokeStyle = '#020405';
    ctx.lineWidth = 2.3;
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.quadraticCurveTo(jLen * 0.55, bend * 5, jLen, bend * 7.5);
    ctx.stroke();

    ctx.fillStyle = '#020405';
    ctx.beginPath();
    ctx.arc(jLen, bend * 7.5, 2.2, 0, Math.PI * 2);
    ctx.fill();

    if (Math.abs(catheter.storedTorque) > 0.25) {
      ctx.strokeStyle = 'rgba(235, 130, 20, 0.85)';
      ctx.lineWidth = 2.0;
      ctx.beginPath();
      const s = Math.sign(catheter.storedTorque);
      ctx.arc(0, 0, 11, -Math.PI * 0.25, -Math.PI * 0.25 + s * Math.min(1.5, Math.abs(catheter.storedTorque)));
      ctx.stroke();
    }

    ctx.restore();
    ctx.restore();
  }

  /** Draw anatomical vessel labels ONLY once those vessels have been discovered! */
  _drawWorldLabels(ctx, pal) {
    ctx.save();
    ctx.fillStyle = pal.overlayInk;
    ctx.font = '700 8.5px "SF Mono", ui-monospace, monospace';
    ctx.textAlign = 'center';

    const labels = [
      { x: -120, y: 1715, text: 'R. CFV', vesselId: 'cfv_iliac' },
      { x: -136, y: 1468, text: 'INT. ILIAC', vesselId: 'internal_iliac_trap' },
      { x: 64,   y: 1475, text: 'L. ILIAC', vesselId: 'left_iliac_trap' },
      { x: -33,  y: 1205, text: 'IVC', vesselId: 'ivc' },
      { x: -102, y: 1044, text: 'R. RENAL', vesselId: 'right_renal_trap' },
      { x: 96,   y: 1024, text: 'L. RENAL', vesselId: 'left_renal_trap' },
      { x: -64,  y: 698,  text: 'RA', vesselId: 'right_atrium' },
      { x: 62,   y: 692,  text: 'RV', vesselId: 'right_ventricle' },
      { x: 40,   y: 536,  text: 'MPA', vesselId: 'mpa' },
      { x: -72,  y: 494,  text: 'RPA', vesselId: 'rpa_trunk' },
      { x: 86,   y: 478,  text: 'LPA', vesselId: 'lpa_trunk' },
    ];

    for (const l of labels) {
      const cap = this.anatomy.capsules.find((c) => c.vesselId === l.vesselId && c.discovered > 0.25);
      if (!cap) continue;
      ctx.globalAlpha = clamp(cap.discovered * 0.62, 0, 0.65);
      ctx.fillText(l.text, l.x, l.y);
    }
    ctx.restore();
  }

  _drawIntensifierReticle(ctx, cx, cy, r, dpr, pal, catheter) {
    ctx.save();
    ctx.strokeStyle = pal.overlayInk;
    ctx.fillStyle = pal.overlayInk;
    ctx.globalAlpha = 0.55;
    ctx.lineWidth = 1.2 * dpr;

    for (let i = 0; i < 4; i++) {
      const a = (i * Math.PI) / 2;
      ctx.beginPath();
      ctx.moveTo(cx + Math.cos(a) * (r - 14 * dpr), cy + Math.sin(a) * (r - 14 * dpr));
      ctx.lineTo(cx + Math.cos(a) * (r - 4 * dpr), cy + Math.sin(a) * (r - 4 * dpr));
      ctx.stroke();
    }

    ctx.font = `800 ${13 * dpr}px "SF Mono", ui-monospace, monospace`;
    ctx.textAlign = 'left';
    ctx.fillText('R', cx - r + 16 * dpr, cy + 4 * dpr);
    ctx.textAlign = 'right';
    ctx.fillText('L', cx + r - 16 * dpr, cy + 4 * dpr);

    ctx.font = `700 ${9 * dpr}px "SF Mono", ui-monospace, monospace`;
    ctx.textAlign = 'center';
    if (catheter.dsaActive) {
      ctx.globalAlpha = 0.92;
      ctx.fillText('DSA ACQ · POWER INJ 15 mL/s · 6 FPS', cx, cy - r + 20 * dpr);
    } else {
      ctx.fillText('AP 0° · CRAN 5° · 15 PPS', cx, cy - r + 20 * dpr);
    }

    if (catheter.reperfused) {
      ctx.globalAlpha = 0.88;
      ctx.fillText('TIMI 3 · DISTAL REPERFUSION', cx, cy + r - 18 * dpr);
    }
    ctx.restore();
  }

  _drawMinimap(ctx, w, h, dpr, catheter, isPhosphor) {
    const mx = 14 * dpr;
    const my = h * 0.24;
    const mh = h * 0.46;
    const mw = 8 * dpr;

    const tip = catheter.getTip();
    const cathTip = catheter.getCatheterTip();
    // Map y from Femoral Head (1782) up to Pulmonary Arteries (450)
    const wireProg = clamp((1782 - tip.y) / (1782 - 450), 0, 1);
    const cathProg = clamp((1782 - cathTip.y) / (1782 - 450), 0, 1);

    ctx.save();
    ctx.fillStyle = 'rgba(0, 0, 0, 0.55)';
    ctx.strokeStyle = isPhosphor ? 'rgba(82, 255, 136, 0.35)' : 'rgba(200, 220, 230, 0.25)';
    ctx.lineWidth = 1 * dpr;
    ctx.beginPath();
    ctx.roundRect(mx, my, mw, mh, 99);
    ctx.fill();
    ctx.stroke();

    const wireFillH = mh * wireProg;
    ctx.fillStyle = isPhosphor ? 'rgba(82, 255, 136, 0.55)' : 'rgba(56, 214, 168, 0.55)';
    ctx.beginPath();
    ctx.roundRect(mx + 2 * dpr, my + mh - wireFillH, mw - 4 * dpr, Math.max(4 * dpr, wireFillH), 99);
    ctx.fill();

    const cathFillH = mh * cathProg;
    ctx.fillStyle = '#f5b942';
    ctx.beginPath();
    ctx.roundRect(mx + 1.5 * dpr, my + mh - cathFillH, mw - 3 * dpr, Math.max(4 * dpr, cathFillH), 99);
    ctx.fill();
    ctx.restore();
  }
}
