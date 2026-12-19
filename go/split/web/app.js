(() => {
  "use strict";

  // Polyfill window.api via token-guarded loopback HTTP POST /rpc when not using WebView2 Chromium.Init.
  if (!window.api) {
    const RPC = window._rpc = (window._rpc || { nextSeq: 1 });
    const methods = [
      "getState", "openFileDialog", "loadFile", "cancelLoad", "closeFile",
      "recheckTools", "locateFFmpeg", "updateFFmpeg", "installFFmpeg", "openExternalUrl", "checkFFmpegUpdate",
      "addMarker", "moveMarker", "removeMarker", "clearMarkers",
      "toggleSegment", "setAllSegments", "invertSegments",
      "setMode", "setTheme", "setSkipDropped", "setShowAudio", "setShowVisual", "setTimelineScale",
      "refreshAnalysis", "exportVideo", "cancelExport", "revealInExplorer"
    ];
    window.api = {};
    for (const name of methods) {
      window.api[name] = async function() {
        const seq = RPC.nextSeq++;
        const resp = await fetch("rpc", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            id: seq,
            method: name,
            params: Array.prototype.slice.call(arguments)
          })
        });
        if (!resp.ok) {
          throw new Error((await resp.text()) || `RPC HTTP ${resp.status}`);
        }
        const data = await resp.json();
        if (data && data.error) {
          throw new Error(data.error);
        }
        return data ? data.result : null;
      };
    }
  }

  const $ = (id) => document.getElementById(id);

  const el = {
    emptyView: $("emptyView"),
    dropCard: $("dropCard"),
    globalDropOverlay: $("globalDropOverlay"),
    editorView: $("editorView"),
    fileBadge: $("fileBadge"),
    fileName: $("fileName"),
    fileMeta: $("fileMeta"),
    btnCloseFile: $("btnCloseFile"),
    toolHealth: $("toolHealth"),
    toolUpdateBar: $("toolUpdateBar"),
    toolUpdateText: $("toolUpdateText"),
    btnUpdateFFmpeg: $("btnUpdateFFmpeg"),
    btnCopyUpdateCmd: $("btnCopyUpdateCmd"),
    lnkDownloadFFmpeg: $("lnkDownloadFFmpeg"),
    prereqCard: $("prereqCard"),
    prereqFFmpeg: $("prereqFFmpeg"),
    prereqFFprobe: $("prereqFFprobe"),
    prereqInstallRow: $("prereqInstallRow"),
    btnInstallFFmpeg: $("btnInstallFFmpeg"),
    prereqInstallStatus: $("prereqInstallStatus"),
    prereqInstallPhase: $("prereqInstallPhase"),
    prereqCmdText: $("prereqCmdText"),
    btnCopyWinget: $("btnCopyWinget"),
    btnLocateFFmpeg: $("btnLocateFFmpeg"),
    btnRecheckTools: $("btnRecheckTools"),
    lnkPrereqDownload: $("lnkPrereqDownload"),
    loadingOverlay: $("loadingOverlay"),
    loadBgA: $("loadBgA"),
    loadBgB: $("loadBgB"),
    loadingTitle: $("loadingTitle"),
    loadPctText: $("loadPctText"),
    loadProgressBar: $("loadProgressBar"),
    loadingText: $("loadingText"),
    btnCancelLoad: $("btnCancelLoad"),
    video: $("videoEl"),
    scrubCanvas: $("scrubCanvas"),
    hudOverlay: $("hudOverlay"),
    hudTime: $("hudTime"),
    hudDuration: $("hudDuration"),
    kfBadge: $("kfBadge"),
    remuxBadge: $("remuxBadge"),
    btnOpen: $("btnOpen"),
    btnEmptyBrowse: $("btnEmptyBrowse"),
    btnModeJoin: $("btnModeJoin"),
    btnModeSplit: $("btnModeSplit"),
    btnTheme: $("btnTheme"),
    iconSun: $("iconSun"),
    iconMoon: $("iconMoon"),
    btnExport: $("btnExport"),
    lblExport: $("lblExport"),
    btnPlayPause: $("btnPlayPause"),
    iconPlay: $("iconPlay"),
    iconPause: $("iconPause"),
    btnBack5: $("btnBack5"),
    btnFwd5: $("btnFwd5"),
    btnPrevKF: $("btnPrevKF"),
    btnNextKF: $("btnNextKF"),
    btnAddCut: $("btnAddCut"),
    btnSkipDropped: $("btnSkipDropped"),
    selSpeed: $("selSpeed"),
    btnMute: $("btnMute"),
    volWaveLow: $("volWaveLow"),
    volWaveHigh: $("volWaveHigh"),
    volMuteCross: $("volMuteCross"),
    rngVolume: $("rngVolume"),
    btnToggleAudio: $("btnToggleAudio"),
    btnToggleVisual: $("btnToggleVisual"),
    btnZoomOut: $("btnZoomOut"),
    rngZoom: $("rngZoom"),
    lblZoom: $("lblZoom"),
    btnZoomIn: $("btnZoomIn"),
    btnZoomFit: $("btnZoomFit"),
    btnKeepAll: $("btnKeepAll"),
    btnDropAll: $("btnDropAll"),
    btnInvert: $("btnInvert"),
    btnClearCuts: $("btnClearCuts"),
    verticalSplitter: $("verticalSplitter"),
    editorShelf: $("editorShelf"),
    timelineWrap: $("timelineWrap"),
    timelineCanvas: $("timelineCanvas"),
    overviewWrap: $("overviewWrap"),
    overviewCanvas: $("overviewCanvas"),
    rulerHit: $("rulerHit"),
    segmentsHit: $("segmentsHit"),
    markerLayer: $("markerLayer"),
    hoverTooltip: $("hoverTooltip"),
    segmentPills: $("segmentPills"),
    outputSummary: $("outputSummary"),
    ctxMenu: $("ctxMenu"),
    toast: $("toast"),
    exportModal: $("exportModal"),
    modalTitle: $("modalTitle"),
    btnModalClose: $("btnModalClose"),
    exportProgressArea: $("exportProgressArea"),
    exportProgressBar: $("exportProgressBar"),
    exportPhaseText: $("exportPhaseText"),
    exportPctText: $("exportPctText"),
    exportMetaLeft: $("exportMetaLeft"),
    exportMetaRight: $("exportMetaRight"),
    exportResultArea: $("exportResultArea"),
    btnCancelExport: $("btnCancelExport"),
    btnRevealFolder: $("btnRevealFolder"),
    btnDoneModal: $("btnDoneModal"),
  };

  let state = null;
  let lastLoadedSeq = 0;
  let useRemux = false;
  let remuxTranscode = false;
  let remuxOffset = 0;
  let remuxSubOffset = 0;
  let remuxPinnedSec = null;
  let remuxSeq = 0;
  let ghostSnapSec = null;
  let dragMarker = null; // { idx, previewSec, playheadBefore }
  let scrubbingRuler = false;
  let scrubPreviewSec = null;
  let scrubInFlight = false;
  let pendingScrubReq = null;
  let displayedScrubKey = "";
  let nativeScrubSeeking = false;
  let settleHideTimer = null;
  let seekVersion = 0;
  let timelineScale = 1.0;
  let activeLoadBgSlot = 0;
  let lastBackdropSeq = 0;
  let splitterDragging = false;
  let toastTimer = null;
  let dragCounter = 0;
  let exportStartMs = 0;
  let exportLastProg = null;
  let exportTicker = null;

  // Timeline zoom & pan state
  let zoom = 1;
  let viewStart = 0;

  // Decoded audio & visual histogram buffers
  let wavePeaks = null;
  let waveRMS = null;
  let waveActivity = null; // 0=quiet/ambient, 1=talking/speech, 2=noise/transient
  let visualDeltas = null;
  let visualScenes = null;

  // Snapshot version & offscreen static timeline layer cache + dirty flags
  let ingestedWaveVer = -1;
  let ingestedVisualVer = -1;
  let segVisualVer = 0;
  let waveVisualVer = 0;
  let visualDataVer = 0;
  let kfVisualVer = 0;
  let timelineBgKey = "";
  const timelineBgCanvas = document.createElement("canvas");
  let timelineDirty = true;
  let overviewDirty = true;
  let hudDirty = true;
  let lastDrawnTime = -1;
  let lastHudText = "";
  let lastHudKfOn = null;
  let lastLoadDisplayRounded = -1;
  let lastSegmentsSig = "";

  function markDirty(tl = true, ov = true, hud = true) {
    if (tl) timelineDirty = true;
    if (ov) overviewDirty = true;
    if (hud) hudDirty = true;
  }

  // Smooth 60fps progress animation state
  let loadTargetPct = 0;
  let loadDisplayPct = 0;
  let audioTargetPct = 0;
  let audioDisplayPct = 0;
  let visualTargetPct = 0;
  let visualDisplayPct = 0;
  let keyframesTargetPct = 0;
  let keyframesDisplayPct = 0;

  // Cached DOM nodes for zero-thrashing zoom/pan updates
  let segDomItems = [];    // { el, start, end }
  let markerDomItems = []; // { el, time }

  function fmtTime(sec) {
    if (!Number.isFinite(sec) || sec < 0) sec = 0;
    const totalCs = Math.round(sec * 100);
    const cs = totalCs % 100;
    const totalS = Math.floor(totalCs / 100);
    const s = totalS % 60;
    const totalM = Math.floor(totalS / 60);
    const m = totalM % 60;
    const h = Math.floor(totalM / 60);
    const p2 = (n) => String(n).padStart(2, "0");
    if (h > 0) return `${h}:${p2(m)}:${p2(s)}.${p2(cs)}`;
    return `${p2(m)}:${p2(s)}.${p2(cs)}`;
  }

  function fmtBytes(bytes) {
    if (bytes >= 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
    if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
    if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${bytes} B`;
  }

  function showToast(msg, isError = false) {
    el.toast.textContent = msg;
    el.toast.classList.toggle("error", isError);
    el.toast.classList.remove("hidden");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.toast.classList.add("hidden"), 2600);
  }

  function getTotalDuration() {
    if (state && state.media && state.media.durationSec > 0) {
      return state.media.durationSec;
    }
    return el.video.duration || 0;
  }

  function getCurrentTime() {
    if (scrubPreviewSec !== null) {
      return Math.max(0, Math.min(getTotalDuration(), scrubPreviewSec));
    }
    if (dragMarker && typeof dragMarker.playheadBefore === "number") {
      return dragMarker.playheadBefore;
    }
    if (useRemux) {
      if (remuxPinnedSec !== null) {
        return Math.max(0, Math.min(getTotalDuration(), remuxPinnedSec));
      }
      return Math.min(getTotalDuration(), remuxOffset + (el.video.currentTime || 0));
    }
    return el.video.currentTime || 0;
  }

  function getBaseScalableHeight() {
    const showAudio = !state || state.showAudio !== false;
    const showVisual = !state || state.showVisual !== false;
    return (showAudio ? 52 : 0) + (showVisual ? 52 : 0) + 62;
  }

  function getMaxAllowedTimelineScale() {
    const winH = window.innerHeight || 720;
    const availForTimeline = Math.max(120, winH - 130 - 176);
    const scalable = getBaseScalableHeight();
    if (scalable <= 0) return 3.2;
    return Math.max(0.55, Math.min(3.2, (availForTimeline - 26) / scalable));
  }

  function getTimelineLayout() {
    const showAudio = !state || state.showAudio !== false;
    const showVisual = !state || state.showVisual !== false;
    const scale = Math.max(0.55, Math.min(getMaxAllowedTimelineScale(), timelineScale || 1.0));
    const rulerH = 26;
    const audioH = showAudio ? Math.max(28, Math.round(52 * scale)) : 0;
    const visualH = showVisual ? Math.max(28, Math.round(52 * scale)) : 0;
    const segH = Math.max(40, Math.round(62 * scale));
    const audioBottom = rulerH + audioH;
    const scrubBottom = audioBottom + visualH;
    const totalH = scrubBottom + segH;
    return { rulerH, audioH, visualH, segH, audioBottom, scrubBottom, totalH };
  }

  function applyTimelineLayout() {
    const lay = getTimelineLayout();
    el.timelineWrap.style.height = `${lay.totalH}px`;
    el.rulerHit.style.height = `${lay.scrubBottom}px`;
    el.segmentsHit.style.top = `${lay.scrubBottom}px`;
    el.timelineWrap.style.setProperty("--seg-top", `${lay.scrubBottom + 4}px`);
  }

  function getMaxZoom() {
    const dur = getTotalDuration();
    if (dur <= 0) return 16;
    return Math.max(16, Math.min(240, Math.ceil(dur / 2.5)));
  }

  function getViewSpan() {
    const dur = getTotalDuration();
    if (dur <= 0) return 0;
    return dur / Math.max(1, zoom);
  }

  function clampViewStart(vs) {
    const dur = getTotalDuration();
    const span = getViewSpan();
    const maxStart = Math.max(0, dur - span);
    return Math.max(0, Math.min(maxStart, vs));
  }

  function updateZoomUI() {
    const maxZ = getMaxZoom();
    const ratio = maxZ > 1 ? Math.log(zoom) / Math.log(maxZ) : 0;
    el.rngZoom.value = String(Math.round(Math.max(0, Math.min(1, ratio)) * 1000));
    el.lblZoom.textContent = zoom >= 10 ? `${zoom.toFixed(0)}×` : `${zoom.toFixed(1)}×`;
  }

  function setZoomAt(nextZoom, anchorTime, anchorRatio) {
    const dur = getTotalDuration();
    if (dur <= 0) return;
    const maxZ = getMaxZoom();
    zoom = Math.max(1, Math.min(maxZ, nextZoom));
    if (zoom <= 1.001) {
      zoom = 1;
      viewStart = 0;
    } else {
      const span = dur / zoom;
      const ratio = Number.isFinite(anchorRatio) ? anchorRatio : 0.5;
      const anchor = Number.isFinite(anchorTime) ? anchorTime : getCurrentTime();
      viewStart = clampViewStart(anchor - ratio * span);
    }
    updateZoomUI();
    syncTimelineDOMPositions();
    drawTimeline();
    drawOverview();
  }

  function clearScrubQueue() {
    pendingScrubReq = null;
    scrubInFlight = false;
    nativeScrubSeeking = false;
  }

  function hideScrubCanvas() {
    clearTimeout(settleHideTimer);
    settleHideTimer = null;
    if (el.scrubCanvas) {
      el.scrubCanvas.classList.add("hidden");
      el.scrubCanvas.width = 0;
      el.scrubCanvas.height = 0;
    }
    displayedScrubKey = "";
  }

  function paintToScrubCanvas(drawable, srcW, srcH) {
    const wrap = el.video && el.video.parentElement;
    if (!wrap || !el.scrubCanvas || !srcW || !srcH) return false;
    const w = wrap.clientWidth;
    const h = wrap.clientHeight;
    if (w <= 0 || h <= 0) return false;

    const dpr = window.devicePixelRatio || 1;
    const cw = Math.round(w * dpr);
    const ch = Math.round(h * dpr);
    if (el.scrubCanvas.width !== cw || el.scrubCanvas.height !== ch) {
      el.scrubCanvas.width = cw;
      el.scrubCanvas.height = ch;
    }

    const ctx = el.scrubCanvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = "#000000";
    ctx.fillRect(0, 0, w, h);

    const scale = Math.min(w / srcW, h / srcH);
    const dw = srcW * scale;
    const dh = srcH * scale;
    const dx = (w - dw) * 0.5;
    const dy = (h - dh) * 0.5;
    ctx.drawImage(drawable, dx, dy, dw, dh);
    el.scrubCanvas.classList.remove("hidden");
    return true;
  }

  function freezeCurrentFrameToCanvas() {
    if (!el.scrubCanvas) return false;
    if (!el.scrubCanvas.classList.contains("hidden")) {
      return true;
    }
    if (el.video.readyState >= 2 && el.video.videoWidth > 0 && el.video.videoHeight > 0) {
      return paintToScrubCanvas(el.video, el.video.videoWidth, el.video.videoHeight);
    }
    return false;
  }

  function repaintScrubCanvasIfVisible() {
    if (!el.scrubCanvas || el.scrubCanvas.classList.contains("hidden")) return;
    if (el.video.readyState >= 2 && el.video.videoWidth > 0) {
      paintToScrubCanvas(el.video, el.video.videoWidth, el.video.videoHeight);
    }
  }

  function requestScrubFrame(sec, exact = false) {
    if (!state || !state.media) return;
    const seq = state.loadSeq;
    const dur = getTotalDuration();
    const clamped = Math.max(0, Math.min(dur > 0 ? dur : sec, sec));
    const key = `${seq}:${exact ? "E" : "K"}:${Math.round(clamped * 1000)}`;
    if (key === displayedScrubKey && el.scrubCanvas && !el.scrubCanvas.classList.contains("hidden")) {
      return;
    }
    pendingScrubReq = { sec: clamped, exact, key, seq };
    pumpScrubQueue();
  }

  function fetchServerScrubFrame(req) {
    if (!state || !state.scrubUrl || state.loadSeq !== req.seq) {
      scrubInFlight = false;
      pumpScrubQueue();
      return;
    }
    const img = new Image();
    img.onload = () => {
      if (state && state.loadSeq === req.seq && img.naturalWidth > 0) {
        if (paintToScrubCanvas(img, img.naturalWidth, img.naturalHeight)) {
          displayedScrubKey = req.key;
        }
      }
      scrubInFlight = false;
      pumpScrubQueue();
    };
    img.onerror = () => {
      scrubInFlight = false;
      pumpScrubQueue();
    };
    img.src = `${state.scrubUrl}&t=${req.sec.toFixed(6)}${req.exact ? "&exact=1" : ""}`;
  }

  function pumpScrubQueue() {
    if (scrubInFlight || !pendingScrubReq || !state || !state.media) return;
    const req = pendingScrubReq;
    pendingScrubReq = null;

    if (!useRemux && !req.exact && el.video.readyState >= 1) {
      scrubInFlight = true;
      nativeScrubSeeking = true;
      let finished = false;
      let timer = null;

      const finish = (paint) => {
        if (finished) return;
        finished = true;
        clearTimeout(timer);
        el.video.removeEventListener("seeked", onSeeked);
        nativeScrubSeeking = false;
        if (paint && state && state.loadSeq === req.seq && el.video.readyState >= 2 && el.video.videoWidth > 0) {
          if (paintToScrubCanvas(el.video, el.video.videoWidth, el.video.videoHeight)) {
            displayedScrubKey = req.key;
          }
          scrubInFlight = false;
          pumpScrubQueue();
          return;
        }
        // Fallback to server-side FFmpeg keyframe extraction if browser seek stalled
        if (state && state.loadSeq === req.seq && state.scrubUrl) {
          fetchServerScrubFrame(req);
          return;
        }
        scrubInFlight = false;
        pumpScrubQueue();
      };

      const onSeeked = () => finish(true);
      el.video.addEventListener("seeked", onSeeked, { once: true });
      const seekTimeoutMs = (state.waveformLoading || state.visualLoading) ? 900 : 380;
      timer = setTimeout(() => finish(false), seekTimeoutMs);

      try {
        el.video.currentTime = req.sec;
        if (!el.video.seeking && Math.abs((el.video.currentTime || 0) - req.sec) <= 0.015) {
          finish(true);
        }
      } catch {
        finish(false);
      }
      return;
    }

    scrubInFlight = true;
    fetchServerScrubFrame(req);
  }

  function prevOrAtKeyframe(sec) {
    const kfs = state && state.media ? state.media.keyframes : null;
    if (!kfs || kfs.length === 0) return sec;
    const idx = lowerBoundKF(kfs, sec + 0.005);
    if (idx <= 0) return kfs[0];
    return kfs[idx - 1];
  }

  function seekTo(sec, opts = {}) {
    const dur = getTotalDuration();
    if (dur <= 0) return;
    const clamped = Math.max(0, Math.min(dur, sec));
    const targetPlay = opts.autoPlay !== undefined ? opts.autoPlay : !el.video.paused;

    if (useRemux) {
      startRemuxAt(clamped, targetPlay);
    } else {
      remuxPinnedSec = null;
      const mySeek = ++seekVersion;
      clearTimeout(settleHideTimer);
      settleHideTimer = null;

      const cur = el.video.currentTime || 0;
      const canvasVisible = el.scrubCanvas && !el.scrubCanvas.classList.contains("hidden");
      if (canvasVisible || Math.abs(clamped - cur) > 0.20) {
        freezeCurrentFrameToCanvas();
      }

      const finishNativeSeek = () => {
        if (mySeek !== seekVersion) return;
        el.video.removeEventListener("seeked", finishNativeSeek);
        clearTimeout(settleHideTimer);
        settleHideTimer = null;
        if (!scrubbingRuler && !dragMarker && el.video.readyState >= 2 && el.video.videoWidth > 0) {
          hideScrubCanvas();
        }
        if (targetPlay && el.video.paused) {
          el.video.play().catch(() => {});
        }
        updateHUD();
        drawTimeline();
        drawOverview();
      };

      el.video.addEventListener("seeked", finishNativeSeek, { once: true });
      settleHideTimer = setTimeout(() => {
        if (mySeek === seekVersion && !scrubbingRuler && !dragMarker && el.video.readyState >= 2) {
          finishNativeSeek();
        }
      }, 450);

      el.video.currentTime = clamped;
      if (!el.video.seeking && Math.abs((el.video.currentTime || 0) - clamped) <= 0.02) {
        finishNativeSeek();
      }
    }
    updateHUD();
    drawTimeline();
    drawOverview();
  }

  function applyPlaybackRate() {
    const rate = Math.max(0.1, Math.min(10, parseFloat(el.selSpeed.value) || 1));
    if ("preservesPitch" in el.video) {
      el.video.preservesPitch = rate >= 0.5 && rate <= 2.5;
    }
    try {
      el.video.playbackRate = rate;
    } catch {}
  }

  function startRemuxAt(sec, autoPlay) {
    if (!state || !state.remuxUrl) return;
    const dur = getTotalDuration();
    const clamped = Math.max(0, Math.min(dur > 0 ? dur : sec, sec));
    freezeCurrentFrameToCanvas();
    useRemux = true;
    const kfAligned = !remuxTranscode;
    const startBase = kfAligned ? prevOrAtKeyframe(clamped) : clamped;
    remuxOffset = Math.max(0, startBase);
    remuxSubOffset = Math.max(0, clamped - remuxOffset);
    remuxPinnedSec = autoPlay ? null : clamped;
    el.remuxBadge.classList.remove("hidden");

    const myReq = ++remuxSeq;
    const tc = remuxTranscode ? "&transcode=1" : "&kf=1";
    el.video.src = `${state.remuxUrl}&start=${remuxOffset.toFixed(6)}${tc}`;
    applyPlaybackRate();

    if (!autoPlay) {
      requestScrubFrame(clamped, !kfAligned || remuxSubOffset > 0.04);
    }

    el.video.addEventListener("loadeddata", () => {
      if (myReq !== remuxSeq) return;
      if (remuxSubOffset > 0.03) {
        try {
          el.video.currentTime = remuxSubOffset;
        } catch {}
      }
      if (autoPlay) {
        el.video.play().catch(() => {});
      }
    }, { once: true });

    if (autoPlay) {
      el.video.play().catch(() => {});
    }
  }

  function nearestKeyframe(targetSec, minBound, maxBound) {
    const kfs = state && state.media ? state.media.keyframes : null;
    if (!kfs || kfs.length === 0) return targetSec;

    let lo = 0;
    let hi = kfs.length - 1;
    if (minBound !== undefined) {
      lo = lowerBoundKF(kfs, minBound);
      while (lo < kfs.length && kfs[lo] <= minBound) lo++;
    }
    if (maxBound !== undefined) {
      hi = lowerBoundKF(kfs, maxBound) - 1;
      while (hi >= 0 && kfs[hi] >= maxBound) hi--;
    }
    if (lo > hi) return kfs[0];

    let l = lo;
    let r = hi + 1;
    while (l < r) {
      const mid = (l + r) >> 1;
      if (kfs[mid] < targetSec) l = mid + 1;
      else r = mid;
    }

    let best = kfs[lo];
    let bestDist = Infinity;
    if (l - 1 >= lo) {
      best = kfs[l - 1];
      bestDist = Math.abs(best - targetSec);
    }
    if (l <= hi) {
      const d = Math.abs(kfs[l] - targetSec);
      if (d < bestDist) {
        best = kfs[l];
      }
    }
    return best;
  }

  function lowerBoundKF(kfs, target) {
    let lo = 0;
    let hi = kfs.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (kfs[mid] < target) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  }

  function isNearKeyframe(sec) {
    const kfs = state && state.media ? state.media.keyframes : null;
    if (!kfs || kfs.length === 0) return false;
    let lo = 0, hi = kfs.length - 1;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      if (Math.abs(kfs[mid] - sec) <= 0.025) return true;
      if (kfs[mid] < sec) lo = mid + 1;
      else hi = mid - 1;
    }
    return false;
  }

  function decodeBase64Bytes(b64) {
    if (!b64) return null;
    const bin = atob(b64);
    const arr = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) {
      arr[i] = bin.charCodeAt(i);
    }
    return arr;
  }

  function ingestWaveform(wf) {
    waveVisualVer++;
    markDirty(true, false, false);
    if (!wf || !wf.ready || !wf.hasAudio || !wf.peaksB64) {
      wavePeaks = null;
      waveRMS = null;
      waveActivity = null;
      return;
    }
    wavePeaks = decodeBase64Bytes(wf.peaksB64);
    waveRMS = decodeBase64Bytes(wf.rmsB64);
    waveActivity = decodeBase64Bytes(wf.activityB64);
  }

  function ingestVisual(vd) {
    visualDataVer++;
    markDirty(true, false, false);
    if (!vd || !vd.ready || !vd.deltaB64) {
      visualDeltas = null;
      visualScenes = null;
      return;
    }
    visualDeltas = decodeBase64Bytes(vd.deltaB64);
    visualScenes = decodeBase64Bytes(vd.sceneB64);
  }

  function applyTheme(theme) {
    const isLight = theme === "light";
    const nextAttr = isLight ? "light" : "dark";
    const prevAttr = document.documentElement.getAttribute("data-theme");
    document.documentElement.setAttribute("data-theme", nextAttr);
    el.iconSun.classList.toggle("hidden", !isLight);
    el.iconMoon.classList.toggle("hidden", isLight);
    if (prevAttr !== nextAttr) {
      segVisualVer++;
      markDirty(true, true, false);
    }
    drawTimeline();
    drawOverview();
  }

  function renderLoadOverlay() {
    const loading = !!(state && state.loading);
    el.loadingOverlay.classList.toggle("hidden", !loading);
    if (loading) {
      el.loadingTitle.textContent = `Loading ${state.loadingFile || "video"}…`;
      el.loadingText.textContent = state.loadingPhase || "Reading stream headers…";
      const pct = Math.max(0, Math.min(100, Math.round(loadDisplayPct)));
      el.loadPctText.textContent = `${pct}%`;
      el.loadProgressBar.style.width = `${pct}%`;
    }
  }

  function clearLoadBackdrop() {
    [el.loadBgA, el.loadBgB].forEach((img) => {
      if (!img) return;
      img.onload = null;
      img.classList.remove("visible");
      img.removeAttribute("src");
    });
    activeLoadBgSlot = 0;
  }

  function releaseVideoElement() {
    remuxSeq++;
    seekVersion++;
    useRemux = false;
    remuxTranscode = false;
    remuxOffset = 0;
    remuxSubOffset = 0;
    remuxPinnedSec = null;
    lastLoadedSeq = 0;
    el.remuxBadge.classList.add("hidden");
    el.btnPlayPause.classList.remove("is-playing");
    el.iconPlay.classList.remove("hidden");
    el.iconPause.classList.add("hidden");
    try {
      el.video.pause();
    } catch {}
    if (el.video.getAttribute("src") || el.video.currentSrc) {
      el.video.removeAttribute("src");
      el.video.load();
    }
  }

  function renderState(nextState) {
    if (!nextState) return;
    const prevState = state;
    if (nextState.hasMedia && prevState) {
      if (!nextState.media && prevState.media && nextState.mediaVer === prevState.mediaVer) {
        nextState.media = prevState.media;
      }
      if (!nextState.waveform && prevState.waveform && nextState.waveVer === prevState.waveVer) {
        nextState.waveform = prevState.waveform;
      }
      if (!nextState.visual && prevState.visual && nextState.visualVer === prevState.visualVer) {
        nextState.visual = prevState.visual;
      }
    }
    if (!prevState || prevState.mediaVer !== nextState.mediaVer) {
      kfVisualVer++;
    }
    segVisualVer++;
    state = nextState;

    applyTheme(state.theme);
    if (!splitterDragging && typeof state.timelineScale === "number" && state.timelineScale > 0) {
      timelineScale = state.timelineScale;
    }

    el.btnModeJoin.classList.toggle("active", state.mode === "join");
    el.btnModeSplit.classList.toggle("active", state.mode === "split");
    el.btnSkipDropped.classList.toggle("active", !!state.skipDropped);
    el.btnToggleAudio.classList.toggle("active", state.showAudio !== false);
    el.btnToggleVisual.classList.toggle("active", state.showVisual !== false);

    // Platform-tailored UI strings
    const plat = state.platform || "windows";
    const installCmd = plat === "darwin"
      ? "brew install ffmpeg"
      : (plat === "linux" ? "sudo apt install ffmpeg" : "winget install Gyan.FFmpeg");
    if (el.prereqCmdText) {
      el.prereqCmdText.textContent = (state.ffmpegUpdate && state.ffmpegUpdate.installCmd) || installCmd;
    }
    if (el.btnLocateFFmpeg) el.btnLocateFFmpeg.textContent = plat === "windows" ? "Locate ffmpeg.exe…" : "Locate ffmpeg…";
    if (el.btnRevealFolder) {
      el.btnRevealFolder.textContent = plat === "darwin" ? "Reveal in Finder" : (plat === "linux" ? "Show in Files" : "Show in Explorer");
    }

    // FFmpeg / FFprobe prerequisite status
    const toolsReady = !!(state.tools && state.tools.ready);
    if (toolsReady) {
      renderFFmpegUpdateUI(state.ffmpegUpdate, state.tools);
      el.prereqCard.classList.add("hidden");
    } else if (state.tools) {
      el.toolHealth.textContent = state.tools.error || "FFmpeg not found on PATH";
      el.toolHealth.className = "tool-health err";
      if (el.toolUpdateBar) el.toolUpdateBar.classList.add("hidden");
      el.prereqCard.classList.remove("hidden");
      const hasFF = !!state.tools.ffmpegPath;
      const hasFP = !!state.tools.ffprobePath;
      el.prereqFFmpeg.textContent = `${hasFF ? "✔" : "✖"} ffmpeg`;
      el.prereqFFmpeg.classList.toggle("ok", hasFF);
      el.prereqFFprobe.textContent = `${hasFP ? "✔" : "✖"} ffprobe`;
      el.prereqFFprobe.classList.toggle("ok", hasFP);
      renderFFmpegUpdateUI(state.ffmpegUpdate, state.tools);
    }

    if (state.loadError) {
      showToast(state.loadError, true);
    }

    const hasMedia = !!(state.media && state.media.durationSec > 0);
    el.emptyView.classList.toggle("hidden", hasMedia || state.loading);
    el.editorView.classList.toggle("hidden", !hasMedia && !state.loading);
    if (el.hudOverlay) {
      el.hudOverlay.classList.toggle("hidden", !hasMedia);
    }
    if (el.editorShelf) {
      if (!hasMedia) {
        el.editorShelf.classList.add("collapsed");
        el.editorShelf.classList.remove("shelf-open");
      } else if (el.editorShelf.classList.contains("collapsed")) {
        const reduced = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
        if (reduced) {
          el.editorShelf.classList.remove("collapsed");
          el.editorShelf.classList.add("shelf-open");
        } else {
          requestAnimationFrame(() => {
            requestAnimationFrame(() => {
              if (state && state.media && state.media.durationSec > 0 && el.editorShelf) {
                el.editorShelf.classList.remove("collapsed");
              }
            });
          });
        }
      }
    }

    if (state.loading) {
      dragCounter = 0;
      el.dropCard.classList.remove("drag-over");
      el.globalDropOverlay.classList.add("hidden");
      loadTargetPct = Math.max(loadTargetPct, state.loadingPct || 2);
      if (loadDisplayPct === 0) loadDisplayPct = loadTargetPct;
      if (state.loadSeq !== lastBackdropSeq) {
        lastBackdropSeq = state.loadSeq;
        clearLoadBackdrop();
      }
    } else {
      loadTargetPct = 0;
      loadDisplayPct = 0;
      clearLoadBackdrop();
    }
    renderLoadOverlay();

    if (hasMedia) {
      el.fileBadge.classList.remove("hidden");
      el.fileName.textContent = state.media.fileName;
      const fpsText = state.media.fps > 0 ? `${state.media.fps.toFixed(2)}fps` : "";
      el.fileMeta.textContent = `${state.media.width}×${state.media.height} • ${state.media.videoCodec}${fpsText ? " • " + fpsText : ""} • ${state.media.keyframes.length} KFs`;
      el.hudDuration.textContent = fmtTime(state.media.durationSec);

      if (state.loadSeq !== lastLoadedSeq) {
        lastLoadedSeq = state.loadSeq;
        useRemux = false;
        remuxTranscode = false;
        remuxOffset = 0;
        remuxSubOffset = 0;
        remuxPinnedSec = null;
        remuxSeq++;
        seekVersion++;
        scrubbingRuler = false;
        scrubPreviewSec = null;
        dragMarker = null;
        ghostSnapSec = null;
        clearScrubQueue();
        hideScrubCanvas();
        zoom = 1;
        viewStart = 0;
        wavePeaks = null;
        waveRMS = null;
        waveActivity = null;
        visualDeltas = null;
        visualScenes = null;
        ingestedWaveVer = -1;
        ingestedVisualVer = -1;
        waveVisualVer++;
        visualDataVer++;
        kfVisualVer++;
        audioTargetPct = state.waveformLoading ? 3 : 0;
        audioDisplayPct = audioTargetPct;
        visualTargetPct = state.visualLoading ? 3 : 0;
        visualDisplayPct = visualTargetPct;
        keyframesTargetPct = state.keyframesLoading ? 3 : 0;
        keyframesDisplayPct = keyframesTargetPct;
        el.remuxBadge.classList.add("hidden");
        el.btnPlayPause.classList.remove("is-playing");
        el.video.src = state.videoUrl;
        applyPlaybackRate();
      }

      const nextWaveVer = typeof state.waveVer === "number" ? state.waveVer : 0;
      if (state.waveform && nextWaveVer !== ingestedWaveVer) {
        ingestWaveform(state.waveform);
        ingestedWaveVer = nextWaveVer;
      } else if (!state.waveform && nextWaveVer !== ingestedWaveVer) {
        ingestWaveform(null);
        ingestedWaveVer = nextWaveVer;
      }

      const nextVisualVer = typeof state.visualVer === "number" ? state.visualVer : 0;
      if (state.visual && nextVisualVer !== ingestedVisualVer) {
        ingestVisual(state.visual);
        ingestedVisualVer = nextVisualVer;
      } else if (!state.visual && nextVisualVer !== ingestedVisualVer) {
        ingestVisual(null);
        ingestedVisualVer = nextVisualVer;
      }
      if (!state.keyframesLoading) {
        keyframesTargetPct = 0;
        keyframesDisplayPct = 0;
      }
      updateZoomUI();
    } else {
      el.fileBadge.classList.add("hidden");
      closeCtxMenu();
      scrubPreviewSec = null;
      dragMarker = null;
      ghostSnapSec = null;
      releaseVideoElement();
      clearScrubQueue();
      hideScrubCanvas();
      wavePeaks = null;
      waveRMS = null;
      waveActivity = null;
      visualDeltas = null;
      visualScenes = null;
      ingestedWaveVer = -1;
      ingestedVisualVer = -1;
      timelineBgKey = "";
      timelineBgCanvas.width = 0;
      timelineBgCanvas.height = 0;
      keyframesTargetPct = 0;
      keyframesDisplayPct = 0;
    }

    applyTimelineLayout();
    renderSegments();
    updateExportButton();
    markDirty(true, true, true);
    updateHUD();
    drawTimeline();
    drawOverview();
  }

  function updateExportButton() {
    if (!state || !state.segments || state.segments.length === 0 || state.exporting) {
      el.btnExport.disabled = true;
      el.lblExport.textContent = "Export";
      return;
    }
    const kept = state.segments.filter((s) => s.keep);
    el.btnExport.disabled = kept.length === 0;
    if (kept.length === 0) {
      el.lblExport.textContent = "Nothing Kept";
    } else if (state.mode === "join") {
      el.lblExport.textContent = "Export _edit";
    } else {
      el.lblExport.textContent = `Export ${kept.length} Clip${kept.length > 1 ? "s" : ""}`;
    }
  }

  function syncTimelineDOMPositions() {
    const span = getViewSpan();
    if (span <= 0) return;
    const viewEnd = viewStart + span;

    for (const item of segDomItems) {
      if (item.end <= viewStart || item.start >= viewEnd) {
        item.el.style.display = "none";
        continue;
      }
      const visStart = Math.max(item.start, viewStart);
      const visEnd = Math.min(item.end, viewEnd);
      const leftPct = ((visStart - viewStart) / span) * 100;
      const widthPct = ((visEnd - visStart) / span) * 100;
      item.el.style.display = "";
      item.el.style.left = `${leftPct}%`;
      item.el.style.width = `${widthPct}%`;
    }

    for (let i = 0; i < markerDomItems.length; i++) {
      const m = markerDomItems[i];
      const sec = dragMarker && dragMarker.idx === i ? dragMarker.previewSec : m.time;
      if (sec < viewStart || sec > viewEnd) {
        m.el.style.display = "none";
      } else {
        m.el.style.display = "flex";
        m.el.style.left = `${((sec - viewStart) / span) * 100}%`;
      }
    }
  }

  function renderSegments() {
    if (!state || !state.media || !state.segments) {
      lastSegmentsSig = "";
      el.segmentsHit.innerHTML = "";
      el.markerLayer.innerHTML = "";
      el.segmentPills.innerHTML = "";
      segDomItems = [];
      markerDomItems = [];
      el.outputSummary.textContent = "";
      el.outputSummary.title = "";
      return;
    }

    const total = state.media.durationSec;
    if (total <= 0) return;

    const markersArr = state.markers || [];
    const previewArr = state.outputPreview || [];
    let segParts = "";
    for (let i = 0; i < state.segments.length; i++) {
      const s = state.segments[i];
      segParts += `${s.index}:${s.start.toFixed(4)}:${s.end.toFixed(4)}:${s.keep ? 1 : 0};`;
    }
    const sig = `${state.loadSeq}|${state.mode}|${total.toFixed(3)}|${markersArr.join(",")}|${segParts}|${previewArr.join(",")}`;
    if (sig === lastSegmentsSig) {
      syncTimelineDOMPositions();
      return;
    }
    lastSegmentsSig = sig;

    el.segmentsHit.innerHTML = "";
    el.markerLayer.innerHTML = "";
    const prevPillScroll = el.segmentPills ? el.segmentPills.scrollLeft : 0;
    el.segmentPills.innerHTML = "";
    segDomItems = [];
    markerDomItems = [];

    state.segments.forEach((seg, idx) => {
      const box = document.createElement("div");
      box.className = "seg-hit-box";
      box.title = `#${seg.index} (${fmtTime(seg.start)}–${fmtTime(seg.end)}) • Click to ${seg.keep ? "DROP" : "KEEP"}`;
      box.addEventListener("click", async () => {
        const snap = await window.api.toggleSegment(idx);
        renderState(snap);
      });
      el.segmentsHit.appendChild(box);
      segDomItems.push({ el: box, start: seg.start, end: seg.end });

      const pill = document.createElement("button");
      pill.className = `seg-pill${seg.keep ? "" : " drop"}`;
      pill.title = "Click to toggle Keep/Drop • Double-click to seek to start";
      pill.textContent = `#${String(seg.index).padStart(2, "0")} · ${fmtTime(seg.start)}–${fmtTime(seg.end)} · ${seg.keep ? "KEEP" : "DROP"}`;
      pill.addEventListener("click", async () => {
        const snap = await window.api.toggleSegment(idx);
        renderState(snap);
      });
      pill.addEventListener("dblclick", () => {
        seekTo(seg.start);
      });
      el.segmentPills.appendChild(pill);
    });
    if (prevPillScroll > 0 && el.segmentPills) {
      el.segmentPills.scrollLeft = prevPillScroll;
    }

    (state.markers || []).forEach((mSec, idx) => {
      const handle = document.createElement("div");
      handle.className = "cut-handle";
      const displaySec = dragMarker && dragMarker.idx === idx ? dragMarker.previewSec : mSec;
      handle.title = `Cut @ ${fmtTime(displaySec)} (drag to move, right-click or × to delete)`;

      const knob = document.createElement("div");
      knob.className = "cut-knob";
      handle.appendChild(knob);

      const rmBtn = document.createElement("button");
      rmBtn.className = "cut-remove";
      rmBtn.textContent = "×";
      rmBtn.title = "Remove cut point";
      rmBtn.addEventListener("mousedown", (e) => e.stopPropagation());
      rmBtn.addEventListener("click", async (e) => {
        e.stopPropagation();
        const snap = await window.api.removeMarker(idx);
        renderState(snap);
      });
      handle.appendChild(rmBtn);

      handle.addEventListener("contextmenu", async (e) => {
        e.preventDefault();
        e.stopPropagation();
        const snap = await window.api.removeMarker(idx);
        renderState(snap);
      });

      handle.addEventListener("mousedown", (e) => {
        if (e.button !== 0) return;
        e.stopPropagation();
        startMarkerDrag(idx);
      });

      el.markerLayer.appendChild(handle);
      markerDomItems.push({ el: handle, time: mSec });
    });

    syncTimelineDOMPositions();

    const kept = state.segments.filter((s) => s.keep);
    const keptDur = kept.reduce((acc, s) => acc + s.duration, 0);
    const rawPct = Math.max(0, Math.min(100, (keptDur / total) * 100));
    const pctStr = keptDur > 0 && rawPct < 0.1
      ? "<0.1%"
      : `${rawPct.toFixed(1).replace(/\.0$/, "")}%`;
    const previewNames = state.outputPreview || [];
    if (kept.length === 0) {
      el.outputSummary.textContent = "0% (00:00.00) kept — click a segment to keep it";
      el.outputSummary.title = el.outputSummary.textContent;
    } else if (state.mode === "join") {
      el.outputSummary.textContent = `Keeping ${pctStr} (${fmtTime(keptDur)}) → ${previewNames[0] || "output_edit"}`;
      el.outputSummary.title = `${el.outputSummary.textContent} (${kept.length}/${state.segments.length} segments)`;
    } else {
      const listStr = previewNames.length <= 3 ? previewNames.join(", ") : `${previewNames[0]} … ${previewNames[previewNames.length - 1]}`;
      el.outputSummary.textContent = `Keeping ${pctStr} (${fmtTime(keptDur)}) → ${listStr}`;
      el.outputSummary.title = `${el.outputSummary.textContent} (${kept.length}/${state.segments.length} segments)`;
    }
  }

  function clientXToTime(clientX) {
    const rect = el.timelineWrap.getBoundingClientRect();
    const ratio = Math.max(0, Math.min(1, (clientX - rect.left) / Math.max(1, rect.width)));
    return viewStart + ratio * getViewSpan();
  }

  function startMarkerDrag(markerIdx) {
    const total = getTotalDuration();
    const markers = state.markers || [];
    const minBound = markerIdx > 0 ? markers[markerIdx - 1] + 0.002 : 0.02;
    const maxBound = markerIdx + 1 < markers.length ? markers[markerIdx + 1] - 0.002 : total - 0.02;
    const playheadBefore = getCurrentTime();

    if (!el.video.paused) {
      el.video.pause();
    }
    freezeCurrentFrameToCanvas();
    dragMarker = { idx: markerIdx, previewSec: markers[markerIdx], playheadBefore };
    requestScrubFrame(markers[markerIdx], false);

    const onMove = (ev) => {
      const raw = clientXToTime(ev.clientX);
      const snapped = nearestKeyframe(raw, minBound, maxBound);
      dragMarker.previewSec = snapped;
      ghostSnapSec = snapped;
      requestScrubFrame(snapped, false);
      syncTimelineDOMPositions();
      showHoverTime(ev.clientX, `KF ${fmtTime(snapped)}`);
      drawTimeline();
      drawOverview();
    };

    const onUp = async () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
      const targetSec = dragMarker.previewSec;
      dragMarker = null;
      ghostSnapSec = null;
      clearScrubQueue();
      el.hoverTooltip.classList.add("hidden");
      const res = await window.api.moveMarker(markerIdx, targetSec);
      renderState(res.snapshot);
      seekTo(res.changed ? res.snappedSec : targetSec, { autoPlay: false });
    };

    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  }

  function showHoverTime(clientX, label) {
    const rect = el.timelineWrap.getBoundingClientRect();
    const x = Math.max(36, Math.min(rect.width - 36, clientX - rect.left));
    el.hoverTooltip.style.left = `${x}px`;
    el.hoverTooltip.textContent = label;
    el.hoverTooltip.classList.remove("hidden");
  }

  function isTimeKept(t) {
    const segs = state && state.segments ? state.segments : null;
    if (!segs || segs.length === 0) return true;
    let lo = 0;
    let hi = segs.length - 1;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      const seg = segs[mid];
      if (t < seg.start) {
        hi = mid - 1;
      } else if (t > seg.end) {
        lo = mid + 1;
      } else {
        return seg.keep;
      }
    }
    return true;
  }

  function drawLaneProgressBar(ctx, w, laneTop, laneH, label, pct, c1, c2, isLight) {
    const padX = 14;
    const barW = Math.min(340, Math.max(120, w - padX * 2));
    const barH = 7;
    const barX = padX;
    const barY = laneTop + Math.round(laneH * 0.56);
    const clampedPct = Math.max(2, Math.min(100, pct));

    ctx.fillStyle = isLight ? "#475569" : "#94a3b8";
    ctx.font = "600 11px 'Segoe UI', sans-serif";
    ctx.textBaseline = "middle";
    ctx.fillText(`${label}  ${Math.round(clampedPct)}%`, barX, laneTop + Math.round(laneH * 0.30));

    // Track
    ctx.fillStyle = isLight ? "rgba(15, 23, 42, 0.12)" : "rgba(255, 255, 255, 0.08)";
    ctx.beginPath();
    ctx.roundRect(barX, barY, barW, barH, 4);
    ctx.fill();

    // Gradient Fill
    const fillW = Math.max(8, (clampedPct / 100) * barW);
    const grad = ctx.createLinearGradient(barX, 0, barX + barW, 0);
    grad.addColorStop(0, c1);
    grad.addColorStop(1, c2);
    ctx.fillStyle = grad;
    ctx.beginPath();
    ctx.roundRect(barX, barY, fillW, barH, 4);
    ctx.fill();

    // Animated shimmer sweep
    const phase = ((performance.now() * 0.0012) % 1.4) - 0.2;
    const shimX = barX + phase * fillW;
    if (fillW > 24 && shimX >= barX - 24 && shimX <= barX + fillW) {
      ctx.save();
      ctx.beginPath();
      ctx.roundRect(barX, barY, fillW, barH, 4);
      ctx.clip();
      const sGrad = ctx.createLinearGradient(shimX - 24, 0, shimX + 24, 0);
      sGrad.addColorStop(0, "rgba(255,255,255,0)");
      sGrad.addColorStop(0.5, "rgba(255,255,255,0.45)");
      sGrad.addColorStop(1, "rgba(255,255,255,0)");
      ctx.fillStyle = sGrad;
      ctx.fillRect(shimX - 24, barY, 48, barH);
      ctx.restore();
    }
  }

  const AUDIO_BUCKETS = Array.from({ length: 10 }, () => []);
  const VISUAL_BUCKETS = Array.from({ length: 8 }, () => []);

  function flushColorBuckets(ctx, buckets, palette) {
    for (let i = 0; i < buckets.length; i++) {
      const arr = buckets[i];
      if (arr.length === 0) continue;
      ctx.fillStyle = palette[i];
      ctx.beginPath();
      for (let j = 0; j < arr.length; j += 4) {
        ctx.rect(arr[j], arr[j + 1], arr[j + 2], arr[j + 3]);
      }
      ctx.fill();
      arr.length = 0;
    }
  }

  function drawTimeline() {
    timelineDirty = false;
    const canvas = el.timelineCanvas;
    const wrap = el.timelineWrap;
    if (!canvas || !wrap) return;

    const lay = getTimelineLayout();
    const dpr = window.devicePixelRatio || 1;
    const w = wrap.clientWidth;
    const h = wrap.clientHeight || lay.totalH;
    if (w <= 0 || h <= 0) return;

    const cw = Math.round(w * dpr);
    const ch = Math.round(h * dpr);
    if (canvas.width !== cw || canvas.height !== ch) {
      canvas.width = cw;
      canvas.height = ch;
    }

    const ctx = canvas.getContext("2d");
    const isLight = document.documentElement.getAttribute("data-theme") === "light";
    const { rulerH, audioH, visualH, segH, audioBottom, scrubBottom } = lay;
    const total = getTotalDuration();
    const hasMedia = !!(state && state.media && total > 0);
    const span = hasMedia ? getViewSpan() : 0;
    const hasWaveData = !!(wavePeaks && wavePeaks.length > 0);
    const hasVisualData = !!(visualDeltas && visualDeltas.length > 0);
    const waveLoading = !!(state && state.waveformLoading);
    const visualLoading = !!(state && state.visualLoading);

    const bgKey = `${w}|${h}|${dpr}|${isLight ? 1 : 0}|${hasMedia ? state.loadSeq : 0}|${total.toFixed(3)}|${viewStart.toFixed(6)}|${span.toFixed(6)}|${audioH}|${visualH}|${segH}|${segVisualVer}|${waveVisualVer}|${visualDataVer}|${kfVisualVer}|${waveLoading ? 1 : 0}|${visualLoading ? 1 : 0}|${hasWaveData ? 1 : 0}|${hasVisualData ? 1 : 0}`;

    if (bgKey !== timelineBgKey || timelineBgCanvas.width !== cw || timelineBgCanvas.height !== ch) {
      timelineBgKey = bgKey;
      if (timelineBgCanvas.width !== cw || timelineBgCanvas.height !== ch) {
        timelineBgCanvas.width = cw;
        timelineBgCanvas.height = ch;
      }
      const bctx = timelineBgCanvas.getContext("2d");
      bctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      bctx.clearRect(0, 0, w, h);

      // Zone 1: Ruler background
      bctx.fillStyle = isLight ? "#e2e8f0" : "#151c29";
      bctx.fillRect(0, 0, w, rulerH);

      // Zone 2: Audio Histogram lane background
      if (audioH > 0) {
        bctx.fillStyle = isLight ? "#eef2f6" : "#0e141f";
        bctx.fillRect(0, rulerH, w, audioH);
      }

      // Zone 3: Visual Delta lane background
      if (visualH > 0) {
        bctx.fillStyle = isLight ? "#e8edf5" : "#101624";
        bctx.fillRect(0, audioBottom, w, visualH);
      }

      bctx.strokeStyle = isLight ? "rgba(15,23,42,0.12)" : "rgba(255,255,255,0.08)";
      bctx.beginPath();
      bctx.moveTo(0, rulerH);
      bctx.lineTo(w, rulerH);
      if (audioH > 0 && visualH > 0) {
        bctx.moveTo(0, audioBottom);
        bctx.lineTo(w, audioBottom);
      }
      bctx.moveTo(0, scrubBottom);
      bctx.lineTo(w, scrubBottom);
      bctx.stroke();

      if (hasMedia && span > 0) {
        const viewEnd = viewStart + span;
        const timeToX = (t) => ((t - viewStart) / span) * w;

        // Fine zoom-aware ruler ticks
        const stepOptions = [0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 1800];
        const targetTicks = Math.max(4, Math.floor(w / 92));
        let tickStep = stepOptions[stepOptions.length - 1];
        for (const s of stepOptions) {
          if (span / s <= targetTicks) {
            tickStep = s;
            break;
          }
        }

        const firstTick = Math.floor(viewStart / tickStep) * tickStep;
        bctx.fillStyle = isLight ? "#475569" : "#94a3b8";
        bctx.font = "600 10.5px 'Segoe UI', sans-serif";
        bctx.textBaseline = "middle";
        for (let t = firstTick; t <= viewEnd + tickStep * 0.001; t += tickStep) {
          if (t < viewStart - tickStep * 0.25) continue;
          const x = timeToX(t);
          if (x < -2 || x > w + 2) continue;
          bctx.strokeStyle = isLight ? "rgba(15,23,42,0.18)" : "rgba(255,255,255,0.14)";
          bctx.beginPath();
          bctx.moveTo(x, rulerH - 7);
          bctx.lineTo(x, rulerH);
          bctx.stroke();
          if (x >= 0 && x < w - 38) {
            const lbl = tickStep < 1 ? fmtTime(t) : fmtTime(t).replace(/\.00$/, "");
            bctx.fillText(lbl, x + 4, 13);
          }
        }

        const segs = state.segments || [];

        const forEachBarSlot = (bins, cb) => {
          const pxPerBin = (w * (total / span)) / bins;
          if (pxPerBin > 3.2) {
            const bStart = Math.max(0, Math.floor((viewStart / total) * bins));
            const bEnd = Math.min(bins - 1, Math.ceil((viewEnd / total) * bins));
            for (let b = bStart; b <= bEnd; b++) {
              const t0 = (b / bins) * total;
              const t1 = ((b + 1) / bins) * total;
              const x0 = timeToX(t0);
              const x1 = timeToX(t1);
              if (x1 <= 0 || x0 >= w) continue;
              const rawW = x1 - x0;
              const gap = Math.min(2, Math.max(1, rawW * 0.14));
              const drawX = Math.max(0, x0);
              const drawW = Math.max(2, Math.min(w - drawX, rawW - gap));
              cb(drawX, drawW, b, b, 0.5 * (t0 + t1));
            }
            return;
          }
          const colStep = 3;
          const barW = 2;
          for (let x = 0; x < w; x += colStep) {
            const t0 = viewStart + (x / w) * span;
            const t1 = viewStart + ((x + colStep) / w) * span;
            let b0 = Math.floor((t0 / total) * bins);
            let b1 = Math.floor((t1 / total) * bins);
            if (b0 < 0) b0 = 0;
            if (b1 >= bins) b1 = bins - 1;
            if (b1 < b0) b1 = b0;
            cb(x, barW, b0, b1, 0.5 * (t0 + t1));
          }
        };

        // Audio Sound-Level + Talking/Noise Histogram (color-batched path rendering)
        if (audioH > 0) {
          if (hasWaveData) {
            const bins = wavePeaks.length;
            const maxBarH = audioH - 12;
            let segCursor = 0;
            for (let i = 0; i < AUDIO_BUCKETS.length; i++) AUDIO_BUCKETS[i].length = 0;
            const audioPalette = isLight
              ? [
                  "rgba(2, 132, 199, 0.16)",
                  "rgba(220, 38, 38, 0.10)",
                  "rgba(220, 38, 38, 0.22)",
                  "rgba(185, 28, 28, 0.45)",
                  "rgba(217, 119, 6, 0.44)",
                  "#d97706",
                  "rgba(219, 39, 119, 0.40)",
                  "#db2777",
                  "rgba(14, 165, 233, 0.36)",
                  "#0284c7",
                ]
              : [
                  "rgba(56, 189, 248, 0.14)",
                  "rgba(239, 68, 68, 0.10)",
                  "rgba(248, 113, 113, 0.24)",
                  "rgba(248, 113, 113, 0.45)",
                  "rgba(245, 158, 11, 0.45)",
                  "#fbbf24",
                  "rgba(236, 72, 153, 0.42)",
                  "#f472b6",
                  "rgba(56, 189, 248, 0.34)",
                  "#22d3ee",
                ];

            forEachBarSlot(bins, (x, barW, b0, b1, tMid) => {
              let peakMax = 0;
              let rmsSum = 0;
              let hasTalking = false;
              let hasNoise = false;
              for (let b = b0; b <= b1; b++) {
                if (wavePeaks[b] > peakMax) peakMax = wavePeaks[b];
                if (waveRMS) rmsSum += waveRMS[b];
                if (waveActivity) {
                  if (waveActivity[b] === 1) hasTalking = true;
                  else if (waveActivity[b] === 2) hasNoise = true;
                }
              }
              const rmsAvg = waveRMS ? rmsSum / (b1 - b0 + 1) : 0;
              const act = hasTalking ? 1 : (hasNoise ? 2 : 0);

              while (segCursor < segs.length && segs[segCursor].end < tMid) {
                segCursor++;
              }
              const kept = segCursor < segs.length ? segs[segCursor].keep : isTimeKept(tMid);

              if (peakMax <= 1) {
                const qb = AUDIO_BUCKETS[kept ? 0 : 1];
                qb.push(x, audioBottom - 2, barW, 2);
                return;
              }

              const pH = Math.max(2, (peakMax / 255) * maxBarH);
              const rH = Math.max(1, (rmsAvg / 255) * maxBarH);

              let pIdx;
              let rIdx;
              if (!kept) {
                pIdx = 2;
                rIdx = 3;
              } else if (act === 1) {
                pIdx = 4;
                rIdx = 5;
              } else if (act === 2) {
                pIdx = 6;
                rIdx = 7;
              } else {
                pIdx = 8;
                rIdx = 9;
              }

              AUDIO_BUCKETS[pIdx].push(x, audioBottom - pH, barW, pH);
              if (rH > 1) {
                AUDIO_BUCKETS[rIdx].push(x, audioBottom - rH, barW, rH);
              }
            });

            flushColorBuckets(bctx, AUDIO_BUCKETS, audioPalette);

            // Micro-legend in top-left of SOUND lane
            bctx.font = "700 9.5px 'Segoe UI', sans-serif";
            bctx.textBaseline = "middle";
            const ly = rulerH + 9;
            bctx.fillStyle = isLight ? "rgba(15,23,42,0.52)" : "rgba(148,163,184,0.68)";
            bctx.fillText("SOUND", 7, ly);
            if (waveActivity) {
              bctx.fillStyle = isLight ? "#d97706" : "#fbbf24";
              bctx.beginPath();
              bctx.arc(54, ly, 3, 0, Math.PI * 2);
              bctx.fill();
              bctx.fillStyle = isLight ? "rgba(15,23,42,0.58)" : "rgba(226,232,240,0.72)";
              bctx.font = "600 9.5px 'Segoe UI', sans-serif";
              bctx.fillText("Talking", 60, ly);

              bctx.fillStyle = isLight ? "#db2777" : "#f472b6";
              bctx.beginPath();
              bctx.arc(104, ly, 3, 0, Math.PI * 2);
              bctx.fill();
              bctx.fillStyle = isLight ? "rgba(15,23,42,0.58)" : "rgba(226,232,240,0.72)";
              bctx.fillText("Noise", 110, ly);
            }
          } else if (!waveLoading) {
            bctx.fillStyle = "#64748b";
            bctx.font = "600 11px 'Segoe UI', sans-serif";
            bctx.fillText(state.media.hasAudio ? "SOUND" : "No audio track", 10, rulerH + audioH / 2);
          }
        }

        // Visual Frame-Delta & Scene-Cut Histogram (color-batched path rendering)
        if (visualH > 0) {
          if (hasVisualData) {
            const bins = visualDeltas.length;
            const maxBarH = visualH - 12;
            let segCursor = 0;
            for (let i = 0; i < VISUAL_BUCKETS.length; i++) VISUAL_BUCKETS[i].length = 0;
            const visualPalette = isLight
              ? [
                  "rgba(109, 40, 217, 0.16)",
                  "rgba(220, 38, 38, 0.10)",
                  "#d97706",
                  "rgba(245, 158, 11, 0.45)",
                  "rgba(109, 40, 217, 0.45)",
                  "rgba(220, 38, 38, 0.22)",
                  "#7c3aed",
                  "rgba(185, 28, 28, 0.42)",
                ]
              : [
                  "rgba(139, 92, 246, 0.16)",
                  "rgba(239, 68, 68, 0.10)",
                  "#f59e0b",
                  "rgba(245, 158, 11, 0.45)",
                  "rgba(139, 92, 246, 0.50)",
                  "rgba(248, 113, 113, 0.24)",
                  "#a78bfa",
                  "rgba(248, 113, 113, 0.42)",
                ];

            forEachBarSlot(bins, (x, barW, b0, b1, tMid) => {
              let deltaMax = 0;
              let sceneMax = 0;
              for (let b = b0; b <= b1; b++) {
                if (visualDeltas[b] > deltaMax) deltaMax = visualDeltas[b];
                if (visualScenes && visualScenes[b] > sceneMax) sceneMax = visualScenes[b];
              }

              while (segCursor < segs.length && segs[segCursor].end < tMid) {
                segCursor++;
              }
              const kept = segCursor < segs.length ? segs[segCursor].keep : isTimeKept(tMid);

              if (deltaMax <= 1 && sceneMax <= 1) {
                VISUAL_BUCKETS[kept ? 0 : 1].push(x, scrubBottom - 2, barW, 2);
                return;
              }

              const dH = Math.max(2, (deltaMax / 255) * maxBarH);
              const isSceneCut = sceneMax >= 155;

              if (isSceneCut) {
                const sH = Math.max(dH, (sceneMax / 255) * maxBarH);
                VISUAL_BUCKETS[kept ? 2 : 3].push(x, scrubBottom - sH, barW, sH);
              } else {
                VISUAL_BUCKETS[kept ? 4 : 5].push(x, scrubBottom - dH, barW, dH);
                if (dH > 4) {
                  VISUAL_BUCKETS[kept ? 6 : 7].push(x, scrubBottom - dH, barW, Math.max(2, dH * 0.35));
                }
              }
            });

            flushColorBuckets(bctx, VISUAL_BUCKETS, visualPalette);

            bctx.fillStyle = isLight ? "rgba(15,23,42,0.48)" : "rgba(148,163,184,0.68)";
            bctx.font = "700 9.5px 'Segoe UI', sans-serif";
            bctx.fillText("VISUAL Δ", 7, audioBottom + 9);
          } else if (!visualLoading) {
            bctx.fillStyle = "#64748b";
            bctx.font = "600 11px 'Segoe UI', sans-serif";
            bctx.fillText("VISUAL Δ", 10, audioBottom + visualH / 2);
          }
        }

        // Segments lane
        for (const seg of segs) {
          if (seg.end <= viewStart || seg.start >= viewEnd) continue;
          const x1 = Math.max(0, timeToX(seg.start));
          const x2 = Math.min(w, timeToX(seg.end));
          const sw = Math.max(1, x2 - x1);

          if (seg.keep) {
            bctx.fillStyle = isLight ? "rgba(16, 185, 129, 0.24)" : "rgba(16, 185, 129, 0.28)";
            bctx.fillRect(x1, scrubBottom, sw, segH);
            bctx.fillStyle = "#10b981";
            bctx.fillRect(x1, scrubBottom, sw, 3);
          } else {
            bctx.fillStyle = isLight ? "rgba(220, 38, 38, 0.12)" : "rgba(239, 68, 68, 0.14)";
            bctx.fillRect(x1, scrubBottom, sw, segH);
            bctx.fillStyle = "rgba(239, 68, 68, 0.55)";
            bctx.fillRect(x1, scrubBottom, sw, 2);
          }

          if (sw > 58) {
            bctx.fillStyle = seg.keep
              ? (isLight ? "#065f46" : "#a7f3d0")
              : (isLight ? "#991b1b" : "#fca5a5");
            bctx.font = "700 11px 'Segoe UI', sans-serif";
            bctx.fillText(`#${seg.index} ${seg.keep ? "KEEP" : "DROP"}`, x1 + 8, scrubBottom + segH / 2 - 6);
            if (sw > 92) {
              bctx.font = "500 10.5px 'Cascadia Mono', monospace";
              bctx.fillText(fmtTime(seg.duration), x1 + 8, scrubBottom + segH / 2 + 10);
            }
          }
        }

        // Keyframe ticks + diamond nodes when zoomed in
        const kfs = state.media.keyframes || [];
        if (kfs.length > 0) {
          const i0 = lowerBoundKF(kfs, viewStart);
          let i1 = lowerBoundKF(kfs, viewEnd);
          if (i1 >= kfs.length) i1 = kfs.length - 1;
          const visibleCount = Math.max(1, i1 - i0 + 1);
          const avgSpacing = w / visibleCount;
          const showDiamonds = avgSpacing >= 12;
          const stride = Math.max(1, Math.floor(visibleCount / Math.max(1, w / 3)));

          bctx.fillStyle = isLight ? "rgba(2, 132, 199, 0.68)" : "rgba(56, 189, 248, 0.65)";
          for (let i = i0; i <= i1; i += stride) {
            const kx = timeToX(kfs[i]);
            if (kx < -2 || kx > w + 2) continue;
            if (showDiamonds) {
              const cy = h - 7;
              bctx.beginPath();
              bctx.moveTo(kx, cy - 3.5);
              bctx.lineTo(kx + 3.5, cy);
              bctx.lineTo(kx, cy + 3.5);
              bctx.lineTo(kx - 3.5, cy);
              bctx.closePath();
              bctx.fill();
            } else {
              bctx.fillRect(kx, h - 6, 1.5, 6);
            }
          }
        }
      }
    }

    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.drawImage(timelineBgCanvas, 0, 0, w, h);

    if (!hasMedia || span <= 0) return;

    const viewEnd = viewStart + span;
    const timeToX = (t) => ((t - viewStart) / span) * w;

    if (audioH > 0 && !hasWaveData && waveLoading) {
      drawLaneProgressBar(ctx, w, rulerH, audioH, "Analyzing audio & voice…", audioDisplayPct, "#06b6d4", "#22d3ee", isLight);
    }
    if (visualH > 0 && !hasVisualData && visualLoading) {
      drawLaneProgressBar(ctx, w, audioBottom, visualH, "Analyzing visual frame deltas…", visualDisplayPct, "#8b5cf6", "#f59e0b", isLight);
    }

    if (state.keyframesLoading) {
      const pct = Math.max(2, Math.min(100, keyframesDisplayPct || 4));
      ctx.fillStyle = isLight ? "rgba(15, 23, 42, 0.14)" : "rgba(7, 10, 16, 0.58)";
      ctx.fillRect(0, h - 7, w, 7);
      ctx.fillStyle = "#38bdf8";
      ctx.fillRect(0, h - 3, (pct / 100) * w, 3);
      ctx.font = "700 9.5px 'Segoe UI', sans-serif";
      ctx.textBaseline = "bottom";
      ctx.fillStyle = isLight ? "#0284c7" : "#7dd3fc";
      ctx.fillText(`Refreshing keyframes… ${Math.round(pct)}%`, 8, h - 7);
    }

    // Cut lines across all active lanes
    (state.markers || []).forEach((mSec, idx) => {
      const sec = dragMarker && dragMarker.idx === idx ? dragMarker.previewSec : mSec;
      if (sec < viewStart || sec > viewEnd) return;
      const mx = timeToX(sec);
      ctx.strokeStyle = "#f59e0b";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(mx, rulerH);
      ctx.lineTo(mx, h);
      ctx.stroke();
    });

    // Ghost snap line during marker drag
    if (ghostSnapSec !== null && ghostSnapSec >= viewStart && ghostSnapSec <= viewEnd) {
      const gx = timeToX(ghostSnapSec);
      ctx.strokeStyle = "#38bdf8";
      ctx.lineWidth = 1.5;
      ctx.setLineDash([4, 3]);
      ctx.beginPath();
      ctx.moveTo(gx, 0);
      ctx.lineTo(gx, h);
      ctx.stroke();
      ctx.setLineDash([]);
    }

    // Playhead needle
    const cur = getCurrentTime();
    if (cur >= viewStart && cur <= viewEnd) {
      const px = Math.max(0, Math.min(w, timeToX(cur)));
      ctx.strokeStyle = isLight ? "#0f172a" : "#ffffff";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(px, 0);
      ctx.lineTo(px, h);
      ctx.stroke();

      ctx.fillStyle = "#38bdf8";
      ctx.beginPath();
      ctx.moveTo(px - 5, 0);
      ctx.lineTo(px + 5, 0);
      ctx.lineTo(px, 7);
      ctx.closePath();
      ctx.fill();
    }
  }

  function drawOverview() {
    overviewDirty = false;
    const canvas = el.overviewCanvas;
    const wrap = el.overviewWrap;
    if (!canvas || !wrap) return;

    const dpr = window.devicePixelRatio || 1;
    const w = wrap.clientWidth;
    const h = wrap.clientHeight;
    if (w <= 0 || h <= 0) return;

    if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(h * dpr)) {
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(h * dpr);
    }

    const ctx = canvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    const total = getTotalDuration();
    if (!state || !state.media || total <= 0) return;
    const isLight = document.documentElement.getAttribute("data-theme") === "light";

    for (const seg of state.segments || []) {
      const x1 = (seg.start / total) * w;
      const x2 = (seg.end / total) * w;
      ctx.fillStyle = seg.keep
        ? "rgba(16, 185, 129, 0.35)"
        : (isLight ? "rgba(220, 38, 38, 0.18)" : "rgba(239, 68, 68, 0.22)");
      ctx.fillRect(x1, 0, Math.max(1, x2 - x1), h);
    }

    ctx.fillStyle = "#f59e0b";
    for (const mSec of state.markers || []) {
      const mx = (mSec / total) * w;
      ctx.fillRect(mx - 1, 0, 2, h);
    }

    const cur = getCurrentTime();
    const px = (cur / total) * w;
    ctx.fillStyle = isLight ? "#0f172a" : "#ffffff";
    ctx.fillRect(px - 0.75, 0, 1.5, h);

    const span = getViewSpan();
    const vx1 = (viewStart / total) * w;
    const vw = Math.max(10, (span / total) * w);
    ctx.fillStyle = isLight ? "rgba(2, 132, 199, 0.16)" : "rgba(56, 189, 248, 0.20)";
    ctx.fillRect(vx1, 0, vw, h);
    ctx.strokeStyle = "#38bdf8";
    ctx.lineWidth = 1.5;
    ctx.strokeRect(vx1 + 0.75, 0.75, Math.max(4, vw - 1.5), h - 1.5);
  }

  function updateHUD() {
    hudDirty = false;
    const cur = getCurrentTime();
    const txt = fmtTime(cur);
    if (txt !== lastHudText) {
      lastHudText = txt;
      el.hudTime.textContent = txt;
    }
    const kfOn = isNearKeyframe(cur);
    if (kfOn !== lastHudKfOn) {
      lastHudKfOn = kfOn;
      el.kfBadge.classList.toggle("on", kfOn);
    }
  }

  function enforceSkipDropped() {
    if (!state || !state.skipDropped || !state.segments || el.video.paused) return;
    const cur = getCurrentTime();
    const segs = state.segments;
    for (let i = 0; i < segs.length; i++) {
      const seg = segs[i];
      if (cur >= seg.start && cur < seg.end - 0.03 && !seg.keep) {
        let nextKept = null;
        for (let j = i + 1; j < segs.length; j++) {
          if (segs[j].keep) {
            nextKept = segs[j];
            break;
          }
        }
        if (nextKept) {
          seekTo(nextKept.start);
        } else {
          el.video.pause();
        }
        break;
      }
    }
  }

  function animLoop() {
    if (state && state.loading) {
      if (Math.abs(loadTargetPct - loadDisplayPct) > 0.05) {
        loadDisplayPct += (loadTargetPct - loadDisplayPct) * 0.22;
        if (Math.abs(loadTargetPct - loadDisplayPct) <= 0.05) {
          loadDisplayPct = loadTargetPct;
        }
        const rounded = Math.round(loadDisplayPct);
        if (rounded !== lastLoadDisplayRounded) {
          lastLoadDisplayRounded = rounded;
          renderLoadOverlay();
        }
      }
    } else {
      lastLoadDisplayRounded = -1;
    }

    if (state && state.media) {
      const isPlaying = !el.video.paused;
      if (isPlaying) {
        enforceSkipDropped();
      }

      if (state.waveformLoading) {
        audioDisplayPct += (Math.max(audioTargetPct, 4) - audioDisplayPct) * 0.20;
        timelineDirty = true;
      }
      if (state.visualLoading) {
        visualDisplayPct += (Math.max(visualTargetPct, 4) - visualDisplayPct) * 0.20;
        timelineDirty = true;
      }
      if (state.keyframesLoading) {
        keyframesDisplayPct += (Math.max(keyframesTargetPct, 4) - keyframesDisplayPct) * 0.20;
        timelineDirty = true;
      }

      const cur = getCurrentTime();
      if (isPlaying || scrubbingRuler || dragMarker || Math.abs(cur - lastDrawnTime) > 0.0005) {
        timelineDirty = true;
        overviewDirty = true;
        hudDirty = true;
      }

      if (isPlaying && !scrubbingRuler && !dragMarker && zoom > 1.001) {
        const span = getViewSpan();
        const viewEnd = viewStart + span;
        if (cur >= viewStart && cur <= viewEnd && (cur - viewStart) > 0.92 * span) {
          viewStart = clampViewStart(cur - 0.15 * span);
          syncTimelineDOMPositions();
          timelineDirty = true;
          overviewDirty = true;
        }
      }

      if (hudDirty) {
        updateHUD();
      }
      if (timelineDirty) {
        drawTimeline();
      }
      if (overviewDirty) {
        drawOverview();
      }
      lastDrawnTime = cur;
    }
    requestAnimationFrame(animLoop);
  }

  function pulseButton(btn) {
    if (!btn || btn.disabled) return;
    btn.classList.remove("is-pulsing");
    void btn.offsetWidth;
    btn.classList.add("is-pulsing");
  }

  document.addEventListener("pointermove", (e) => {
    const target = e.target && e.target.closest ? e.target.closest(".btn, .btn-lane, .btn-mini, .mode-btn") : null;
    if (!target) return;
    const rect = target.getBoundingClientRect();
    target.style.setProperty("--mx", `${(e.clientX - rect.left).toFixed(1)}px`);
    target.style.setProperty("--my", `${(e.clientY - rect.top).toFixed(1)}px`);
  }, { passive: true });

  document.addEventListener("click", (e) => {
    const target = e.target && e.target.closest ? e.target.closest(".btn, .btn-lane, .btn-mini, .mode-btn") : null;
    if (target) {
      pulseButton(target);
    }
  });

  document.addEventListener("animationend", (e) => {
    if (e.animationName === "btnPulseRing" && e.target) {
      e.target.classList.remove("is-pulsing");
    }
  });

  function closeCtxMenu() {
    if (el.ctxMenu) {
      el.ctxMenu.classList.add("hidden");
      el.ctxMenu.innerHTML = "";
    }
  }

  async function triggerAnalysisRefresh(target) {
    closeCtxMenu();
    if (!state || !state.media || !window.api || !window.api.refreshAnalysis) return;

    if (target === "keyframes" || target === "all") {
      keyframesTargetPct = 3;
      keyframesDisplayPct = 3;
    }
    if ((target === "audio" || target === "all") && state.media.hasAudio) {
      wavePeaks = null;
      waveRMS = null;
      waveActivity = null;
      audioTargetPct = 3;
      audioDisplayPct = 3;
    }
    if (target === "visual" || target === "all") {
      visualDeltas = null;
      visualScenes = null;
      visualTargetPct = 3;
      visualDisplayPct = 3;
    }

    const labels = {
      keyframes: "Refreshing keyframe index…",
      audio: "Refreshing audio histogram…",
      visual: "Refreshing visual delta histogram…",
      all: "Refreshing keyframes, audio & visual analysis…",
    };
    showToast(labels[target] || "Refreshing analysis…");
    const snap = await window.api.refreshAnalysis(target);
    renderState(snap);
  }

  function makeCtxIconSVG(kind) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("width", "14");
    svg.setAttribute("height", "14");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "2");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    if (kind === "all") {
      svg.innerHTML = `<polyline points="23 4 23 10 17 10"></polyline><polyline points="1 20 1 14 7 14"></polyline><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"></path>`;
    } else if (kind === "audio") {
      svg.innerHTML = `<line x1="4" y1="10" x2="4" y2="14"></line><line x1="8" y1="6" x2="8" y2="18"></line><line x1="12" y1="3" x2="12" y2="21"></line><line x1="16" y1="7" x2="16" y2="17"></line><line x1="20" y1="10" x2="20" y2="14"></line>`;
    } else if (kind === "visual") {
      svg.innerHTML = `<polyline points="2 16 7 11 11 14 16 6 22 12"></polyline>`;
    } else {
      svg.innerHTML = `<polygon points="12 3 21 12 12 21 3 12"></polygon>`;
    }
    return svg;
  }

  function openRefreshContextMenu(clientX, clientY, zone) {
    if (!state || !state.media || !el.ctxMenu) return;

    const menu = el.ctxMenu;
    menu.innerHTML = "";

    const headerLabels = {
      keyframes: "Keyframe Index",
      audio: "Audio Histogram",
      visual: "Visual Δ Histogram",
    };
    const hdr = document.createElement("div");
    hdr.className = "ctx-header";
    hdr.textContent = headerLabels[zone] || "Timeline Analysis";
    menu.appendChild(hdr);

    const kfsCount = (state.media.keyframes || []).length;
    const hasAudio = !!state.media.hasAudio;
    const items = [
      {
        kind: "keyframes",
        label: state.keyframesLoading ? "Restart Keyframe Refresh" : "Refresh Keyframes",
        badge: state.keyframesLoading ? "Running" : `${kfsCount} KFs`,
        disabled: false,
      },
      {
        kind: "audio",
        label: state.waveformLoading ? "Restart Audio Histogram" : "Refresh Audio Histogram",
        badge: !hasAudio ? "No Audio" : (state.waveformLoading ? "Running" : "Recalculate"),
        disabled: !hasAudio,
      },
      {
        kind: "visual",
        label: state.visualLoading ? "Restart Visual Δ Histogram" : "Refresh Visual Δ Histogram",
        badge: state.visualLoading ? "Running" : "Recalculate",
        disabled: false,
      },
      { sep: true },
      {
        kind: "all",
        label: "Refresh All Analysis",
        badge: "KF + Audio + Visual",
        disabled: false,
      },
    ];

    for (const item of items) {
      if (item.sep) {
        const sep = document.createElement("div");
        sep.className = "ctx-sep";
        menu.appendChild(sep);
        continue;
      }
      const btn = document.createElement("button");
      btn.className = `ctx-item${item.kind === zone ? " is-primary" : ""}`;
      btn.setAttribute("role", "menuitem");
      btn.disabled = !!item.disabled;

      const left = document.createElement("span");
      left.className = "ctx-item-left";
      left.appendChild(makeCtxIconSVG(item.kind));
      const lbl = document.createElement("span");
      lbl.textContent = item.label;
      left.appendChild(lbl);

      const badge = document.createElement("span");
      badge.className = "ctx-item-badge";
      badge.textContent = item.badge;

      btn.appendChild(left);
      btn.appendChild(badge);
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        triggerAnalysisRefresh(item.kind);
      });
      menu.appendChild(btn);
    }

    menu.classList.remove("hidden");
    const rect = menu.getBoundingClientRect();
    const maxX = Math.max(8, window.innerWidth - rect.width - 8);
    const maxY = Math.max(8, window.innerHeight - rect.height - 8);
    menu.style.left = `${Math.max(8, Math.min(maxX, clientX))}px`;
    menu.style.top = `${Math.max(8, Math.min(maxY, clientY))}px`;
  }

  // --- Wire Controls ---
  el.btnOpen.addEventListener("click", () => window.api.openFileDialog());
  el.btnEmptyBrowse.addEventListener("click", () => window.api.openFileDialog());

  el.btnCancelLoad.addEventListener("click", async () => {
    const snap = await window.api.cancelLoad();
    renderState(snap);
    showToast("Video load cancelled");
  });

  if (el.btnCloseFile) {
    el.btnCloseFile.addEventListener("click", async () => {
      releaseVideoElement();
      scrubPreviewSec = null;
      dragMarker = null;
      ghostSnapSec = null;
      clearScrubQueue();
      hideScrubCanvas();
      const snap = await window.api.closeFile();
      renderState(snap);
    });
  }

  el.btnCopyWinget.addEventListener("click", async () => {
    const cmd = el.prereqCmdText && el.prereqCmdText.textContent ? el.prereqCmdText.textContent : "winget install Gyan.FFmpeg";
    try {
      await navigator.clipboard.writeText(cmd);
      showToast(`Copied: ${cmd}`);
    } catch {
      showToast(`Run in terminal: ${cmd}`);
    }
  });
  el.btnLocateFFmpeg.addEventListener("click", async () => renderState(await window.api.locateFFmpeg()));
  el.btnRecheckTools.addEventListener("click", async () => renderState(await window.api.recheckTools()));

  function renderFFmpegUpdateUI(u, tools) {
    if (!tools || !tools.ready) {
      if (el.toolUpdateBar) el.toolUpdateBar.classList.add("hidden");
      const isInstalling = !!(u && u.updating);
      const canInstall = !!(u && (u.canAutoInstall || isInstalling));
      if (el.prereqInstallRow) {
        el.prereqInstallRow.classList.toggle("hidden", !canInstall);
      }
      if (el.btnInstallFFmpeg && canInstall) {
        if (isInstalling) {
          el.btnInstallFFmpeg.textContent = "Installing FFmpeg...";
          el.btnInstallFFmpeg.disabled = true;
        } else {
          let label = "Install FFmpeg";
          if (u.installerMethod === "winget") label = "Install FFmpeg via WinGet";
          else if (u.installerMethod === "scoop") label = "Install FFmpeg via Scoop";
          else if (u.installerMethod === "brew") label = "Install FFmpeg via Homebrew";
          el.btnInstallFFmpeg.textContent = label;
          el.btnInstallFFmpeg.disabled = false;
        }
      }
      if (el.prereqInstallStatus) {
        el.prereqInstallStatus.classList.toggle("hidden", !isInstalling);
        el.prereqInstallStatus.classList.toggle("is-updating", isInstalling);
      }
      if (el.prereqInstallPhase && isInstalling) {
        el.prereqInstallPhase.textContent = u.updatePhase || "Installing FFmpeg...";
      }
      if (el.btnLocateFFmpeg) el.btnLocateFFmpeg.disabled = isInstalling;
      if (el.btnRecheckTools) el.btnRecheckTools.disabled = isInstalling;
      if (el.lnkPrereqDownload) {
        const showDl = !!(u && u.downloadUrl && !isInstalling);
        el.lnkPrereqDownload.classList.toggle("hidden", !showDl);
        if (showDl) {
          el.lnkPrereqDownload.title = `Open ${u.downloadUrl}`;
        }
      }
      return;
    }
    if (el.prereqInstallStatus) {
      el.prereqInstallStatus.classList.add("hidden");
      el.prereqInstallStatus.classList.remove("is-updating");
    }
    if (el.btnLocateFFmpeg) el.btnLocateFFmpeg.disabled = false;
    if (el.btnRecheckTools) el.btnRecheckTools.disabled = false;
    const ver = tools.ffmpegVersion || "ready";
    if (u && u.upToDate && !u.updating) {
      el.toolHealth.textContent = `FFmpeg ${ver} (latest) • Lossless stream copy`;
      el.toolHealth.className = "tool-health ok";
      if (el.toolUpdateBar) {
        el.toolUpdateBar.classList.add("hidden");
        el.toolUpdateBar.classList.remove("is-updating");
      }
      return;
    }
    if (u && (u.updateAvailable || u.updating)) {
      el.toolHealth.textContent = `FFmpeg ${ver} • Lossless stream copy`;
      el.toolHealth.className = "tool-health ok has-update";
      if (el.toolUpdateBar) {
        el.toolUpdateBar.classList.remove("hidden");
        el.toolUpdateBar.classList.toggle("is-updating", !!u.updating);
      }
      if (u.updating) {
        if (el.toolUpdateText) el.toolUpdateText.textContent = u.updatePhase || "Updating FFmpeg...";
        if (el.btnUpdateFFmpeg) {
          el.btnUpdateFFmpeg.textContent = "Updating...";
          el.btnUpdateFFmpeg.disabled = true;
          el.btnUpdateFFmpeg.classList.remove("hidden");
        }
        if (el.btnCopyUpdateCmd) el.btnCopyUpdateCmd.classList.add("hidden");
        if (el.lnkDownloadFFmpeg) el.lnkDownloadFFmpeg.classList.add("hidden");
      } else {
        if (el.toolUpdateText) el.toolUpdateText.textContent = `FFmpeg ${u.latestVersion} available`;
        if (u.canAutoUpdate) {
          let label = "Update";
          if (u.installMethod === "winget") label = "Update via WinGet";
          else if (u.installMethod === "scoop") label = "Update via Scoop";
          else if (u.installMethod === "brew") label = "Update via Homebrew";
          if (el.btnUpdateFFmpeg) {
            el.btnUpdateFFmpeg.textContent = label;
            el.btnUpdateFFmpeg.disabled = false;
            el.btnUpdateFFmpeg.classList.remove("hidden");
          }
          if (el.btnCopyUpdateCmd) el.btnCopyUpdateCmd.classList.add("hidden");
        } else {
          if (el.btnUpdateFFmpeg) el.btnUpdateFFmpeg.classList.add("hidden");
          if (el.btnCopyUpdateCmd) {
            if (u.updateCmd) {
              el.btnCopyUpdateCmd.title = `Copy: ${u.updateCmd}`;
              el.btnCopyUpdateCmd.classList.remove("hidden");
            } else {
              el.btnCopyUpdateCmd.classList.add("hidden");
            }
          }
        }
        if (el.lnkDownloadFFmpeg) {
          el.lnkDownloadFFmpeg.classList.toggle("hidden", !u.downloadUrl);
          if (u.downloadUrl) {
            el.lnkDownloadFFmpeg.title = `Open ${u.downloadUrl}`;
          }
        }
      }
      return;
    }
    el.toolHealth.textContent = `FFmpeg ${ver} • Lossless stream copy`;
    el.toolHealth.className = "tool-health ok";
    if (el.toolUpdateBar) {
      el.toolUpdateBar.classList.add("hidden");
      el.toolUpdateBar.classList.remove("is-updating");
    }
  }

  if (el.btnUpdateFFmpeg) {
    el.btnUpdateFFmpeg.addEventListener("click", async () => {
      try {
        await window.api.updateFFmpeg();
      } catch (err) {
        showToast(String(err), true);
      }
    });
  }

  if (el.btnInstallFFmpeg) {
    el.btnInstallFFmpeg.addEventListener("click", async () => {
      try {
        await window.api.installFFmpeg();
      } catch (err) {
        showToast(String(err), true);
      }
    });
  }

  if (el.lnkPrereqDownload) {
    el.lnkPrereqDownload.addEventListener("click", (e) => {
      e.preventDefault();
      const url = state && state.ffmpegUpdate && state.ffmpegUpdate.downloadUrl;
      if (!url) return;
      window.api.openExternalUrl(url).catch((err) => showToast(String(err), true));
    });
  }

  if (el.btnCopyUpdateCmd) {
    el.btnCopyUpdateCmd.addEventListener("click", async () => {
      const cmd = state && state.ffmpegUpdate && state.ffmpegUpdate.updateCmd;
      if (!cmd) return;
      try {
        await navigator.clipboard.writeText(cmd);
        showToast(`Copied: ${cmd}`);
      } catch {
        showToast(`Run in terminal: ${cmd}`);
      }
    });
  }

  if (el.lnkDownloadFFmpeg) {
    el.lnkDownloadFFmpeg.addEventListener("click", (e) => {
      e.preventDefault();
      const url = state && state.ffmpegUpdate && state.ffmpegUpdate.downloadUrl;
      if (!url) return;
      window.api.openExternalUrl(url).catch((err) => showToast(String(err), true));
    });
  }

  el.btnModeJoin.addEventListener("click", async () => renderState(await window.api.setMode("join")));
  el.btnModeSplit.addEventListener("click", async () => renderState(await window.api.setMode("split")));

  el.btnTheme.addEventListener("click", async () => {
    const cur = document.documentElement.getAttribute("data-theme") || "dark";
    const next = cur === "dark" ? "light" : "dark";
    renderState(await window.api.setTheme(next));
  });

  el.btnToggleAudio.addEventListener("click", async () => {
    const next = !(state && state.showAudio !== false);
    if (next) {
      audioTargetPct = 3;
      audioDisplayPct = 3;
    }
    renderState(await window.api.setShowAudio(next));
  });

  el.btnToggleVisual.addEventListener("click", async () => {
    const next = !(state && state.showVisual !== false);
    if (next) {
      visualTargetPct = 3;
      visualDisplayPct = 3;
    }
    renderState(await window.api.setShowVisual(next));
  });

  el.btnPlayPause.addEventListener("click", () => {
    if (el.video.paused) el.video.play().catch(() => {});
    else el.video.pause();
  });

  el.video.addEventListener("click", () => {
    if (el.video.paused) el.video.play().catch(() => {});
    else el.video.pause();
  });

  el.video.addEventListener("play", () => {
    remuxPinnedSec = null;
    el.btnPlayPause.classList.add("is-playing");
    el.iconPlay.classList.add("hidden");
    el.iconPause.classList.remove("hidden");
  });
  el.video.addEventListener("playing", () => {
    remuxPinnedSec = null;
    if (!scrubbingRuler && !dragMarker && el.video.readyState >= 2) {
      hideScrubCanvas();
    }
  });
  el.video.addEventListener("pause", () => {
    el.btnPlayPause.classList.remove("is-playing");
    el.iconPlay.classList.remove("hidden");
    el.iconPause.classList.add("hidden");
  });

  el.video.addEventListener("error", () => {
    if (!state || !state.media) return;
    const mediaErr = el.video.error;
    if (!mediaErr || mediaErr.code === 1) {
      // MEDIA_ERR_ABORTED during rapid scrubbing or source reload is not a codec failure.
      return;
    }
    if (!useRemux) {
      remuxTranscode = false;
      startRemuxAt(getCurrentTime(), !el.video.paused);
    } else if (!remuxTranscode) {
      remuxTranscode = true;
      startRemuxAt(remuxOffset, !el.video.paused);
    } else {
      const hint = state && state.platform === "linux" ? " — install gstreamer1.0-libav for Linux preview" : "";
      showToast(`Could not decode video stream for preview${hint} (lossless export still works)`, true);
    }
  });

  el.btnBack5.addEventListener("click", () => seekTo(getCurrentTime() - 5));
  el.btnFwd5.addEventListener("click", () => seekTo(getCurrentTime() + 5));

  el.btnPrevKF.addEventListener("click", () => {
    const kfs = state && state.media ? state.media.keyframes : null;
    if (!kfs || kfs.length === 0) return;
    const cur = getCurrentTime();
    let idx = lowerBoundKF(kfs, cur - 0.05) - 1;
    if (idx < 0) idx = 0;
    seekTo(kfs[idx]);
  });

  el.btnNextKF.addEventListener("click", () => {
    const kfs = state && state.media ? state.media.keyframes : null;
    if (!kfs || kfs.length === 0) return;
    const cur = getCurrentTime();
    const idx = lowerBoundKF(kfs, cur + 0.050001);
    if (idx < kfs.length) {
      seekTo(kfs[idx]);
    }
  });

  async function placeCutAt(rawSec) {
    if (!state || !state.media) return;
    const res = await window.api.addMarker(rawSec);
    renderState(res.snapshot);
    if (res.changed) {
      seekTo(res.snappedSec);
      const delta = res.snappedSec - rawSec;
      const sign = delta >= 0 ? "+" : "";
      showToast(`Cut snapped to keyframe ${fmtTime(res.snappedSec)} (${sign}${delta.toFixed(2)}s)`);
    } else {
      showToast("A cut marker already exists on this keyframe");
    }
  }

  el.btnAddCut.addEventListener("click", () => placeCutAt(getCurrentTime()));

  el.btnSkipDropped.addEventListener("click", async () => {
    const next = !(state && state.skipDropped);
    renderState(await window.api.setSkipDropped(next));
  });

  el.video.addEventListener("loadedmetadata", () => {
    applyPlaybackRate();
  });

  el.selSpeed.addEventListener("change", () => {
    applyPlaybackRate();
  });

  el.selSpeed.addEventListener("wheel", (e) => {
    if (!e.deltaY) return;
    e.preventDefault();
    const step = e.deltaY < 0 ? 1 : -1; // wheel up = increase speed, wheel down = decrease speed
    const maxIdx = el.selSpeed.options.length - 1;
    const nextIdx = Math.max(0, Math.min(maxIdx, el.selSpeed.selectedIndex + step));
    if (nextIdx !== el.selSpeed.selectedIndex) {
      el.selSpeed.selectedIndex = nextIdx;
      applyPlaybackRate();
      pulseButton(el.selSpeed);
    }
  }, { passive: false });

  function syncVolumeUI() {
    const eff = el.video.muted ? 0 : el.video.volume;
    const muted = eff <= 0.001;
    el.btnMute.classList.toggle("is-muted", muted);
    if (el.volMuteCross) {
      el.volMuteCross.classList.toggle("hidden", !muted);
    }
    if (el.volWaveLow) {
      el.volWaveLow.classList.toggle("off", muted);
      el.volWaveLow.style.opacity = muted ? "0" : String(Math.min(1, 0.42 + eff * 0.85).toFixed(2));
    }
    if (el.volWaveHigh) {
      const showHigh = eff >= 0.48;
      el.volWaveHigh.classList.toggle("off", !showHigh);
      el.volWaveHigh.style.opacity = showHigh ? String(Math.min(1, 0.35 + (eff - 0.45) * 1.2).toFixed(2)) : "0";
    }
    el.btnMute.title = muted ? "Muted (click to unmute)" : `Volume ${Math.round(eff * 100)}% (click to mute)`;
  }

  el.btnMute.addEventListener("click", () => {
    el.video.muted = !el.video.muted;
    if (!el.video.muted && el.video.volume <= 0.001) {
      el.video.volume = 0.5;
      el.rngVolume.value = "0.5";
    }
    syncVolumeUI();
  });

  el.rngVolume.addEventListener("input", () => {
    const nextVol = parseFloat(el.rngVolume.value);
    el.video.volume = Number.isFinite(nextVol) ? nextVol : 1;
    if (el.video.volume > 0 && el.video.muted) {
      el.video.muted = false;
    }
    syncVolumeUI();
  });

  el.video.addEventListener("volumechange", () => {
    syncVolumeUI();
  });

  el.btnKeepAll.addEventListener("click", async () => renderState(await window.api.setAllSegments(true)));
  el.btnDropAll.addEventListener("click", async () => renderState(await window.api.setAllSegments(false)));
  el.btnInvert.addEventListener("click", async () => renderState(await window.api.invertSegments()));
  el.btnClearCuts.addEventListener("click", async () => renderState(await window.api.clearMarkers()));

  // Zoom controls
  el.btnZoomIn.addEventListener("click", () => setZoomAt(zoom * 1.4, getCurrentTime(), 0.5));
  el.btnZoomOut.addEventListener("click", () => setZoomAt(zoom / 1.4, getCurrentTime(), 0.5));
  el.btnZoomFit.addEventListener("click", () => setZoomAt(1, 0, 0));
  el.rngZoom.addEventListener("input", () => {
    const ratio = parseFloat(el.rngZoom.value) / 1000;
    const nextZ = Math.pow(getMaxZoom(), ratio);
    const cur = getCurrentTime();
    const span = getViewSpan();
    const curRatio = (span > 0 && cur >= viewStart && cur <= viewStart + span)
      ? (cur - viewStart) / span
      : 0.5;
    setZoomAt(nextZ, cur, curRatio);
  });

  // Wheel zoom & pan on timeline
  el.timelineWrap.addEventListener("wheel", (e) => {
    if (!state || !state.media) return;
    e.preventDefault();
    const rect = el.timelineWrap.getBoundingClientRect();
    const w = Math.max(1, rect.width);

    if (e.shiftKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
      const deltaPx = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
      viewStart = clampViewStart(viewStart + (deltaPx / w) * getViewSpan());
      syncTimelineDOMPositions();
      drawTimeline();
      drawOverview();
      return;
    }

    const cursorRatio = Math.max(0, Math.min(1, (e.clientX - rect.left) / w));
    const anchorTime = viewStart + cursorRatio * getViewSpan();
    const factor = e.deltaY < 0 ? 1.25 : 1 / 1.25;
    setZoomAt(zoom * factor, anchorTime, cursorRatio);
  }, { passive: false });

  // Middle-mouse drag pan
  el.timelineWrap.addEventListener("mousedown", (e) => {
    if (e.button !== 1 || !state || !state.media) return;
    e.preventDefault();
    const startX = e.clientX;
    const origStart = viewStart;
    const w = Math.max(1, el.timelineWrap.clientWidth);
    const span = getViewSpan();

    const onMove = (ev) => {
      const dx = ev.clientX - startX;
      viewStart = clampViewStart(origStart - (dx / w) * span);
      syncTimelineDOMPositions();
      drawTimeline();
      drawOverview();
    };
    const onUp = () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  });

  // Overview minimap click/drag panning
  el.overviewWrap.addEventListener("mousedown", (e) => {
    if (e.button !== 0 || !state || !state.media) return;
    const panToClientX = (cx) => {
      const rect = el.overviewWrap.getBoundingClientRect();
      const ratio = Math.max(0, Math.min(1, (cx - rect.left) / Math.max(1, rect.width)));
      const targetCenter = ratio * getTotalDuration();
      viewStart = clampViewStart(targetCenter - getViewSpan() * 0.5);
      syncTimelineDOMPositions();
      drawTimeline();
      drawOverview();
    };
    panToClientX(e.clientX);
    const onMove = (ev) => panToClientX(ev.clientX);
    const onUp = () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  });

  // Ruler & Histogram scrubbing (Shift+Click places cut)
  el.rulerHit.addEventListener("mousedown", (e) => {
    if (e.button !== 0 || !state || !state.media) return;
    const t = clientXToTime(e.clientX);
    if (e.shiftKey) {
      placeCutAt(t);
      return;
    }

    const wasPlaying = !el.video.paused;
    if (wasPlaying) {
      el.video.pause();
    }
    scrubbingRuler = true;
    scrubPreviewSec = t;
    freezeCurrentFrameToCanvas();

    const previewKF = (sec, clientX) => {
      const kf = nearestKeyframe(sec);
      ghostSnapSec = kf;
      requestScrubFrame(kf, false);
      const label = Math.abs(sec - kf) <= 0.025 ? `KF ${fmtTime(kf)}` : `${fmtTime(sec)} · KF ${fmtTime(kf)}`;
      showHoverTime(clientX, label);
    };

    previewKF(t, e.clientX);
    updateHUD();
    drawTimeline();
    drawOverview();

    const onMove = (ev) => {
      if (!scrubbingRuler) return;
      const nt = clientXToTime(ev.clientX);
      scrubPreviewSec = nt;
      previewKF(nt, ev.clientX);
      updateHUD();
      drawTimeline();
      drawOverview();
    };

    const onUp = () => {
      const finalSec = scrubPreviewSec !== null ? scrubPreviewSec : t;
      scrubbingRuler = false;
      scrubPreviewSec = null;
      ghostSnapSec = null;
      clearScrubQueue();
      el.hoverTooltip.classList.add("hidden");
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
      seekTo(finalSec, { autoPlay: wasPlaying });
    };

    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
  });

  if (el.segmentPills) {
    el.segmentPills.addEventListener("wheel", (e) => {
      if (el.segmentPills.scrollWidth <= el.segmentPills.clientWidth) return;
      if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
        e.preventDefault();
        el.segmentPills.scrollLeft += e.deltaY;
      }
    }, { passive: false });
  }

  // Export Modal & Actions
  function stopExportTicker() {
    if (exportTicker) {
      clearInterval(exportTicker);
      exportTicker = null;
    }
    el.exportProgressBar.classList.remove("is-active", "is-finalizing");
  }

  function renderExportProgressUI() {
    const p = exportLastProg;
    let pct = 2;
    if (p && typeof p.pct === "number" && p.pct > 0) {
      pct = Math.max(0, Math.min(100, p.pct));
    } else if (p && p.total > 0) {
      pct = Math.max(4, Math.min(100, (p.current / p.total) * 100));
    }
    const isFinalizing = !!(p && p.finalizing);
    el.exportProgressBar.style.width = `${pct.toFixed(1)}%`;
    el.exportProgressBar.classList.toggle("is-active", pct < 100);
    el.exportProgressBar.classList.toggle("is-finalizing", isFinalizing);
    if (el.exportPctText) {
      el.exportPctText.textContent = `${Math.round(pct)}%`;
    }
    el.exportPhaseText.textContent = (p && p.phase) ? p.phase : "Starting lossless stream copy...";

    if (el.exportMetaLeft) {
      const leftParts = [];
      if (p && p.totalSec > 0) {
        const curSec = p.outSec > 0 ? Math.min(p.outSec, p.totalSec) : 0;
        leftParts.push(`${fmtTime(curSec)} / ${fmtTime(p.totalSec)}`);
      }
      if (p && p.bytesDone > 0) {
        leftParts.push(fmtBytes(p.bytesDone));
      }
      if (p && p.speedBytesS > 0) {
        leftParts.push(`${fmtBytes(p.speedBytesS)}/s`);
      }
      el.exportMetaLeft.textContent = leftParts.join(" • ");
    }

    if (el.exportMetaRight) {
      const elapsedSec = exportStartMs > 0 ? Math.max(0, (Date.now() - exportStartMs) / 1000) : 0;
      const elapsedStr = `Elapsed ${elapsedSec.toFixed(1)}s`;
      if (isFinalizing) {
        el.exportMetaRight.textContent = `${elapsedStr} • Finalizing MP4...`;
      } else if (pct >= 5 && pct < 99 && elapsedSec >= 0.4) {
        const etaSec = (elapsedSec * (100 - pct)) / pct;
        if (Number.isFinite(etaSec) && etaSec >= 0.1 && etaSec < 86400) {
          const etaStr = etaSec < 60 ? `${etaSec.toFixed(1)}s` : fmtTime(etaSec);
          el.exportMetaRight.textContent = `${elapsedStr} • ~${etaStr} left`;
        } else {
          el.exportMetaRight.textContent = elapsedStr;
        }
      } else {
        el.exportMetaRight.textContent = elapsedStr;
      }
    }
  }

  function openExportModalProgress() {
    stopExportTicker();
    exportStartMs = Date.now();
    exportLastProg = { pct: 2, phase: "Starting lossless stream copy..." };
    el.modalTitle.textContent = state && state.mode === "split" ? "Exporting Split Clips" : "Exporting Joined Video";
    el.exportProgressArea.classList.remove("hidden");
    el.exportResultArea.classList.add("hidden");
    renderExportProgressUI();
    exportTicker = setInterval(renderExportProgressUI, 250);
    el.btnCancelExport.classList.remove("hidden");
    el.btnRevealFolder.classList.add("hidden");
    el.btnDoneModal.classList.add("hidden");
    el.btnModalClose.classList.add("hidden");
    el.exportModal.classList.remove("hidden");
  }

  el.btnExport.addEventListener("click", async () => {
    try {
      const started = await window.api.exportVideo();
      if (started) {
        openExportModalProgress();
      }
    } catch (err) {
      showToast(String(err), true);
    }
  });

  el.btnCancelExport.addEventListener("click", () => window.api.cancelExport());
  el.btnDoneModal.addEventListener("click", () => {
    stopExportTicker();
    el.exportModal.classList.add("hidden");
  });
  el.btnModalClose.addEventListener("click", () => {
    stopExportTicker();
    el.exportModal.classList.add("hidden");
  });
  el.btnRevealFolder.addEventListener("click", () => {
    if (state && state.lastExport && state.lastExport.files && state.lastExport.files.length > 0) {
      window.api.revealInExplorer(state.lastExport.files[0].path);
    }
  });

  // Right-click refresh context menu for Keyframes, Audio & Visual histograms
  el.timelineWrap.addEventListener("contextmenu", (e) => {
    if (!state || !state.media) return;
    e.preventDefault();
    const rect = el.timelineWrap.getBoundingClientRect();
    const y = e.clientY - rect.top;
    const lay = getTimelineLayout();
    let zone = "keyframes";
    if (lay.audioH > 0 && y >= lay.rulerH && y < lay.audioBottom) {
      zone = "audio";
    } else if (lay.visualH > 0 && y >= lay.audioBottom && y < lay.scrubBottom) {
      zone = "visual";
    }
    openRefreshContextMenu(e.clientX, e.clientY, zone);
  });

  [
    [el.overviewWrap, "keyframes"],
    [el.fileBadge, "keyframes"],
    [el.kfBadge, "keyframes"],
    [el.btnToggleAudio, "audio"],
    [el.btnToggleVisual, "visual"],
  ].forEach(([node, zone]) => {
    if (!node) return;
    node.addEventListener("contextmenu", (e) => {
      if (!state || !state.media) return;
      e.preventDefault();
      e.stopPropagation();
      openRefreshContextMenu(e.clientX, e.clientY, zone);
    });
  });

  document.addEventListener("mousedown", (e) => {
    if (el.ctxMenu && !el.ctxMenu.classList.contains("hidden") && !el.ctxMenu.contains(e.target)) {
      closeCtxMenu();
    }
  });
  window.addEventListener("wheel", () => closeCtxMenu(), { passive: true });
  window.addEventListener("blur", () => closeCtxMenu());

  // Keyboard shortcuts
  window.addEventListener("keydown", async (e) => {
    if (e.key === "Escape" && el.ctxMenu && !el.ctxMenu.classList.contains("hidden")) {
      e.preventDefault();
      closeCtxMenu();
      return;
    }
    if (e.key === "Escape" && state && state.loading) {
      e.preventDefault();
      const snap = await window.api.cancelLoad();
      renderState(snap);
      showToast("Video load cancelled");
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "o") {
      e.preventDefault();
      window.api.openFileDialog();
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "e") {
      e.preventDefault();
      if (!el.btnExport.disabled) el.btnExport.click();
      return;
    }
    if (!state || !state.media) return;
    const fps = state.media.fps > 0 ? state.media.fps : 30;
    const frameStep = 1 / fps;

    if (e.code === "Space") {
      e.preventDefault();
      el.btnPlayPause.click();
    } else if (e.key.toLowerCase() === "c" || e.key.toLowerCase() === "m") {
      e.preventDefault();
      pulseButton(el.btnAddCut);
      placeCutAt(getCurrentTime());
    } else if (e.key === "[") {
      e.preventDefault();
      el.btnPrevKF.click();
    } else if (e.key === "]") {
      e.preventDefault();
      el.btnNextKF.click();
    } else if (e.key === ",") {
      e.preventDefault();
      seekTo(getCurrentTime() - frameStep);
    } else if (e.key === ".") {
      e.preventDefault();
      seekTo(getCurrentTime() + frameStep);
    } else if (e.key === "=" || e.key === "+") {
      e.preventDefault();
      el.btnZoomIn.click();
    } else if (e.key === "-") {
      e.preventDefault();
      el.btnZoomOut.click();
    } else if (e.key === "0") {
      e.preventDefault();
      el.btnZoomFit.click();
    } else if (e.key === "ArrowLeft") {
      e.preventDefault();
      el.btnBack5.click();
    } else if (e.key === "ArrowRight") {
      e.preventDefault();
      el.btnFwd5.click();
    }
  });

  // Native WebView2 File Drag-and-Drop via postMessageWithAdditionalObjects
  function isFileDrag(e) {
    return e.dataTransfer && Array.from(e.dataTransfer.types || []).includes("Files");
  }

  window.addEventListener("dragenter", (e) => {
    if (!isFileDrag(e)) return;
    e.preventDefault();
    dragCounter++;
    el.dropCard.classList.add("drag-over");
    if (state && state.media) {
      el.globalDropOverlay.classList.remove("hidden");
    }
  });

  window.addEventListener("dragover", (e) => {
    if (!isFileDrag(e)) return;
    e.preventDefault();
    if (e.dataTransfer) {
      e.dataTransfer.dropEffect = "copy";
    }
  });

  window.addEventListener("dragleave", (e) => {
    if (!isFileDrag(e)) return;
    dragCounter = Math.max(0, dragCounter - 1);
    if (dragCounter === 0) {
      el.dropCard.classList.remove("drag-over");
      el.globalDropOverlay.classList.add("hidden");
    }
  });

  window.addEventListener("drop", (e) => {
    e.preventDefault();
    dragCounter = 0;
    el.dropCard.classList.remove("drag-over");
    el.globalDropOverlay.classList.add("hidden");
    const files = e.dataTransfer && e.dataTransfer.files ? Array.from(e.dataTransfer.files) : [];
    if (files.length > 0 && window.chrome && window.chrome.webview && typeof window.chrome.webview.postMessageWithAdditionalObjects === "function") {
      releaseVideoElement();
      clearScrubQueue();
      hideScrubCanvas();
      window.chrome.webview.postMessageWithAdditionalObjects("__file_drop__", files);
    }
  });

  if (el.editorShelf) {
    el.editorShelf.addEventListener("transitionend", (e) => {
      if (e.target !== el.editorShelf || e.propertyName !== "grid-template-rows") return;
      if (!el.editorShelf.classList.contains("collapsed")) {
        el.editorShelf.classList.add("shelf-open");
        applyTimelineLayout();
        syncTimelineDOMPositions();
        repaintScrubCanvasIfVisible();
        drawTimeline();
        drawOverview();
      }
    });
  }

  if (el.verticalSplitter) {
    el.verticalSplitter.addEventListener("mousedown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      splitterDragging = true;
      el.verticalSplitter.classList.add("dragging");
      const startY = e.clientY;
      const startTimelineH = el.timelineWrap.getBoundingClientRect().height || getTimelineLayout().totalH;
      const scalable = getBaseScalableHeight();

      const onMove = (ev) => {
        const delta = startY - ev.clientY;
        const targetTotal = startTimelineH + delta;
        const maxScale = getMaxAllowedTimelineScale();
        const rawScale = scalable > 0 ? (targetTotal - 26) / scalable : 1.0;
        timelineScale = Math.max(0.55, Math.min(maxScale, rawScale));
        applyTimelineLayout();
        syncTimelineDOMPositions();
        drawTimeline();
      };

      const onUp = async () => {
        window.removeEventListener("mousemove", onMove);
        window.removeEventListener("mouseup", onUp);
        splitterDragging = false;
        el.verticalSplitter.classList.remove("dragging");
        if (window.api && window.api.setTimelineScale) {
          await window.api.setTimelineScale(timelineScale);
        }
      };

      window.addEventListener("mousemove", onMove);
      window.addEventListener("mouseup", onUp);
    });

    el.verticalSplitter.addEventListener("dblclick", async () => {
      timelineScale = 1.0;
      applyTimelineLayout();
      syncTimelineDOMPositions();
      drawTimeline();
      if (window.api && window.api.setTimelineScale) {
        await window.api.setTimelineScale(1.0);
      }
    });
  }

  window.addEventListener("resize", () => {
    closeCtxMenu();
    applyTimelineLayout();
    syncTimelineDOMPositions();
    repaintScrubCanvasIfVisible();
    drawTimeline();
    drawOverview();
  });

  // Backend push hooks
  window.__onSplitState = (snap) => renderState(snap);

  window.__onLoadProgress = (p) => {
    if (!state || !state.loading || !p) return;
    loadTargetPct = Math.max(loadTargetPct, p.pct || 0);
    if (p.phase) {
      state.loadingPhase = p.phase;
    }
    renderLoadOverlay();
  };

  window.__onLoadBackdrop = (p) => {
    if (!state || !state.loading || !p || !p.dataUri) return;
    if (p.seq && state.loadSeq && p.seq !== state.loadSeq) return;
    const imgA = el.loadBgA;
    const imgB = el.loadBgB;
    if (!imgA || !imgB) return;

    const useB = activeLoadBgSlot === 0;
    activeLoadBgSlot = useB ? 1 : 0;
    const nextImg = useB ? imgB : imgA;
    const prevImg = useB ? imgA : imgB;
    const expectedSeq = state.loadSeq;

    nextImg.onload = () => {
      if (!state || !state.loading || state.loadSeq !== expectedSeq) return;
      nextImg.classList.add("visible");
      prevImg.classList.remove("visible");
    };
    nextImg.src = p.dataUri;
  };

  window.__onAnalysisProgress = (p) => {
    if (!state || !p || p.seq !== state.loadSeq) return;
    if (p.kind === "audio") {
      audioTargetPct = Math.max(audioTargetPct, p.pct || 0);
      markDirty(true, false, false);
    } else if (p.kind === "visual") {
      visualTargetPct = Math.max(visualTargetPct, p.pct || 0);
      markDirty(true, false, false);
    } else if (p.kind === "keyframes") {
      keyframesTargetPct = Math.max(keyframesTargetPct, p.pct || 0);
      markDirty(true, false, false);
    }
  };

  window.__onSplitWaveform = (payload) => {
    if (!state || !payload || payload.seq !== state.loadSeq) return;
    state.waveformLoading = false;
    audioTargetPct = 100;
    audioDisplayPct = 100;
    state.waveform = payload.waveform;
    if (typeof payload.waveVer === "number") {
      state.waveVer = payload.waveVer;
      ingestedWaveVer = payload.waveVer;
    }
    ingestWaveform(payload.waveform);
    drawTimeline();
  };

  window.__onSplitVisual = (payload) => {
    if (!state || !payload || payload.seq !== state.loadSeq) return;
    state.visualLoading = false;
    visualTargetPct = 100;
    visualDisplayPct = 100;
    state.visual = payload.visual;
    if (typeof payload.visualVer === "number") {
      state.visualVer = payload.visualVer;
      ingestedVisualVer = payload.visualVer;
    }
    ingestVisual(payload.visual);
    drawTimeline();
  };

  window.__onFFmpegUpdateStatus = (u) => {
    if (!state) return;
    state.ffmpegUpdate = u;
    renderFFmpegUpdateUI(u, state.tools);
  };

  window.__onFFmpegUpdateDone = (info) => {
    if (!info) return;
    if (info.ok) {
      if (info.installed) {
        showToast(info.version ? `FFmpeg ${info.version} installed and ready!` : "FFmpeg installed and ready!");
      } else if (info.version && info.previousVersion && info.version !== info.previousVersion) {
        showToast(`FFmpeg updated to ${info.version}!`);
      } else if (info.version) {
        showToast(`FFmpeg is up to date (${info.version})`);
      } else {
        showToast("FFmpeg update completed");
      }
    } else if (info.error) {
      showToast(info.error, true);
    }
  };

  window.__onExportProgress = (p) => {
    if (!p) return;
    exportLastProg = p;
    if (exportStartMs === 0) exportStartMs = Date.now();
    if (!exportTicker && !el.exportModal.classList.contains("hidden")) {
      exportTicker = setInterval(renderExportProgressUI, 250);
    }
    renderExportProgressUI();
  };

  window.__onExportDone = (info) => {
    stopExportTicker();
    exportLastProg = null;
    exportStartMs = 0;
    if (info && info.cancelled) {
      el.exportModal.classList.add("hidden");
      showToast("Export cancelled");
      return;
    }
    if (info && info.error) {
      el.exportModal.classList.add("hidden");
      showToast(info.error, true);
      return;
    }
    el.exportProgressArea.classList.add("hidden");
    el.exportResultArea.classList.remove("hidden");
    el.btnCancelExport.classList.add("hidden");
    el.btnDoneModal.classList.remove("hidden");
    el.btnModalClose.classList.remove("hidden");
    el.btnRevealFolder.classList.remove("hidden");
    el.modalTitle.textContent = "Lossless Export Complete";

    const fmtPct = (ratio) => {
      const clamped = Math.max(0, Math.min(100, ratio * 100));
      if (clamped > 0 && clamped < 0.1) return "<0.1%";
      return `${clamped.toFixed(1).replace(/\.0$/, "")}%`;
    };

    const res = state && state.lastExport;
    if (res && res.files) {
      const sourceDur = res.sourceDur || (state.media ? state.media.durationSec : 0);
      const sourceBytes = res.sourceBytes || (state.media ? state.media.fileSize : 0);
      const segs = (res.segments && res.segments.length > 0) ? res.segments : (state.segments || []);
      const keptDur = res.files.reduce((acc, f) => acc + (f.dur || 0), 0);
      const keptCount = segs.filter((s) => s.keep).length;
      const droppedCount = segs.length - keptCount;
      const secStr = state.lastExportSec ? ` in ${state.lastExportSec.toFixed(2)}s` : "";
      const keptPctStr = sourceDur > 0 ? fmtPct(keptDur / sourceDur) : "";
      const rateStr = (state.lastExportSec && state.lastExportSec > 0.01 && res.totalBytes > 0)
        ? `${fmtBytes(res.totalBytes / state.lastExportSec)}/s`
        : "";

      let html = `<div class="result-summary">✔ Wrote ${res.files.length} file${res.files.length > 1 ? "s" : ""}${secStr} • 0 re-encodes</div>`;

      html += `<div class="result-stats">`;
      if (keptPctStr) {
        html += `<div class="result-stat-chip is-accent"><strong>${keptPctStr}</strong><span>of original kept (${fmtTime(keptDur)} / ${fmtTime(sourceDur)})</span></div>`;
      } else {
        html += `<div class="result-stat-chip is-accent"><strong>${fmtTime(keptDur)}</strong><span>exported</span></div>`;
      }
      if (sourceBytes > 0) {
        const sizePctStr = fmtPct(res.totalBytes / sourceBytes);
        const saved = sourceBytes - res.totalBytes;
        const savedNote = saved > 0 ? ` • ${fmtBytes(saved)} saved` : "";
        html += `<div class="result-stat-chip"><strong>${fmtBytes(res.totalBytes)}</strong><span>of ${fmtBytes(sourceBytes)} (${sizePctStr}${savedNote})</span></div>`;
      } else {
        html += `<div class="result-stat-chip"><strong>${fmtBytes(res.totalBytes)}</strong><span>output size</span></div>`;
      }
      if (segs.length > 0) {
        const segTxt = droppedCount > 0 ? `${keptCount} kept · ${droppedCount} dropped` : `${keptCount} kept`;
        html += `<div class="result-stat-chip"><strong>${segs.length} zone${segs.length > 1 ? "s" : ""}</strong><span>(${segTxt})</span></div>`;
      }
      if (rateStr) {
        html += `<div class="result-stat-chip"><strong>${rateStr}</strong><span>copy speed</span></div>`;
      }
      html += `</div>`;

      const buildZoneBar = (f) => {
        if (!segs.length || sourceDur <= 0) return "";
        const isSplit = res.mode === "split" && typeof f.segEnd === "number" && f.segEnd > f.segStart;
        let zHtml = `<div class="result-zone-bg" aria-hidden="true">`;
        for (const s of segs) {
          const wPct = Math.max(0.25, ((s.duration || Math.max(0, s.end - s.start)) / sourceDur) * 100);
          let cls = s.keep ? "keep" : "drop";
          if (isSplit && s.keep) {
            const isTarget = Math.abs(s.start - f.segStart) < 0.05 && Math.abs(s.end - f.segEnd) < 0.05;
            cls = isTarget ? "keep" : "keep-other";
          }
          zHtml += `<div class="result-zone ${cls}" style="width:${wPct.toFixed(4)}%"></div>`;
        }
        zHtml += `</div>`;
        return zHtml;
      };

      html += `<div class="result-list">`;
      for (const f of res.files) {
        const filePct = sourceDur > 0 ? fmtPct((f.dur || 0) / sourceDur) : "";
        const hasRange = res.mode === "split" && typeof f.segEnd === "number" && f.segEnd > f.segStart;
        const rangeBadge = hasRange ? `<span class="result-item-range">${fmtTime(f.segStart)}–${fmtTime(f.segEnd)}</span>` : "";
        const metaParts = [
          filePct ? `${fmtTime(f.dur)} (${filePct})` : fmtTime(f.dur),
          fmtBytes(f.bytes),
        ];
        const titleParts = [
          f.name,
          hasRange ? `Range ${fmtTime(f.segStart)}–${fmtTime(f.segEnd)}` : null,
          sourceDur > 0 ? `${filePct} of ${fmtTime(sourceDur)} original` : null,
          fmtBytes(f.bytes),
        ].filter(Boolean);
        html += `<div class="result-item" title="${escapeHtml(titleParts.join(" • "))}">`
          + buildZoneBar(f)
          + `<div class="result-item-content">`
          + `<div class="result-item-left"><span class="result-item-name">${escapeHtml(f.name)}</span>${rangeBadge}</div>`
          + `<span class="result-item-meta">${metaParts.join(" • ")}</span>`
          + `</div>`
          + `</div>`;
      }
      html += `</div>`;
      el.exportResultArea.innerHTML = html;
    }
  };

  function escapeHtml(s) {
    return String(s).replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;",
    }[ch]));
  }

  window.addEventListener("DOMContentLoaded", async () => {
    syncVolumeUI();
    if (window.api && window.api.getState) {
      renderState(await window.api.getState());
    }
    requestAnimationFrame(animLoop);
  });
})();
