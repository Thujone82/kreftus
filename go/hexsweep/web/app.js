(function () {
  const params = new URLSearchParams(window.location.search);
  const TOKEN = params.get("token") || "";

  const SQRT3 = Math.sqrt(3);
  const DIGIT_COLORS_DARK = {
    1: "#2563eb",
    2: "#16a34a",
    3: "#dc2626",
    4: "#7c3aed",
    5: "#d97706",
    6: "#0d9488",
  };
  const DIGIT_COLORS_LIGHT = {
    1: "#1d4ed8",
    2: "#15803d",
    3: "#dc2626",
    4: "#6d28d9",
    5: "#b45309",
    6: "#0f766e",
  };

  let snap = null;
  let busy = false;
  let timerSyncedAt = 0;
  let baseElapsedMs = 0;
  let timerInterval = null;
  let bannerDismissed = false;

  // Viewport / Canvas state
  const canvas = document.getElementById("hex-canvas");
  const ctx = canvas.getContext("2d");
  const viewportEl = document.getElementById("board-viewport");

  let dpr = window.devicePixelRatio || 1;
  let viewW = 800;
  let viewH = 500;
  let panX = 0;
  let panY = 0;
  let fitRadius = 24;
  let effectiveRadius = 24;
  let originX = 0;
  let originY = 0;

  let hoverCell = null; // {col, row}
  let leftDown = false;
  let rightDown = false;
  let middleDown = false;
  let chordActive = false;
  let chordAnchor = null; // {col, row}
  let pressingCell = null; // {col, row}
  let panning = false;
  let panStartX = 0;
  let panStartY = 0;
  let panOriginX = 0;
  let panOriginY = 0;
  let suppressNextClick = false;
  let suppressNextContext = false;

  // Reveal wave animation map: "col,row" -> { startAt, delay }
  const animMap = new Map();
  let animRaf = 0;

  async function apiFetch(path, bodyObj) {
    const opts = {
      method: bodyObj === undefined ? "GET" : "POST",
      headers: {
        "X-Hexsweep-Token": TOKEN,
      },
    };
    if (bodyObj !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(bodyObj);
    }
    const res = await fetch(path, opts);
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    return res.json();
  }

  function effectiveTheme() {
    if (!snap) return "dark";
    const t = snap.settings.theme;
    if (t === "light") return "light";
    if (t === "system") return snap.systemDark ? "dark" : "light";
    return "dark";
  }

  function applySnapshot(nextSnap, resetPan) {
    const prevCols = snap ? snap.cols : 0;
    const prevRows = snap ? snap.rows : 0;
    const prevStatus = snap ? snap.status : "";

    snap = nextSnap;
    baseElapsedMs = snap.elapsedMs || 0;
    timerSyncedAt = performance.now();

    if (snap.status !== "won" && snap.status !== "lost") {
      bannerDismissed = false;
    } else if (prevStatus !== snap.status) {
      bannerDismissed = false;
    }

    if (resetPan || prevCols !== snap.cols || prevRows !== snap.rows) {
      panX = 0;
      panY = 0;
    }

    // Configure audio & trigger sound
    window.HexAudio.configure(snap.settings.soundEnabled, snap.settings.soundVolume);
    if (snap.soundEvent) {
      const waveLen = snap.lastRevealed ? snap.lastRevealed.length : 0;
      window.HexAudio.play(snap.soundEvent, waveLen);
    }

    // Queue reveal wave animations
    if (snap.lastRevealed && snap.lastRevealed.length > 0) {
      const now = performance.now();
      for (const w of snap.lastRevealed) {
        animMap.set(`${w.col},${w.row}`, {
          startAt: now + Math.min(180, w.dist * 11),
        });
      }
      scheduleAnimLoop();
    }

    updateUI();
    computeLayout();
    drawBoard();
  }

  function scheduleAnimLoop() {
    if (animRaf) return;
    const step = (now) => {
      let active = false;
      for (const [key, item] of animMap.entries()) {
        if (now - item.startAt < 170) {
          active = true;
        } else {
          animMap.delete(key);
        }
      }
      drawBoard();
      if (active) {
        animRaf = requestAnimationFrame(step);
      } else {
        animRaf = 0;
      }
    };
    animRaf = requestAnimationFrame(step);
  }

  function formatMineCounter(n) {
    if (n < 0) {
      const abs = Math.min(99, Math.abs(n));
      return "-" + String(abs).padStart(2, "0");
    }
    return String(Math.min(999, n)).padStart(3, "0");
  }

  function formatTimer(ms) {
    const totalSec = Math.max(0, Math.floor(ms / 1000));
    const mins = Math.floor(totalSec / 60);
    const secs = totalSec % 60;
    return String(mins).padStart(2, "0") + ":" + String(secs).padStart(2, "0");
  }

  function updateTimerDisplay() {
    if (!snap) return;
    let ms = baseElapsedMs;
    if (snap.status === "playing") {
      ms += performance.now() - timerSyncedAt;
    }
    document.getElementById("hud-timer").textContent = formatTimer(ms);
  }

  function renderSmiley() {
    const svg = document.getElementById("smiley-svg");
    if (!snap) return;
    let mood = "normal";
    if (snap.status === "won") mood = "won";
    else if (snap.status === "lost") mood = "lost";
    else if (pressingCell || chordActive) mood = "tense";

    let face = `
      <defs>
        <radialGradient id="sg" cx="35%" cy="30%" r="70%">
          <stop offset="0%" stop-color="#fde047"/>
          <stop offset="70%" stop-color="#facc15"/>
          <stop offset="100%" stop-color="#eab308"/>
        </radialGradient>
      </defs>
      <circle cx="20" cy="20" r="16" fill="url(#sg)" stroke="#a16207" stroke-width="1.5"/>
    `;

    if (mood === "won") {
      face += `
        <rect x="8.5" y="12.5" width="9.5" height="6" rx="2" fill="#0f172a"/>
        <rect x="22" y="12.5" width="9.5" height="6" rx="2" fill="#0f172a"/>
        <line x1="18" y1="15" x2="22" y2="15" stroke="#0f172a" stroke-width="2"/>
        <line x1="6" y1="14" x2="9" y2="14.5" stroke="#0f172a" stroke-width="1.6"/>
        <line x1="34" y1="14" x2="31" y2="14.5" stroke="#0f172a" stroke-width="1.6"/>
        <path d="M13 24.5 Q20 30.5 27 24.5" fill="none" stroke="#422006" stroke-width="2.2" stroke-linecap="round"/>
      `;
    } else if (mood === "lost") {
      face += `
        <path d="M11 13l5 5M16 13l-5 5M24 13l5 5M29 13l-5 5" stroke="#422006" stroke-width="2.2" stroke-linecap="round"/>
        <path d="M13 27.5 Q20 22.5 27 27.5" fill="none" stroke="#422006" stroke-width="2.2" stroke-linecap="round"/>
      `;
    } else if (mood === "tense") {
      face += `
        <circle cx="14.5" cy="15.5" r="2.2" fill="#422006"/>
        <circle cx="25.5" cy="15.5" r="2.2" fill="#422006"/>
        <ellipse cx="20" cy="25.5" rx="3.2" ry="4" fill="#422006"/>
      `;
    } else {
      face += `
        <circle cx="14.5" cy="15.5" r="2.2" fill="#422006"/>
        <circle cx="25.5" cy="15.5" r="2.2" fill="#422006"/>
        <path d="M13.5 23.8 Q20 29.2 26.5 23.8" fill="none" stroke="#422006" stroke-width="2.2" stroke-linecap="round"/>
      `;
    }
    svg.innerHTML = face;
  }

  function updateUI() {
    if (!snap) return;

    const theme = effectiveTheme();
    document.documentElement.setAttribute("data-theme", theme);
    document.title = `Hexsweep - ${diffDisplayName(snap.difficulty)}`;

    // Theme quick icon
    document.getElementById("icon-theme-moon").classList.toggle("hidden", theme === "light");
    document.getElementById("icon-theme-sun").classList.toggle("hidden", theme === "dark");

    // Sound quick icon & menu
    const sndOn = snap.settings.soundEnabled;
    document.getElementById("icon-sound-on").classList.toggle("hidden", !sndOn);
    document.getElementById("icon-sound-off").classList.toggle("hidden", sndOn);
    document.getElementById("btn-sound-toggle").classList.toggle("muted", !sndOn);
    document.getElementById("volume-slider").value = Math.round((snap.settings.soundVolume || 0.7) * 100);

    // HUD counters
    document.getElementById("hud-mines").textContent = formatMineCounter(snap.minesRemaining);
    updateTimerDisplay();
    renderSmiley();

    // Difficulty pills & menu checks
    document.querySelectorAll(".diff-pill").forEach((el) => {
      el.classList.toggle("active", el.dataset.diff === snap.difficulty);
    });
    document.querySelectorAll("[data-diff-check]").forEach((el) => {
      el.textContent = el.dataset.diffCheck === snap.difficulty ? "✓" : "";
    });
    document.querySelectorAll("[data-theme-check]").forEach((el) => {
      el.textContent = el.dataset.themeCheck === snap.settings.theme ? "✓" : "";
    });

    document.getElementById("check-sound").textContent = sndOn ? "✓" : "";
    document.getElementById("check-question").textContent = snap.settings.showQuestionMarks ? "✓" : "";
    document.getElementById("check-neighbors").textContent = snap.settings.highlightNeighbors ? "✓" : "";
    document.getElementById("check-zoom-fit").textContent = snap.settings.zoomMode === "fit" ? "✓" : "";

    // Restart & Pause menu states
    document.getElementById("menu-restart").disabled = !snap.canRestart;
    const pauseBtn = document.getElementById("menu-pause");
    pauseBtn.disabled = snap.status !== "playing" && snap.status !== "paused";
    pauseBtn.querySelector("span").textContent = snap.status === "paused" ? "Resume Game" : "Pause Game";

    // Pause veil
    document.getElementById("pause-veil").classList.toggle("hidden", snap.status !== "paused");

    // Result banner
    const banner = document.getElementById("result-banner");
    const showResult = (snap.status === "won" || snap.status === "lost") && !bannerDismissed;
    banner.classList.toggle("hidden", !showResult);
    if (showResult) {
      const badge = document.getElementById("result-badge");
      const title = document.getElementById("result-title");
      const sub = document.getElementById("result-sub");
      if (snap.status === "won") {
        badge.textContent = snap.newBestTime ? "NEW BEST" : "VICTORY";
        badge.classList.remove("lost");
        title.textContent = "Hexfield Cleared!";
        sub.textContent = `Time: ${formatTimer(snap.elapsedMs)} · ${diffDisplayName(snap.difficulty)}`;
      } else {
        badge.textContent = "DETONATED";
        badge.classList.add("lost");
        title.textContent = "Mine Triggered";
        sub.textContent = `Cleared ${snap.revealedCount} of ${snap.safeTotal} safe tiles in ${formatTimer(snap.elapsedMs)}`;
      }
    }

    // Status bar
    const label = diffDisplayName(snap.difficulty);
    document.getElementById("status-text").textContent =
      `Hexagonal Grid · 6 Neighbors per Cell · ${label} ${snap.cols}×${snap.rows} · Flags: ${snap.flagsPlaced}/${snap.totalMines}`;
    updateZoomLabel();

    // About info
    document.getElementById("about-version").textContent = `Version ${snap.version}`;
    const shortSha = snap.buildCommit && snap.buildCommit !== "dev" ? snap.buildCommit.slice(0, 8) : "dev";
    document.getElementById("about-meta").textContent = `Build: ${shortSha}${snap.buildTime ? " · " + snap.buildTime : ""}`;
  }

  function updateZoomLabel() {
    if (!snap) return;
    const zoomBtn = document.getElementById("status-zoom");
    if (snap.settings.zoomMode === "fit") {
      const pct = Math.round((effectiveRadius / 24) * 100);
      zoomBtn.textContent = `Zoom: Fit (${pct}%)`;
    } else {
      zoomBtn.textContent = `Zoom: ${snap.settings.zoomPct}%`;
    }
  }

  function diffDisplayName(diff) {
    switch (diff) {
      case "beginner": return "Beginner";
      case "intermediate": return "Intermediate";
      case "expert": return "Expert";
      case "custom": return "Custom";
      default: return "Expert";
    }
  }

  // Hex Geometry (Pointy-Top Even-R)
  function neighborsOf(col, row, cols, rows) {
    const offs = row % 2 === 0
      ? [[-1, 0], [1, 0], [0, -1], [1, -1], [0, 1], [1, 1]]
      : [[-1, 0], [1, 0], [-1, -1], [0, -1], [-1, 1], [0, 1]];
    const out = [];
    for (const [dc, dr] of offs) {
      const nc = col + dc;
      const nr = row + dr;
      if (nc >= 0 && nc < cols && nr >= 0 && nr < rows) {
        out.push({ col: nc, row: nr });
      }
    }
    return out;
  }

  function computeLayout() {
    if (!snap) return;
    const padX = 30;
    const padY = 26;
    const availW = Math.max(120, viewW - padX * 2);
    const availH = Math.max(120, viewH - padY * 2);

    const widthUnits = (snap.cols + 0.5) * SQRT3;
    const heightUnits = snap.rows * 1.5 + 0.5;

    fitRadius = Math.max(10, Math.min(44, Math.min(availW / widthUnits, availH / heightUnits)));
    if (snap.settings.zoomMode === "fit") {
      effectiveRadius = fitRadius;
    } else {
      effectiveRadius = Math.max(10, Math.min(60, 24 * (snap.settings.zoomPct / 100)));
    }

    const totalW = widthUnits * effectiveRadius;
    const totalH = heightUnits * effectiveRadius;

    // Clamp pan when board fits inside viewport
    if (totalW <= availW) panX = 0;
    else {
      const maxPanX = (totalW - availW) * 0.5 + 24;
      panX = Math.max(-maxPanX, Math.min(maxPanX, panX));
    }
    if (totalH <= availH) panY = 0;
    else {
      const maxPanY = (totalH - availH) * 0.5 + 24;
      panY = Math.max(-maxPanY, Math.min(maxPanY, panY));
    }

    originX = (viewW - totalW) * 0.5 + SQRT3 * 0.5 * effectiveRadius + panX;
    originY = (viewH - totalH) * 0.5 + effectiveRadius + panY;
    updateZoomLabel();
  }

  function hexCenter(col, row) {
    const dx = SQRT3 * effectiveRadius;
    const dy = 1.5 * effectiveRadius;
    const x = originX + col * dx + (row % 2 === 0 ? dx * 0.5 : 0);
    const y = originY + row * dy;
    return { x, y };
  }

  function pointInHex(px, py, cx, cy, r) {
    const dx = Math.abs(px - cx);
    const dy = Math.abs(py - cy);
    const halfW = (SQRT3 * 0.5) * r;
    if (dx > halfW || dy > r) return false;
    return (halfW * r - halfW * dy - 0.5 * r * dx) >= -0.001;
  }

  function hitTestHex(mx, my) {
    if (!snap || snap.status === "paused") return null;
    const dx = SQRT3 * effectiveRadius;
    const dy = 1.5 * effectiveRadius;
    const approxRow = Math.round((my - originY) / dy);
    const approxCol = Math.round((mx - originX - (approxRow % 2 === 0 ? dx * 0.5 : 0)) / dx);

    let best = null;
    let bestDist = Infinity;
    for (let r = approxRow - 1; r <= approxRow + 1; r++) {
      if (r < 0 || r >= snap.rows) continue;
      for (let c = approxCol - 1; c <= approxCol + 1; c++) {
        if (c < 0 || c >= snap.cols) continue;
        const center = hexCenter(c, r);
        if (pointInHex(mx, my, center.x, center.y, effectiveRadius * 0.96)) {
          const d2 = (mx - center.x) ** 2 + (my - center.y) ** 2;
          if (d2 < bestDist) {
            bestDist = d2;
            best = { col: c, row: r };
          }
        }
      }
    }
    return best;
  }

  function traceHex(c, x, y, r) {
    c.beginPath();
    for (let i = 0; i < 6; i++) {
      const ang = (Math.PI / 180) * (60 * i - 90);
      const vx = x + r * Math.cos(ang);
      const vy = y + r * Math.sin(ang);
      if (i === 0) c.moveTo(vx, vy);
      else c.lineTo(vx, vy);
    }
    c.closePath();
  }

  function drawBoard() {
    if (!snap) return;
    const dark = effectiveTheme() === "dark";

    ctx.save();
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    // Clear board background
    ctx.fillStyle = dark ? "#141a23" : "#e5ebf3";
    ctx.fillRect(0, 0, viewW, viewH);

    // Precompute neighbor highlight & chord preview sets
    const neighborSet = new Set();
    const chordPreviewSet = new Set();
    if (hoverCell && snap.settings.highlightNeighbors && snap.status !== "paused") {
      for (const n of neighborsOf(hoverCell.col, hoverCell.row, snap.cols, snap.rows)) {
        neighborSet.add(`${n.col},${n.row}`);
      }
    }
    if (chordActive && chordAnchor && snap.status === "playing") {
      const anchorCell = snap.cells[chordAnchor.row * snap.cols + chordAnchor.col];
      if (anchorCell && anchorCell.state === 1 && anchorCell.adj > 0) {
        for (const n of neighborsOf(chordAnchor.col, chordAnchor.row, snap.cols, snap.rows)) {
          const nc = snap.cells[n.row * snap.cols + n.col];
          if (nc && (nc.state === 0 || nc.state === 3)) {
            chordPreviewSet.add(`${n.col},${n.row}`);
          }
        }
      }
    }

    const r = effectiveRadius * 0.945;
    const now = performance.now();
    const digitColors = dark ? DIGIT_COLORS_DARK : DIGIT_COLORS_LIGHT;

    for (let row = 0; row < snap.rows; row++) {
      for (let col = 0; col < snap.cols; col++) {
        const idx = row * snap.cols + col;
        const cell = snap.cells[idx];
        const { x, y } = hexCenter(col, row);
        const key = `${col},${row}`;

        // Animation scale for newly revealed tiles
        let drawR = r;
        if (cell.state === 1 && animMap.has(key)) {
          const elapsed = now - animMap.get(key).startAt;
          if (elapsed < 0) {
            drawUnrevealedTile(x, y, r, dark, false, false);
            continue;
          }
          const t = Math.min(1, elapsed / 150);
          drawR = r * (0.86 + 0.14 * (1 - (1 - t) * (1 - t)));
        }

        const isHover = hoverCell && hoverCell.col === col && hoverCell.row === row;
        const isDepressed =
          (pressingCell && pressingCell.col === col && pressingCell.row === row && cell.state !== 1 && cell.state !== 2) ||
          chordPreviewSet.has(key);

        if (cell.state === 1) {
          // Revealed cell
          if (cell.exploded) {
            traceHex(ctx, x, y, drawR);
            ctx.fillStyle = "#dc2626";
            ctx.fill();
            ctx.lineWidth = Math.max(1, r * 0.05);
            ctx.strokeStyle = "#991b1b";
            ctx.stroke();
            drawMine(x, y, drawR * 0.56, true);
          } else {
            traceHex(ctx, x, y, drawR);
            const grad = ctx.createLinearGradient(x, y - drawR, x, y + drawR);
            if (dark) {
              grad.addColorStop(0, "#e6edf5");
              grad.addColorStop(1, "#d3dde9");
            } else {
              grad.addColorStop(0, "#ffffff");
              grad.addColorStop(1, "#f1f5f9");
            }
            ctx.fillStyle = grad;
            ctx.fill();
            ctx.lineWidth = Math.max(1, r * 0.045);
            ctx.strokeStyle = dark ? "#68778c" : "#cbd5e1";
            ctx.stroke();

            if (cell.mine) {
              drawMine(x, y, drawR * 0.54, false);
            } else if (cell.adj > 0) {
              ctx.fillStyle = digitColors[cell.adj] || "#1e293b";
              ctx.font = `700 ${Math.round(drawR * 0.94)}px "Segoe UI", system-ui, sans-serif`;
              ctx.textAlign = "center";
              ctx.textBaseline = "middle";
              ctx.fillText(String(cell.adj), x, y + drawR * 0.04);
            }
          }
        } else {
          // Unrevealed / Flagged / Question
          drawUnrevealedTile(x, y, r, dark, isDepressed, neighborSet.has(key));

          if (cell.state === 2) {
            drawFlag(x, y, r, cell.wrongFlag);
          } else if (cell.state === 3) {
            ctx.fillStyle = dark ? "#fbbf24" : "#d97706";
            ctx.font = `700 ${Math.round(r * 0.88)}px "Segoe UI", system-ui, sans-serif`;
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            ctx.fillText("?", x, y + r * 0.04);
          } else if (snap.status === "lost" && cell.mine) {
            // Unflagged mine exposed on loss
            drawMine(x, y, r * 0.52, false);
          }
        }

        if (neighborSet.has(key) && !isHover) {
          traceHex(ctx, x, y, r * 0.96);
          ctx.lineWidth = Math.max(1.2, r * 0.06);
          ctx.strokeStyle = dark ? "rgba(56, 189, 248, 0.55)" : "rgba(37, 99, 235, 0.5)";
          ctx.stroke();
        }
      }
    }

    // Draw luminous hover ring last so its glow isn't clipped by adjacent tiles
    if (hoverCell && snap.status !== "paused") {
      const idx = hoverCell.row * snap.cols + hoverCell.col;
      const cell = snap.cells[idx];
      if (cell && cell.state !== 1) {
        const { x, y } = hexCenter(hoverCell.col, hoverCell.row);
        ctx.save();
        traceHex(ctx, x, y, r);
        ctx.shadowColor = dark ? "rgba(226, 240, 255, 0.78)" : "rgba(37, 99, 235, 0.55)";
        ctx.shadowBlur = Math.max(6, r * 0.45);
        ctx.lineWidth = Math.max(1.8, r * 0.09);
        ctx.strokeStyle = dark ? "#e2e8f0" : "#2563eb";
        ctx.stroke();
        ctx.restore();
      }
    }

    ctx.restore();
  }

  function drawUnrevealedTile(x, y, r, dark, depressed, highlightedNeighbor) {
    traceHex(ctx, x, y, r);
    const grad = ctx.createLinearGradient(x - r * 0.3, y - r, x + r * 0.3, y + r);
    if (depressed) {
      if (dark) {
        grad.addColorStop(0, "#242e3b");
        grad.addColorStop(1, "#2f3b4c");
      } else {
        grad.addColorStop(0, "#7c8ba1");
        grad.addColorStop(1, "#94a3b8");
      }
    } else if (dark) {
      grad.addColorStop(0, highlightedNeighbor ? "#4c5b6f" : "#425062");
      grad.addColorStop(1, "#2b3543");
    } else {
      grad.addColorStop(0, highlightedNeighbor ? "#aebcce" : "#9aa9bc");
      grad.addColorStop(1, "#7b8ba1");
    }
    ctx.fillStyle = grad;
    ctx.fill();

    // Outer hex edge
    ctx.lineWidth = Math.max(1, r * 0.05);
    ctx.strokeStyle = dark ? "#1b222c" : "#64748b";
    ctx.stroke();

    // Subtle top-left bevel highlight
    if (!depressed) {
      ctx.beginPath();
      for (let i = 4; i <= 6; i++) {
        const idx = i % 6;
        const ang = (Math.PI / 180) * (60 * idx - 90);
        const vx = x + (r * 0.90) * Math.cos(ang);
        const vy = y + (r * 0.90) * Math.sin(ang);
        if (i === 4) ctx.moveTo(vx, vy);
        else ctx.lineTo(vx, vy);
      }
      ctx.lineWidth = Math.max(1, r * 0.055);
      ctx.strokeStyle = dark ? "rgba(255, 255, 255, 0.14)" : "rgba(255, 255, 255, 0.38)";
      ctx.stroke();
    }
  }

  function drawFlag(x, y, r, wrongFlag) {
    const s = r * 0.56;
    // Pole
    ctx.strokeStyle = "#cbd5e1";
    ctx.lineWidth = Math.max(1.6, r * 0.09);
    ctx.lineCap = "round";
    ctx.beginPath();
    ctx.moveTo(x - s * 0.22, y - s * 0.72);
    ctx.lineTo(x - s * 0.22, y + s * 0.65);
    ctx.stroke();

    // Base
    ctx.fillStyle = "#94a3b8";
    ctx.beginPath();
    ctx.ellipse(x - s * 0.22, y + s * 0.68, s * 0.42, s * 0.15, 0, 0, Math.PI * 2);
    ctx.fill();

    // Red flag pennant
    ctx.fillStyle = "#ef4444";
    ctx.beginPath();
    ctx.moveTo(x - s * 0.17, y - s * 0.72);
    ctx.lineTo(x + s * 0.72, y - s * 0.35);
    ctx.lineTo(x - s * 0.17, y + s * 0.02);
    ctx.closePath();
    ctx.fill();

    if (wrongFlag) {
      ctx.strokeStyle = "#ff2e2e";
      ctx.lineWidth = Math.max(2.2, r * 0.13);
      ctx.beginPath();
      ctx.moveTo(x - s * 0.75, y - s * 0.75);
      ctx.lineTo(x + s * 0.75, y + s * 0.75);
      ctx.moveTo(x + s * 0.75, y - s * 0.75);
      ctx.lineTo(x - s * 0.75, y + s * 0.75);
      ctx.stroke();
    }
  }

  function drawMine(x, y, radius, exploded) {
    ctx.save();
    ctx.strokeStyle = exploded ? "#450a0a" : "#0f172a";
    ctx.fillStyle = exploded ? "#1e1b18" : "#0f172a";
    ctx.lineWidth = Math.max(1.6, radius * 0.2);
    ctx.lineCap = "round";

    for (let i = 0; i < 4; i++) {
      const ang = (Math.PI / 4) * i;
      const dx = Math.cos(ang) * radius * 1.15;
      const dy = Math.sin(ang) * radius * 1.15;
      ctx.beginPath();
      ctx.moveTo(x - dx, y - dy);
      ctx.lineTo(x + dx, y + dy);
      ctx.stroke();
    }

    ctx.beginPath();
    ctx.arc(x, y, radius * 0.68, 0, Math.PI * 2);
    ctx.fill();

    ctx.fillStyle = exploded ? "#fca5a5" : "#e2e8f0";
    ctx.beginPath();
    ctx.arc(x - radius * 0.22, y - radius * 0.22, radius * 0.18, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();
  }

  // Actions
  async function performAction(path, payload, resetPan) {
    if (busy) return;
    busy = true;
    try {
      const next = await apiFetch(path, payload);
      applySnapshot(next, resetPan);
    } catch (err) {
      console.error(err);
    } finally {
      busy = false;
    }
  }

  function startNewGame(diff, customDims) {
    if (diff === "custom" && !customDims) {
      openCustomModal();
      return;
    }
    const payload = { difficulty: diff || (snap ? snap.difficulty : "expert") };
    if (customDims) {
      payload.cols = customDims.cols;
      payload.rows = customDims.rows;
      payload.mines = customDims.mines;
    }
    performAction("/api/new-game", payload, true);
  }

  function toggleThemeQuick() {
    if (!snap) return;
    const nextTheme = effectiveTheme() === "dark" ? "light" : "dark";
    performAction("/api/settings", { theme: nextTheme }, false);
  }

  function toggleSoundQuick() {
    if (!snap) return;
    performAction("/api/settings", { soundEnabled: !snap.settings.soundEnabled }, false);
  }

  async function setZoom(mode, pct) {
    if (!snap) return;
    const clamped = Math.max(50, Math.min(200, Math.round(pct)));
    const next = await apiFetch("/api/settings", { zoomMode: mode, zoomPct: clamped });
    applySnapshot(next, mode === "fit");
  }

  // Canvas Input Handlers
  function canvasCoords(e) {
    const rect = canvas.getBoundingClientRect();
    return {
      mx: e.clientX - rect.left,
      my: e.clientY - rect.top,
    };
  }

  canvas.addEventListener("contextmenu", (e) => {
    e.preventDefault();
  });

  canvas.addEventListener("mousedown", (e) => {
    closeAllMenus();
    if (!snap || snap.status === "paused") return;
    const { mx, my } = canvasCoords(e);
    const cell = hitTestHex(mx, my);

    if (e.button === 0) leftDown = true;
    if (e.button === 1) {
      e.preventDefault();
      middleDown = true;
    }
    if (e.button === 2) rightDown = true;

    // Pan start on drag when zoomed larger than viewport (left or right drag)
    if ((e.button === 0 || e.button === 2) && snap.settings.zoomMode === "custom") {
      panning = true;
      panStartX = e.clientX;
      panStartY = e.clientY;
      panOriginX = panX;
      panOriginY = panY;
    }

    if (middleDown || (leftDown && rightDown)) {
      if (cell) {
        chordActive = true;
        chordAnchor = cell;
        pressingCell = null;
        suppressNextClick = true;
        suppressNextContext = true;
        renderSmiley();
        drawBoard();
      }
      return;
    }

    if (e.button === 0 && cell) {
      pressingCell = cell;
      renderSmiley();
      drawBoard();
    }
  });

  window.addEventListener("mousemove", (e) => {
    if (!snap) return;
    if (panning && (leftDown || rightDown) && !chordActive) {
      const dx = e.clientX - panStartX;
      const dy = e.clientY - panStartY;
      if (Math.hypot(dx, dy) > 6) {
        panX = panOriginX + dx;
        panY = panOriginY + dy;
        suppressNextClick = true;
        suppressNextContext = true;
        pressingCell = null;
        computeLayout();
        drawBoard();
        return;
      }
    }

    if (e.target === canvas) {
      const { mx, my } = canvasCoords(e);
      const cell = hitTestHex(mx, my);
      const changedHover =
        (hoverCell?.col !== cell?.col) || (hoverCell?.row !== cell?.row);
      hoverCell = cell;
      if (chordActive && cell) {
        chordAnchor = cell;
      } else if (leftDown && !rightDown && cell && !suppressNextClick) {
        pressingCell = cell;
      }
      if (changedHover) {
        drawBoard();
      }
    } else if (hoverCell !== null) {
      hoverCell = null;
      drawBoard();
    }
  });

  window.addEventListener("mouseup", (e) => {
    const wasLeft = e.button === 0;
    const wasMiddle = e.button === 1;
    const wasRight = e.button === 2;

    if (wasLeft) leftDown = false;
    if (wasMiddle) middleDown = false;
    if (wasRight) rightDown = false;
    panning = false;

    if (!snap || snap.status === "paused") {
      pressingCell = null;
      chordActive = false;
      chordAnchor = null;
      return;
    }

    if (chordActive && !middleDown && (!leftDown || !rightDown)) {
      const anchor = chordAnchor;
      chordActive = false;
      chordAnchor = null;
      pressingCell = null;
      renderSmiley();
      drawBoard();
      if (anchor && e.target === canvas) {
        performAction("/api/chord", anchor, false);
      }
      return;
    }

    if (wasLeft) {
      const pCell = pressingCell;
      pressingCell = null;
      renderSmiley();
      drawBoard();
      if (suppressNextClick) {
        suppressNextClick = false;
        return;
      }
      if (e.target === canvas && pCell) {
        const { mx, my } = canvasCoords(e);
        const hit = hitTestHex(mx, my);
        if (hit && hit.col === pCell.col && hit.row === pCell.row) {
          const cv = snap.cells[hit.row * snap.cols + hit.col];
          if (cv && cv.state === 1 && cv.adj > 0) {
            performAction("/api/chord", hit, false);
          } else {
            performAction("/api/reveal", hit, false);
          }
        }
      }
    } else if (wasRight) {
      if (suppressNextContext) {
        suppressNextContext = false;
        return;
      }
      if (e.target === canvas) {
        const { mx, my } = canvasCoords(e);
        const hit = hitTestHex(mx, my);
        if (hit) {
          performAction("/api/flag", hit, false);
        }
      }
    }
  });

  canvas.addEventListener("mouseleave", () => {
    if (hoverCell !== null) {
      hoverCell = null;
      drawBoard();
    }
  });

  canvas.addEventListener("wheel", (e) => {
    if (!snap || snap.status === "paused") return;
    e.preventDefault();
    const curPct = snap.settings.zoomMode === "fit"
      ? Math.round((effectiveRadius / 24) * 100)
      : snap.settings.zoomPct;
    const step = e.deltaY < 0 ? 10 : -10;
    setZoom("custom", curPct + step);
  }, { passive: false });

  // Menu Bar & Dropdown Logic
  function closeAllMenus() {
    document.querySelectorAll(".menu-item.open").forEach((m) => m.classList.remove("open"));
  }

  document.querySelectorAll(".menu-item").forEach((item) => {
    const trig = item.querySelector(".menu-trigger");
    trig.addEventListener("click", (e) => {
      e.stopPropagation();
      const wasOpen = item.classList.contains("open");
      closeAllMenus();
      if (!wasOpen) item.classList.add("open");
    });
    trig.addEventListener("mouseenter", () => {
      if (document.querySelector(".menu-item.open")) {
        closeAllMenus();
        item.classList.add("open");
      }
    });
  });

  document.addEventListener("click", (e) => {
    if (!e.target.closest("#menubar")) {
      closeAllMenus();
    }
  });

  // Action bindings
  document.querySelectorAll("[data-diff]").forEach((btn) => {
    btn.addEventListener("click", () => {
      closeAllMenus();
      if (btn.dataset.action === "open-custom") {
        openCustomModal();
      } else {
        startNewGame(btn.dataset.diff);
      }
    });
  });

  document.querySelectorAll("[data-theme-choice]").forEach((btn) => {
    btn.addEventListener("click", () => {
      closeAllMenus();
      performAction("/api/settings", { theme: btn.dataset.themeChoice }, false);
    });
  });

  document.querySelectorAll("[data-action]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const act = btn.dataset.action;
      if (act === "open-custom") return;
      closeAllMenus();
      switch (act) {
        case "new-game":
          startNewGame(snap ? snap.difficulty : "expert");
          break;
        case "restart-board":
          performAction("/api/restart", {}, false);
          break;
        case "toggle-pause":
          if (snap) performAction("/api/pause", { paused: snap.status !== "paused" }, false);
          break;
        case "quit":
          apiFetch("/api/quit", {}).catch(() => {});
          break;
        case "toggle-sound":
          toggleSoundQuick();
          break;
        case "toggle-question":
          if (snap) performAction("/api/settings", { showQuestionMarks: !snap.settings.showQuestionMarks }, false);
          break;
        case "toggle-neighbors":
          if (snap) performAction("/api/settings", { highlightNeighbors: !snap.settings.highlightNeighbors }, false);
          break;
        case "zoom-fit":
          setZoom("fit", 100);
          break;
        case "zoom-in": {
          const cur = snap?.settings.zoomMode === "fit"
            ? Math.round((effectiveRadius / 24) * 100)
            : (snap?.settings.zoomPct || 100);
          setZoom("custom", cur + 15);
          break;
        }
        case "zoom-out": {
          const cur = snap?.settings.zoomMode === "fit"
            ? Math.round((effectiveRadius / 24) * 100)
            : (snap?.settings.zoomPct || 100);
          setZoom("custom", cur - 15);
          break;
        }
        case "open-stats":
          openStatsModal();
          break;
        case "reset-all-stats":
          performAction("/api/stats/reset", { difficulty: "" }, false);
          break;
        case "open-help":
          openModal("modal-help");
          break;
        case "open-about":
          openModal("modal-about");
          break;
      }
    });
  });

  document.getElementById("volume-slider").addEventListener("input", (e) => {
    const vol = Number(e.target.value) / 100;
    window.HexAudio.configure(true, vol);
    apiFetch("/api/settings", { soundVolume: vol, soundEnabled: vol > 0 })
      .then((next) => applySnapshot(next, false))
      .catch(() => {});
  });

  document.getElementById("btn-smiley").addEventListener("click", () => {
    startNewGame(snap ? snap.difficulty : "expert");
  });
  document.getElementById("btn-sound-toggle").addEventListener("click", toggleSoundQuick);
  document.getElementById("btn-theme-toggle").addEventListener("click", toggleThemeQuick);
  document.getElementById("btn-resume").addEventListener("click", () => {
    performAction("/api/pause", { paused: false }, false);
  });
  document.getElementById("btn-banner-new").addEventListener("click", () => {
    startNewGame(snap ? snap.difficulty : "expert");
  });
  document.getElementById("btn-banner-dismiss").addEventListener("click", () => {
    bannerDismissed = true;
    updateUI();
  });
  document.getElementById("status-zoom").addEventListener("click", () => {
    setZoom("fit", 100);
  });

  // Modals
  function openModal(id) {
    document.querySelectorAll(".modal-backdrop").forEach((m) => m.classList.add("hidden"));
    document.getElementById(id).classList.remove("hidden");
  }

  function closeAllModals() {
    document.querySelectorAll(".modal-backdrop").forEach((m) => m.classList.add("hidden"));
  }

  document.querySelectorAll("[data-close-modal]").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.getElementById(btn.dataset.closeModal).classList.add("hidden");
    });
  });

  document.querySelectorAll(".modal-backdrop").forEach((bg) => {
    bg.addEventListener("mousedown", (e) => {
      if (e.target === bg) bg.classList.add("hidden");
    });
  });

  // Custom modal
  const colsInput = document.getElementById("custom-cols");
  const rowsInput = document.getElementById("custom-rows");
  const minesInput = document.getElementById("custom-mines");

  function refreshCustomPreview() {
    const c = Math.max(6, Math.min(40, Number(colsInput.value) || 20));
    const r = Math.max(6, Math.min(30, Number(rowsInput.value) || 16));
    const maxM = Math.max(1, c * r - 8);
    minesInput.max = String(maxM);
    const m = Math.max(1, Math.min(maxM, Number(minesInput.value) || 1));
    document.getElementById("custom-mines-hint").textContent = `(1 – ${maxM})`;
    const pct = ((m / (c * r)) * 100).toFixed(1);
    document.getElementById("custom-density").textContent = `Density: ${pct}% (${c * r} cells)`;
  }

  colsInput.addEventListener("input", refreshCustomPreview);
  rowsInput.addEventListener("input", refreshCustomPreview);
  minesInput.addEventListener("input", refreshCustomPreview);

  function openCustomModal() {
    if (snap) {
      colsInput.value = snap.settings.customCols || 20;
      rowsInput.value = snap.settings.customRows || 16;
      minesInput.value = snap.settings.customMines || 48;
    }
    refreshCustomPreview();
    openModal("modal-custom");
  }

  document.getElementById("btn-custom-start").addEventListener("click", () => {
    const cols = Math.max(6, Math.min(40, Number(colsInput.value) || 20));
    const rows = Math.max(6, Math.min(30, Number(rowsInput.value) || 16));
    const maxM = Math.max(1, cols * rows - 8);
    const mines = Math.max(1, Math.min(maxM, Number(minesInput.value) || 1));
    closeAllModals();
    startNewGame("custom", { cols, rows, mines });
  });

  // Stats modal
  function openStatsModal() {
    if (!snap) return;
    const grid = document.getElementById("stats-grid");
    const groups = [
      { key: "beginner", title: "Beginner (10×9)" },
      { key: "intermediate", title: "Intermediate (16×14)" },
      { key: "expert", title: "Expert (24×20)" },
    ];
    grid.innerHTML = groups.map((g) => {
      const ds = snap.stats[g.key] || {};
      const played = ds.gamesPlayed || 0;
      const won = ds.gamesWon || 0;
      const rate = played > 0 ? Math.round((won / played) * 100) + "%" : "—";
      const best = ds.bestTimeMs > 0 ? formatTimer(ds.bestTimeMs) : "—";
      const topList = (ds.topTimes || []).length > 0
        ? ds.topTimes.map((t, i) => `<li><span>#${i + 1} · ${t.date || ""}</span><strong>${formatTimer(t.timeMs)}</strong></li>`).join("")
        : `<li><span>No wins recorded</span><span>—</span></li>`;

      return `
        <div class="stat-card">
          <h4>${g.title}</h4>
          <div class="stat-kv"><span>Played</span><strong>${played}</strong></div>
          <div class="stat-kv"><span>Won</span><strong>${won} (${rate})</strong></div>
          <div class="stat-kv"><span>Best Time</span><strong>${best}</strong></div>
          <div class="stat-kv"><span>Streak / Best</span><strong>${ds.currentStreak || 0} / ${ds.bestStreak || 0}</strong></div>
          <div class="stat-top-title">Fastest Clears</div>
          <ul class="stat-top-list">${topList}</ul>
        </div>
      `;
    }).join("");
    openModal("modal-stats");
  }

  document.getElementById("btn-stats-reset").addEventListener("click", async () => {
    await performAction("/api/stats/reset", { difficulty: "" }, false);
    openStatsModal();
  });

  // Keyboard shortcuts
  window.addEventListener("keydown", (e) => {
    if (e.target && (e.target.tagName === "INPUT" || e.target.tagName === "TEXTAREA")) {
      if (e.key === "Escape") closeAllModals();
      return;
    }
    if (e.key === "Escape") {
      closeAllMenus();
      closeAllModals();
      return;
    }
    if (e.key === "F1") {
      e.preventDefault();
      openModal("modal-help");
      return;
    }
    if (e.key === "F2" || (e.key.toLowerCase() === "n" && !e.ctrlKey && !e.altKey)) {
      e.preventDefault();
      startNewGame(snap ? snap.difficulty : "expert");
      return;
    }
    if (e.key.toLowerCase() === "r" && !e.ctrlKey && !e.altKey) {
      if (snap && snap.canRestart) {
        performAction("/api/restart", {}, false);
      }
      return;
    }
    if (e.key.toLowerCase() === "p" && !e.ctrlKey && !e.altKey) {
      if (snap && (snap.status === "playing" || snap.status === "paused")) {
        performAction("/api/pause", { paused: snap.status !== "paused" }, false);
      }
      return;
    }
    if (e.key.toLowerCase() === "m" && !e.ctrlKey && !e.altKey) {
      toggleSoundQuick();
      return;
    }
    if (e.key === "+" || e.key === "=") {
      const cur = snap?.settings.zoomMode === "fit"
        ? Math.round((effectiveRadius / 24) * 100)
        : (snap?.settings.zoomPct || 100);
      setZoom("custom", cur + 15);
      return;
    }
    if (e.key === "-") {
      const cur = snap?.settings.zoomMode === "fit"
        ? Math.round((effectiveRadius / 24) * 100)
        : (snap?.settings.zoomPct || 100);
      setZoom("custom", cur - 15);
      return;
    }
    if (e.key === "0") {
      setZoom("fit", 100);
    }
  });

  // ResizeObserver for HiDPI canvas sizing
  function syncCanvasSize() {
    const rect = viewportEl.getBoundingClientRect();
    dpr = window.devicePixelRatio || 1;
    viewW = Math.max(100, Math.floor(rect.width));
    viewH = Math.max(100, Math.floor(rect.height));
    canvas.width = Math.floor(viewW * dpr);
    canvas.height = Math.floor(viewH * dpr);
    canvas.style.width = `${viewW}px`;
    canvas.style.height = `${viewH}px`;
    computeLayout();
    drawBoard();
  }

  new ResizeObserver(syncCanvasSize).observe(viewportEl);

  // Boot
  (async function init() {
    try {
      const initial = await apiFetch("/api/state");
      syncCanvasSize();
      applySnapshot(initial, true);
      timerInterval = setInterval(updateTimerDisplay, 200);
    } catch (err) {
      console.error("Failed to initialize Hexsweep:", err);
    }
  })();
})();
