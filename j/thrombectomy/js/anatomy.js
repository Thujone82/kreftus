/**
 * VascularAnatomy - Anatomically proportioned radiological AP human thorax,
 * abdomen, and pelvis for "PE Thrombectomy: Fluoroscopy Run".
 *
 * Calibrated directly to human bony landmarks (Radiological AP View):
 *   x < 0 : Patient's RIGHT (viewer's left)
 *   x > 0 : Patient's LEFT  (viewer's right)
 *
 * Exact Vertebral Coordinate Ruler (T1 -> L5 -> Sacrum -> Femoral Heads):
 *   T1  : y = 260   (Clavicles & Rib 1)
 *   T5  : y = 480   (Main PA Bifurcation, RPA & LPA hila)
 *   T6  : y = 540   (Pulmonary Valve at T6-T7)
 *   T8  : y = 666   (Right Atrium, Tricuspid Valve, IVC diaphragmatic hiatus)
 *   T9  : y = 732   (Right Ventricle apex on diaphragm)
 *   T10 : y = 800   (Hemidiaphragm domes, hepatic confluence)
 *   T12 : y = 942   (Rib 12 floating rib)
 *   L1-L2: y = 1018..1098 (Bilateral Renal Veins & Kidney silhouettes)
 *   L5  : y = 1350  (IVC Confluence / Common Iliac Bifurcation)
 *   Pelvis / Femoral Head: y = 1660..1780 (Right Common Femoral Vein access)
 *
 * Vessels start UNDISCOVERED (invisible on plain fluoroscopy) except the
 * initial CFV access puncture site. Contrast puffs and "Take DSA Run" power
 * injections opacify and permanently DISCOVER vessels as a roadmap!
 */

function clamp(v, lo, hi) {
  return v < lo ? lo : v > hi ? hi : v;
}

function smin(a, b, k = 10) {
  const h = clamp(0.5 + (0.5 * (b - a)) / k, 0.0, 1.0);
  return b * (1 - h) + a * h - k * h * (1 - h);
}

/** Exact human spine table: 12 Thoracic (T1-T12) + 5 Lumbar (L1-L5) vertebrae */
export const VERTEBRAE = [
  // Thoracic T1 - T12
  { label: 'T1',  y: 260,  h: 40, w: 46, ribPair: 1 },
  { label: 'T2',  y: 312,  h: 42, w: 48, ribPair: 2 },
  { label: 'T3',  y: 366,  h: 44, w: 50, ribPair: 3 },
  { label: 'T4',  y: 422,  h: 46, w: 52, ribPair: 4 },
  { label: 'T5',  y: 480,  h: 48, w: 54, ribPair: 5 },
  { label: 'T6',  y: 540,  h: 50, w: 56, ribPair: 6 },
  { label: 'T7',  y: 602,  h: 52, w: 58, ribPair: 7 },
  { label: 'T8',  y: 666,  h: 54, w: 60, ribPair: 8 },
  { label: 'T9',  y: 732,  h: 56, w: 63, ribPair: 9 },
  { label: 'T10', y: 800,  h: 58, w: 66, ribPair: 10 },
  { label: 'T11', y: 870,  h: 60, w: 70, ribPair: 11 },
  { label: 'T12', y: 942,  h: 62, w: 74, ribPair: 12 },
  // Lumbar L1 - L5
  { label: 'L1',  y: 1018, h: 66, w: 80, ribPair: 0 },
  { label: 'L2',  y: 1098, h: 68, w: 84, ribPair: 0 },
  { label: 'L3',  y: 1180, h: 70, w: 88, ribPair: 0 },
  { label: 'L4',  y: 1264, h: 70, w: 92, ribPair: 0 },
  { label: 'L5',  y: 1350, h: 68, w: 96, ribPair: 0 },
];

export const PE_CASES = {
  rpa_lobar: {
    id: 'rpa_lobar',
    title: 'Right Interlobar PE',
    subtitle: 'Acute Right Interlobar Artery Clot',
    targetBranchId: 'rpa_interlobar',
    clotCenter: { x: -148, y: 558 },
    clotDir: { x: -0.58, y: 0.81 }, // proximal -> distal descending interlobar direction
    clotLength: 48,
    clotRadius: 14,
    dockPoint: { x: -130, y: 536 },
    distalBranches: ['rpa_interlobar', 'rpa_mid', 'rpa_basal_lat', 'rpa_basal_med'],
    hint: 'Use DSA Run or Puff Contrast to map the IVC, heart, and Right Pulmonary Artery (viewer LEFT), then extract the interlobar clot.',
  },
  lpa_lobar: {
    id: 'lpa_lobar',
    title: 'Left Lower Lobar PE',
    subtitle: 'Tortuous LPA Interlobar Occlusion',
    targetBranchId: 'lpa_interlobar',
    clotCenter: { x: 148, y: 552 },
    clotDir: { x: 0.56, y: 0.83 },
    clotLength: 48,
    clotRadius: 13.5,
    dockPoint: { x: 130, y: 528 },
    distalBranches: ['lpa_interlobar', 'lpa_lingula', 'lpa_basal_lat', 'lpa_basal_med'],
    hint: 'Map the Main PA bifurcation at T5 with a DSA Run, steer into the Left PA (viewer RIGHT), and clear the lower lobar clot.',
  },
  saddle: {
    id: 'saddle',
    title: 'Saddle Bifurcation PE',
    subtitle: 'High-Risk Main PA Saddle Clot',
    targetBranchId: 'mpa',
    clotCenter: { x: 16, y: 500 },
    clotDir: { x: -0.86, y: 0.51 },
    clotLength: 46,
    clotRadius: 19,
    dockPoint: { x: 34, y: 522 },
    distalBranches: [
      'rpa_trunk', 'rpa_interlobar', 'rpa_upper', 'rpa_mid',
      'lpa_trunk', 'lpa_interlobar', 'lpa_upper', 'lpa_lingula',
    ],
    hint: 'Massive saddle thrombus at the T5 Main PA bifurcation! Take a DSA Run in the MPA, stabilize above the pulmonary valve, and aspirate.',
  },
};

export class VascularAnatomy {
  constructor(caseId = 'rpa_lobar') {
    this.caseId = caseId;
    this.caseConfig = PE_CASES[caseId] || PE_CASES.rpa_lobar;

    // Clot discovery (0 = undiscovered / invisible on plain fluoro, 1 = mapped by contrast/DSA!)
    this.clotDiscovery = 0;

    this.vessels = this._buildVessels();

    // Flatten capsules for smooth-min SDF, blood-flow advection, and per-segment discovery!
    this.capsules = [];
    for (const v of this.vessels) {
      for (let i = 0; i < v.pts.length - 1; i++) {
        const a = v.pts[i];
        const b = v.pts[i + 1];
        const dx = b.x - a.x;
        const dy = b.y - a.y;
        const len = Math.hypot(dx, dy) || 1;
        // Only the very first CFV puncture access segment starts lightly discovered
        const startDisc = v.id === 'cfv_iliac' && i === 0 ? 0.85 : 0.0;
        this.capsules.push({
          vesselId: v.id,
          name: v.name,
          stage: v.stage,
          isSideTrap: !!v.isSideTrap,
          isRV: !!v.isRV,
          isChamber: !!v.isChamber,
          isDistalTarget: this.caseConfig.distalBranches.includes(v.id),
          flowSpeed: v.flowSpeed || 90,
          ax: a.x,
          ay: a.y,
          ar: a.r,
          bx: b.x,
          by: b.y,
          br: b.r,
          tx: dx / len,
          ty: dy / len,
          len,
          discovered: startDisc,
          liveContrast: 0, // transient live opacification boost while dye passes through
        });
      }
    }

    // Anatomical valves positioned at true vertebral/cardiac landmarks
    this.valves = [
      {
        id: 'iliac_valve',
        name: 'External Iliac Valve',
        x: -102,
        y: 1525,
        nx: 0.45,
        ny: -0.89,
        radius: 15,
        type: 'venous',
      },
      {
        id: 'ivc_valve',
        name: 'IVC Valve / Eustachian Ridge',
        x: -34,
        y: 910,
        nx: 0.0,
        ny: -1.0,
        radius: 19,
        type: 'venous',
      },
      {
        id: 'tricuspid',
        name: 'Tricuspid Valve (T8)',
        x: -2,
        y: 706,
        nx: 0.96,
        ny: -0.26,
        radius: 21,
        type: 'tricuspid',
      },
      {
        id: 'pulmonary',
        name: 'Pulmonary Valve (T6)',
        x: 34,
        y: 576,
        nx: 0.06,
        ny: -0.998,
        radius: 19,
        type: 'pulmonary',
      },
    ];

    // RV free wall / apex / chordae arrhythmogenic zones (T7-T9 left of spine)
    this.rvIrritationZones = [
      { x: 92, y: 710, r: 28, label: 'RV FREE WALL' },
      { x: 80, y: 650, r: 24, label: 'RV CHORDAE' },
      { x: 52, y: 758, r: 24, label: 'RV APEX' },
    ];

    // Right Common Femoral Vein sheath access crossing right femoral head (viewer left)
    this.entryPoint = { x: -124, y: 1782, angle: -Math.PI / 2 + 0.06 };
  }

  _buildVessels() {
    return [
      // ========= STAGE 1: VENOUS ASCENT (Femoral Head -> L5 Confluence -> L1-L2 Renals -> T8 Diaphragm) =========
      {
        id: 'cfv_iliac',
        name: 'R. COMMON FEMORAL / ILIAC V.',
        stage: 1,
        flowSpeed: 105,
        pts: [
          { x: -124, y: 1795, r: 13 }, // Below right femoral head
          { x: -120, y: 1700, r: 13.5 }, // Over medial right femoral head
          { x: -115, y: 1605, r: 14 }, // External iliac along pelvic brim
          { x: -96,  y: 1510, r: 15 },
          { x: -64,  y: 1425, r: 16 }, // Right common iliac converging toward L5
          { x: -30,  y: 1358, r: 18 }, // IVC confluence at L5!
        ],
      },
      // Contralateral Left Common Iliac Vein (anatomical confluence at L5 - see Image 2!)
      {
        id: 'left_iliac_trap',
        name: 'L. COMMON ILIAC V. (BRANCH)',
        stage: 1,
        isSideTrap: true,
        flowSpeed: 30,
        pts: [
          { x: -30,  y: 1358, r: 15 },
          { x: 24,   y: 1420, r: 14 },
          { x: 76,   y: 1500, r: 13 },
          { x: 108,  y: 1600, r: 12 },
        ],
      },
      // Right Internal Iliac side-branch trap near SI joint
      {
        id: 'internal_iliac_trap',
        name: 'R. INTERNAL ILIAC V. (BRANCH)',
        stage: 1,
        isSideTrap: true,
        flowSpeed: 28,
        pts: [
          { x: -78,  y: 1460, r: 12 },
          { x: -126, y: 1480, r: 10 },
          { x: -154, y: 1518, r: 8 },
        ],
      },
      // Inferior Vena Cava ascending right of lumbar & lower thoracic spine (L5 -> T8)
      {
        id: 'ivc',
        name: 'INFERIOR VENA CAVA',
        stage: 1,
        flowSpeed: 120,
        pts: [
          { x: -30, y: 1358, r: 18 }, // L5
          { x: -32, y: 1264, r: 18.5 }, // L4
          { x: -32, y: 1180, r: 19 }, // L3
          { x: -33, y: 1098, r: 19.5 }, // L2
          { x: -34, y: 1018, r: 20 }, // L1
          { x: -35, y: 942,  r: 20 }, // T12
          { x: -35, y: 870,  r: 20.5 }, // T11
          { x: -36, y: 800,  r: 21 }, // T10 (intrahepatic IVC / diaphragm)
          { x: -40, y: 745,  r: 23 }, // T9 -> cavoatrial junction
        ],
      },
      // Bilateral Renal Veins at L1-L2 (see Image 2: Right renal shorter/lower, Left crosses spine)
      {
        id: 'right_renal_trap',
        name: 'RIGHT RENAL V. (L1-L2)',
        stage: 1,
        isSideTrap: true,
        flowSpeed: 35,
        pts: [
          { x: -33,  y: 1072, r: 12 },
          { x: -84,  y: 1064, r: 10 },
          { x: -128, y: 1058, r: 8 },
        ],
      },
      {
        id: 'left_renal_trap',
        name: 'LEFT RENAL V. (L1-L2)',
        stage: 1,
        isSideTrap: true,
        flowSpeed: 35,
        pts: [
          { x: -33, y: 1054, r: 12 },
          { x: 28,  y: 1046, r: 10.5 },
          { x: 96,  y: 1042, r: 9 },
          { x: 134, y: 1038, r: 7.5 },
        ],
      },
      // Hepatic Vein tributary right below diaphragm (T10)
      {
        id: 'hepatic_trap',
        name: 'RIGHT HEPATIC V. (T10)',
        stage: 1,
        isSideTrap: true,
        flowSpeed: 30,
        pts: [
          { x: -36,  y: 816, r: 11 },
          { x: -94,  y: 834, r: 9 },
          { x: -138, y: 860, r: 7.5 },
        ],
      },

      // ========= STAGE 2: RIGHT HEART TRAVERSAL (T6 - T9, centered over cardiac silhouette) =========
      {
        id: 'right_atrium',
        name: 'RIGHT ATRIUM (T7-T9)',
        stage: 2,
        isChamber: true,
        flowSpeed: 90,
        pts: [
          { x: -40, y: 745, r: 24 },
          { x: -48, y: 698, r: 38 }, // Right atrial bulge right of spine (T7-T8)
          { x: -32, y: 682, r: 34 },
          { x: -2,  y: 706, r: 22 }, // Tricuspid annulus (T8)
        ],
      },
      {
        id: 'right_ventricle',
        name: 'RIGHT VENTRICLE (T7-T9)',
        stage: 2,
        isRV: true,
        isChamber: true,
        flowSpeed: 130,
        pts: [
          { x: -2,  y: 706, r: 22 }, // Tricuspid valve
          { x: 34,  y: 718, r: 30 }, // RV inflow / body (T8-T9)
          { x: 64,  y: 696, r: 31 }, // Toward RV apex (left of spine)
          { x: 56,  y: 650, r: 27 }, // Mid RV
          { x: 42,  y: 610, r: 22 }, // RVOT ascending (T7)
          { x: 34,  y: 576, r: 19 }, // Pulmonary valve (T6-T7)
        ],
      },

      // ========= STAGE 3: PULMONARY ARTERIAL TREE (MPA at T5-T6, Bilateral Hila & Lobar Trees) =========
      // Compare directly to Reference Images 1, 4, and 5!
      {
        id: 'mpa',
        name: 'MAIN PULMONARY ARTERY (T5-T6)',
        stage: 3,
        isChamber: true,
        flowSpeed: 145,
        pts: [
          { x: 34, y: 576, r: 20 }, // Above pulmonary valve
          { x: 36, y: 536, r: 23 }, // MPA trunk (left mediastinal border, T5-T6)
          { x: 26, y: 498, r: 24 }, // Pulmonary bifurcation saddle at T5!
        ],
      },

      // --- RIGHT PULMONARY ARTERY TREE (viewer LEFT: x < 0, crossing spine at T5-T6) ---
      {
        id: 'rpa_trunk',
        name: 'RIGHT PULMONARY ARTERY (T5)',
        stage: 3,
        flowSpeed: 130,
        pts: [
          { x: 26,   y: 498, r: 22 },
          { x: -28,  y: 508, r: 19 }, // Sweeps horizontally right across T5-T6
          { x: -84,  y: 516, r: 17.5 }, // Right hilum
          { x: -124, y: 530, r: 16 }, // Origin of right interlobar artery
        ],
      },
      {
        id: 'rpa_upper',
        name: 'RIGHT UPPER LOBAR PA',
        stage: 3,
        flowSpeed: 105,
        pts: [
          { x: -96,  y: 514, r: 13 }, // Truncus anterior ascending into right upper lobe
          { x: -118, y: 462, r: 11 },
          { x: -136, y: 405, r: 9 },
          { x: -148, y: 348, r: 6.5 },
        ],
      },
      {
        id: 'rpa_upper_lat',
        name: 'RUL POSTERIOR SEGMENTAL PA',
        stage: 3,
        flowSpeed: 90,
        pts: [
          { x: -122, y: 454, r: 8.5 },
          { x: -168, y: 422, r: 7 },
          { x: -206, y: 396, r: 5 },
        ],
      },
      {
        id: 'rpa_interlobar',
        name: 'RIGHT INTERLOBAR PA',
        stage: 3,
        flowSpeed: 115,
        pts: [
          { x: -124, y: 530, r: 15.5 }, // Classic descending right interlobar trunk (Image 5D!)
          { x: -148, y: 562, r: 14.5 },
          { x: -168, y: 616, r: 13 },
          { x: -182, y: 676, r: 10.5 },
        ],
      },
      {
        id: 'rpa_mid',
        name: 'RIGHT MIDDLE LOBAR PA',
        stage: 3,
        flowSpeed: 95,
        pts: [
          { x: -158, y: 586, r: 10.5 },
          { x: -204, y: 598, r: 8.5 },
          { x: -242, y: 614, r: 6 },
        ],
      },
      {
        id: 'rpa_basal_lat',
        name: 'RLL LATERAL BASAL PA',
        stage: 3,
        flowSpeed: 95,
        pts: [
          { x: -182, y: 676, r: 9.5 },
          { x: -214, y: 726, r: 7.5 },
          { x: -236, y: 768, r: 5.5 },
        ],
      },
      {
        id: 'rpa_basal_med',
        name: 'RLL MEDIAL BASAL PA',
        stage: 3,
        flowSpeed: 90,
        pts: [
          { x: -178, y: 668, r: 9 },
          { x: -154, y: 722, r: 7 },
          { x: -136, y: 762, r: 5 },
        ],
      },

      // --- LEFT PULMONARY ARTERY TREE (viewer RIGHT: x > 0, arching over left hilum at T5) ---
      {
        id: 'lpa_trunk',
        name: 'LEFT PULMONARY ARTERY (T5)',
        stage: 3,
        flowSpeed: 130,
        pts: [
          { x: 26,  y: 498, r: 21 },
          { x: 74,  y: 494, r: 18 }, // Slightly higher left hilum (classic anatomy!)
          { x: 118, y: 516, r: 16 },
        ],
      },
      {
        id: 'lpa_upper',
        name: 'LEFT UPPER LOBAR PA',
        stage: 3,
        flowSpeed: 105,
        pts: [
          { x: 96,  y: 502, r: 12.5 }, // Compare Image 1c/d!
          { x: 114, y: 446, r: 10.5 },
          { x: 132, y: 386, r: 8.5 },
          { x: 146, y: 332, r: 6 },
        ],
      },
      {
        id: 'lpa_upper_lat',
        name: 'LUL APICOPOSTERIOR PA',
        stage: 3,
        flowSpeed: 90,
        pts: [
          { x: 116, y: 442, r: 8.5 },
          { x: 162, y: 408, r: 6.8 },
          { x: 202, y: 382, r: 5 },
        ],
      },
      {
        id: 'lpa_interlobar',
        name: 'LEFT INTERLOBAR / LOWER PA',
        stage: 3,
        flowSpeed: 115,
        pts: [
          { x: 118, y: 516, r: 15 },
          { x: 148, y: 556, r: 14 },
          { x: 172, y: 612, r: 12.5 },
          { x: 188, y: 674, r: 10 },
        ],
      },
      {
        id: 'lpa_lingula',
        name: 'LEFT LINGULAR PA',
        stage: 3,
        flowSpeed: 95,
        pts: [
          { x: 160, y: 582, r: 10 },
          { x: 206, y: 594, r: 8 },
          { x: 244, y: 610, r: 5.5 },
        ],
      },
      {
        id: 'lpa_basal_lat',
        name: 'LLL LATERAL BASAL PA',
        stage: 3,
        flowSpeed: 95,
        pts: [
          { x: 188, y: 674, r: 9 },
          { x: 222, y: 724, r: 7 },
          { x: 244, y: 768, r: 5 },
        ],
      },
      {
        id: 'lpa_basal_med',
        name: 'LLL ANTEROMEDIAL BASAL PA',
        stage: 3,
        flowSpeed: 90,
        pts: [
          { x: 184, y: 668, r: 8.5 },
          { x: 160, y: 726, r: 6.8 },
          { x: 142, y: 768, r: 5 },
        ],
      },
    ];
  }

  /**
   * Mark nearby vessel capsules (and thrombus!) as permanently discovered when
   * radiopaque contrast dye washes through them.
   */
  discoverAt(x, y, radius = 26, amount = 0.25) {
    for (let i = 0; i < this.capsules.length; i++) {
      const c = this.capsules[i];
      const vx = x - c.ax;
      const vy = y - c.ay;
      const t = clamp((vx * c.tx + vy * c.ty) / c.len, 0, 1);
      const cx = c.ax + c.tx * (t * c.len);
      const cy = c.ay + c.ty * (t * c.len);
      const r = c.ar + (c.br - c.ar) * t;
      const dist = Math.hypot(x - cx, y - cy);
      if (dist <= r + radius) {
        c.discovered = Math.min(1, c.discovered + amount);
        c.liveContrast = Math.min(1, c.liveContrast + amount * 1.4);
      }
    }

    // Discover target thrombus filling defect when contrast washes up to it
    const clot = this.caseConfig;
    const dc = Math.hypot(x - clot.clotCenter.x, y - clot.clotCenter.y);
    if (dc <= clot.clotRadius + radius + 24) {
      this.clotDiscovery = Math.min(1, this.clotDiscovery + amount * 1.2);
    }
  }

  /** Decay transient live contrast glow each frame (while preserving permanent `discovered` roadmap!) */
  decayLiveContrast(dt) {
    for (let i = 0; i < this.capsules.length; i++) {
      if (this.capsules[i].liveContrast > 0) {
        this.capsules[i].liveContrast = Math.max(0, this.capsules[i].liveContrast - dt * 0.45);
      }
    }
  }

  /** Return overall % of vessels discovered (for clinical HUD / stats) */
  getDiscoveryPercent() {
    let sum = 0;
    for (let i = 0; i < this.capsules.length; i++) sum += this.capsules[i].discovered;
    return Math.round((sum / this.capsules.length) * 100);
  }

  /**
   * Evaluate signed distance to the vascular lumen at (x, y).
   *   d < 0 : inside lumen
   *   d > 0 : outside vessel wall
   */
  queryPoint(x, y, systole = 0) {
    let smoothD = 1e6;
    let bestHardD = 1e6;
    let bestCap = this.capsules[0];
    let bestT = 0;

    for (let i = 0; i < this.capsules.length; i++) {
      const c = this.capsules[i];
      const vx = x - c.ax;
      const vy = y - c.ay;
      const proj = vx * c.tx + vy * c.ty;
      const t = clamp(proj / c.len, 0, 1);
      const cx = c.ax + c.tx * (t * c.len);
      const cy = c.ay + c.ty * (t * c.len);
      const dist = Math.hypot(x - cx, y - cy);

      let radius = c.ar + (c.br - c.ar) * t;
      if (c.isRV) {
        radius *= 1 - systole * 0.20;
      }

      const d = dist - radius;
      if (d < bestHardD) {
        bestHardD = d;
        bestCap = c;
        bestT = t;
      }
      smoothD = i === 0 ? d : smin(smoothD, d, 10);
    }

    return {
      sdf: smoothD,
      hardD: bestHardD,
      capsule: bestCap,
      t: bestT,
      vesselId: bestCap.vesselId,
      vesselName: bestCap.name,
      stage: bestCap.stage,
      isRV: bestCap.isRV,
      isSideTrap: bestCap.isSideTrap,
      isChamber: bestCap.isChamber,
      flowX: bestCap.tx * bestCap.flowSpeed,
      flowY: bestCap.ty * bestCap.flowSpeed,
    };
  }

  /** Outward unit normal of the vessel wall */
  getWallNormal(x, y, systole = 0) {
    const eps = 1.8;
    const dx = this.queryPoint(x + eps, y, systole).sdf - this.queryPoint(x - eps, y, systole).sdf;
    const dy = this.queryPoint(x, y + eps, systole).sdf - this.queryPoint(x, y - eps, systole).sdf;
    const mag = Math.hypot(dx, dy) || 1;
    return { x: dx / mag, y: dy / mag };
  }

  /** Check dynamic valve leaflet resistance */
  checkValveResistance(x, y, ecg, timeSec) {
    for (const v of this.valves) {
      const dx = x - v.x;
      const dy = y - v.y;
      const along = dx * v.nx + dy * v.ny;
      if (Math.abs(along) > 12) continue;
      const perp = Math.abs(-dx * v.ny + dy * v.nx);
      let openFrac = 0.85;
      if (v.type === 'venous') {
        openFrac = 0.58 + 0.14 * Math.sin(timeSec * 3.2 + v.y * 0.01);
      } else if (v.type === 'tricuspid') {
        openFrac = 0.30 + 0.66 * ecg.tricuspidOpen;
      } else if (v.type === 'pulmonary') {
        openFrac = 0.28 + 0.68 * ecg.pulmonaryOpen;
      }
      const openRadius = v.radius * openFrac;
      if (perp > openRadius * 0.85 && perp < v.radius * 1.15) {
        return {
          blocked: true,
          valve: v,
          openFrac,
          pushBackX: -v.nx,
          pushBackY: -v.ny,
        };
      }
    }
    return { blocked: false };
  }

  /** Check whether tip is irritating the RV free wall or chordae */
  checkRVIrritation(x, y, systole) {
    for (const z of this.rvIrritationZones) {
      const zx = z.x - systole * 7;
      const d = Math.hypot(x - zx, y - z.y);
      if (d < z.r) {
        return { irritated: true, intensity: 1 - d / z.r, label: z.label };
      }
    }
    return { irritated: false, intensity: 0, label: '' };
  }
}
