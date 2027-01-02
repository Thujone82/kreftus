// Scripted Widget Host — Executes single widgets and multi-card Smart Stacks,
// pre-renders card pools with zero flicker, handles Option 2 drag/swipe gestures,
// scripted:// interactive actions, and live Manager preview synchronization.
(function () {
  const params = new URLSearchParams(window.location.search);
  const widgetId = params.get("id") || "";
  const token = params.get("token") || "";
  const isPreview = params.get("preview") === "1";

  // Strip the auth token from the URL bar once captured (non-preview desktop widgets).
  if (!isPreview && token && window.history && typeof window.history.replaceState === "function") {
    try {
      const cleanParams = new URLSearchParams(window.location.search);
      cleanParams.delete("token");
      const qs = cleanParams.toString();
      window.history.replaceState(null, "", window.location.pathname + (qs ? "?" + qs : ""));
    } catch (_) {}
  }

  const stage = document.getElementById("stage");
  const resizeLayer = document.getElementById("resize-layer");
  const highlightRing = document.getElementById("highlight-ring");
  const stackIndicator = document.getElementById("stack-indicator");

  let baseWidth = 360;
  let baseHeight = 169;
  let isLocked = isPreview;
  let dateTickTimer = null;
  let isLoadingAll = false;

  let currentPayload = null;
  let stackViewport = null;
  let cardSlots = []; // [{ item, scriptSource, scriptErr, wrapperEl, dateEls, isRunning, relevance }]
  let activeIndex = 0;

  let isHovering = false;
  let manualPauseUntil = 0;
  let lastRotateAt = Date.now();
  let indicatorHideTimer = null;
  let autoRotateTimer = null;

  if (isPreview) {
    resizeLayer.classList.add("locked");
    document.documentElement.style.background = "transparent";
    document.body.style.background = "transparent";
    stage.style.borderRadius = "20px";
  }

  async function drainResponse(resp) {
    if (!resp) return;
    try {
      await resp.text();
    } catch (_) {
      try {
        if (resp.body && typeof resp.body.cancel === "function") {
          await resp.body.cancel();
        }
      } catch (_) {}
    }
  }

  function postNative(msg) {
    if (isPreview) return;
    if (window.chrome && window.chrome.webview && typeof window.chrome.webview.postMessage === "function") {
      window.chrome.webview.postMessage(JSON.stringify(msg));
      return;
    }
    const routeMap = {
      drag: `/api/widget/${encodeURIComponent(widgetId)}/drag`,
      resize: `/api/widget/${encodeURIComponent(widgetId)}/resize`,
      contextmenu: `/api/widget/${encodeURIComponent(widgetId)}/contextmenu`,
      action: `/api/widget/${encodeURIComponent(widgetId)}/action`,
      stackIndex: `/api/widget/${encodeURIComponent(widgetId)}/stack-index`,
    };
    const route = routeMap[msg.type] || `/api/widget/${encodeURIComponent(widgetId)}/click`;
    fetch(route, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Scripted-Token": token },
      body: JSON.stringify(msg),
    }).then(drainResponse).catch(() => {});
  }

  function applyScale() {
    if (baseWidth <= 0 || baseHeight <= 0) return;
    stage.style.width = `${baseWidth}px`;
    stage.style.height = `${baseHeight}px`;
    const vw = window.innerWidth || baseWidth;
    const vh = window.innerHeight || baseHeight;
    if (isPreview) {
      const s = Math.min(1, vw / baseWidth, vh / baseHeight);
      const tx = Math.max(0, (vw - baseWidth * s) / 2);
      const ty = Math.max(0, (vh - baseHeight * s) / 2);
      stage.style.transform = `translate(${tx}px, ${ty}px) scale(${s}, ${s})`;
    } else {
      const sx = vw / baseWidth;
      const sy = vh / baseHeight;
      stage.style.transform = `scale(${sx}, ${sy})`;
    }
  }

  window.addEventListener("resize", applyScale);

  // --- Borderless Resize Handles ---
  resizeLayer.querySelectorAll(".rz").forEach((el) => {
    el.addEventListener("pointerdown", (e) => {
      if (e.button !== 0 || isLocked || isPreview) return;
      e.preventDefault();
      e.stopPropagation();
      postNative({ type: "resize", edge: el.dataset.edge });
    });
  });

  function getStackConfig() {
    const w = currentPayload && currentPayload.widget;
    if (!w || !w.stack || cardSlots.length <= 1) return null;
    return w.stack;
  }

  function isStackMode() {
    return cardSlots.length > 1 && Boolean(currentPayload && currentPayload.widget && currentPayload.widget.stack);
  }

  // --- Indicator Overlay ---
  function revealIndicator(temporary = true) {
    const sc = getStackConfig();
    if (!sc || sc.indicatorStyle === "never" || cardSlots.length <= 1) {
      stackIndicator.classList.add("hidden");
      stackIndicator.classList.remove("visible");
      return;
    }
    stackIndicator.classList.remove("hidden");
    stackIndicator.classList.add("visible");
    clearTimeout(indicatorHideTimer);
    if (temporary && sc.indicatorStyle === "auto") {
      indicatorHideTimer = setTimeout(() => {
        if (!isHovering) stackIndicator.classList.remove("visible");
      }, 1500);
    }
  }

  function renderIndicator() {
    const sc = getStackConfig();
    if (!sc || sc.indicatorStyle === "never" || cardSlots.length <= 1) {
      stackIndicator.classList.add("hidden");
      stackIndicator.classList.remove("visible");
      stackIndicator.innerHTML = "";
      return;
    }
    stackIndicator.classList.remove("hidden");
    stackIndicator.className = sc.direction === "horizontal" ? "horizontal" : "vertical";
    if (sc.indicatorStyle === "always" || isHovering) {
      stackIndicator.classList.add("visible");
    }
    stackIndicator.innerHTML = "";
    cardSlots.forEach((slot, idx) => {
      const dot = document.createElement("button");
      dot.type = "button";
      dot.className = "stack-dot" + (idx === activeIndex ? " active" : "");
      dot.title = (slot.item && (slot.item.label || slot.item.scriptName)) || `Card ${idx + 1}`;
      dot.addEventListener("pointerdown", (e) => {
        e.stopPropagation();
      });
      dot.addEventListener("click", (e) => {
        e.stopPropagation();
        navigateToCard(idx, true);
      });
      stackIndicator.appendChild(dot);
    });
  }

  function updateIndicatorActive() {
    const dots = stackIndicator.querySelectorAll(".stack-dot");
    dots.forEach((d, idx) => d.classList.toggle("active", idx === activeIndex));
  }

  // --- Stack Positioning & Transitions ---
  function signedRelativeOffset(idx, cur, total, wrap, dragOffset) {
    let d = idx - cur;
    if (!wrap || total <= 1) return d;
    if (total === 2) {
      if (d === 0) return 0;
      return dragOffset > 0 ? -1 : 1;
    }
    const half = Math.floor(total / 2);
    if (d > half) d -= total;
    if (d < -half) d += total;
    return d;
  }

  function positionCards(dragOffsetPx = 0, animate = false) {
    if (!stackViewport || cardSlots.length === 0) return;
    const sc = getStackConfig();
    if (!sc || cardSlots.length === 1) {
      const only = cardSlots[0];
      if (only && only.wrapperEl) {
        only.wrapperEl.classList.remove("animating");
        only.wrapperEl.style.transform = "translate3d(0, 0, 0)";
        only.wrapperEl.style.visibility = "visible";
        only.wrapperEl.style.pointerEvents = "auto";
      }
      return;
    }

    const horizontal = sc.direction === "horizontal";
    const axisDim = horizontal ? baseWidth : baseHeight;
    const total = cardSlots.length;
    const wrap = Boolean(sc.wrapAround);

    for (let i = 0; i < total; i++) {
      const el = cardSlots[i].wrapperEl;
      if (!el) continue;
      const d = signedRelativeOffset(i, activeIndex, total, wrap, dragOffsetPx);
      el.classList.toggle("animating", animate && Math.abs(d) <= 1);
      if (Math.abs(d) > 1) {
        el.style.visibility = "hidden";
        el.style.pointerEvents = "none";
        continue;
      }
      const px = d * axisDim + dragOffsetPx;
      el.style.visibility = "visible";
      el.style.pointerEvents = i === activeIndex ? "auto" : "none";
      el.style.transform = horizontal
        ? `translate3d(${px}px, 0, 0)`
        : `translate3d(0, ${px}px, 0)`;
    }
  }

  function stepCard(delta, isManual = true) {
    if (cardSlots.length <= 1) return;
    const sc = getStackConfig();
    const wrap = !sc || sc.wrapAround;
    let next = activeIndex + delta;
    if (wrap) {
      next = ((next % cardSlots.length) + cardSlots.length) % cardSlots.length;
    } else {
      next = Math.max(0, Math.min(cardSlots.length - 1, next));
    }
    navigateToCard(next, isManual);
  }

  function navigateToCard(targetIdx, isManual = true) {
    if (cardSlots.length <= 1) return;
    const clamped = Math.max(0, Math.min(cardSlots.length - 1, Number(targetIdx) || 0));
    const changed = clamped !== activeIndex;
    activeIndex = clamped;
    lastRotateAt = Date.now();
    if (isManual) {
      const sc = getStackConfig();
      const cooldown = sc && Number(sc.pauseAfterManualSeconds) >= 0 ? Number(sc.pauseAfterManualSeconds) : 60;
      manualPauseUntil = Date.now() + cooldown * 1000;
      revealIndicator(true);
    }
    positionCards(0, true);
    updateIndicatorActive();
    tickVisibleDates();
    if (changed) {
      postNative({ type: "stackIndex", index: activeIndex });
    }
  }

  // --- Hover & Wheel ---
  document.addEventListener("pointerenter", () => {
    isHovering = true;
    revealIndicator(false);
  });

  document.addEventListener("pointerleave", () => {
    isHovering = false;
    const sc = getStackConfig();
    if (sc && sc.indicatorStyle === "auto") {
      clearTimeout(indicatorHideTimer);
      indicatorHideTimer = setTimeout(() => {
        if (!isHovering) stackIndicator.classList.remove("visible");
      }, 600);
    }
  });

  let wheelLockUntil = 0;
  document.addEventListener("wheel", (e) => {
    const sc = getStackConfig();
    if (!sc || !sc.wheelScroll || cardSlots.length <= 1) return;
    e.preventDefault();
    const now = Date.now();
    if (now < wheelLockUntil) return;
    const delta = sc.direction === "horizontal"
      ? (Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY)
      : e.deltaY;
    if (Math.abs(delta) < 6) return;
    wheelLockUntil = now + 220;
    stepCard(delta > 0 ? 1 : -1, true);
  }, { passive: false });

  // --- Option 2 Pointer Gesture Arbitration (Move vs Swipe vs Tap) ---
  let dragStart = null;
  let dragTriggered = false;
  let swipeOffsetPx = 0;

  function findTappedElementURL(target) {
    let node = target;
    while (node && node !== document.body) {
      if (node.dataset && node.dataset.url) {
        return node.dataset.url;
      }
      node = node.parentElement;
    }
    return "";
  }

  document.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    if (e.target && e.target.classList && (e.target.classList.contains("rz") || e.target.classList.contains("stack-dot"))) return;
    dragStart = { x: e.clientX, y: e.clientY, t: performance.now(), target: e.target, pointerId: e.pointerId };
    dragTriggered = false;
    swipeOffsetPx = 0;
  });

  document.addEventListener("pointermove", (e) => {
    if (!dragStart) return;
    const dx = e.clientX - dragStart.x;
    const dy = e.clientY - dragStart.y;

    // Unlocked desktop widgets: left-drag >4px moves the native window (Option 2)
    if (!isLocked && !isPreview) {
      if (!dragTriggered && Math.hypot(dx, dy) > 4) {
        dragTriggered = true;
        dragStart = null;
        postNative({ type: "drag" });
      }
      return;
    }

    // Locked / Preview Smart Stacks: left-drag along stack axis swipes cards
    const sc = getStackConfig();
    if (!sc || cardSlots.length <= 1) return;
    const horizontal = sc.direction === "horizontal";
    const scaleFactor = horizontal
      ? ((window.innerWidth || baseWidth) / baseWidth)
      : ((window.innerHeight || baseHeight) / baseHeight);
    const axisScreenDelta = horizontal ? dx : dy;
    const rawOffset = axisScreenDelta / (scaleFactor || 1);

    if (!dragTriggered) {
      if (Math.abs(axisScreenDelta) < 6) return;
      dragTriggered = true;
      revealIndicator(false);
    }

    const axisDim = horizontal ? baseWidth : baseHeight;
    let clamped = Math.max(-axisDim * 1.05, Math.min(axisDim * 1.05, rawOffset));
    if (!sc.wrapAround) {
      if ((activeIndex === 0 && clamped > 0) || (activeIndex === cardSlots.length - 1 && clamped < 0)) {
        clamped *= 0.28;
      }
    }
    swipeOffsetPx = clamped;
    positionCards(swipeOffsetPx, false);
  });

  function finishPointerGesture(e) {
    if (!dragStart) return;
    const start = dragStart;
    dragStart = null;

    if (dragTriggered && isLocked && isStackMode()) {
      const sc = getStackConfig();
      const axisDim = sc && sc.direction === "horizontal" ? baseWidth : baseHeight;
      const elapsed = Math.max(1, performance.now() - start.t);
      const velocity = swipeOffsetPx / elapsed;
      const offset = swipeOffsetPx;
      dragTriggered = false;
      swipeOffsetPx = 0;

      if (-offset > axisDim * 0.25 || velocity < -0.35) {
        if (!sc.wrapAround && activeIndex >= cardSlots.length - 1) {
          positionCards(0, true);
        } else {
          stepCard(1, true);
        }
      } else if (offset > axisDim * 0.25 || velocity > 0.35) {
        if (!sc.wrapAround && activeIndex <= 0) {
          positionCards(0, true);
        } else {
          stepCard(-1, true);
        }
      } else {
        positionCards(0, true);
      }
      return;
    }

    if (dragTriggered) {
      dragTriggered = false;
      swipeOffsetPx = 0;
      return;
    }

    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    if (Math.hypot(dx, dy) <= 5) {
      const elementUrl = findTappedElementURL(start.target || e.target);
      const curSlot = cardSlots[activeIndex];
      const itemId = curSlot && curSlot.item ? curSlot.item.id : "";
      if (elementUrl && /^(scripted|scriptable):\/\//i.test(elementUrl.trim())) {
        executeScriptedAction(elementUrl.trim(), activeIndex);
        return;
      }
      if (!isPreview) {
        postNative({ type: "click", itemId, elementUrl });
      }
    }
  }

  document.addEventListener("pointerup", (e) => {
    if (e.button !== 0) return;
    finishPointerGesture(e);
  });
  document.addEventListener("pointercancel", finishPointerGesture);

  document.addEventListener("contextmenu", (e) => {
    e.preventDefault();
    if (!isPreview) {
      postNative({ type: "contextmenu" });
    }
  });

  // --- Widget DOM Renderer ---
  function colorToCSS(c) {
    if (!c) return null;
    if (typeof c.toCSS === "function") return c.toCSS();
    if (typeof c === "string") return c;
    return null;
  }

  function applyBackground(el, node) {
    const layers = [];
    if (node.backgroundImage && node.backgroundImage._dataURL) {
      layers.push(`url("${node.backgroundImage._dataURL}") center / cover no-repeat`);
    }
    if (node.backgroundGradient && typeof node.backgroundGradient.toCSS === "function") {
      const g = node.backgroundGradient.toCSS();
      if (g) layers.push(g);
    }
    if (layers.length > 0) {
      el.style.background = layers.join(", ");
    }
    if (node.backgroundColor) {
      const bg = colorToCSS(node.backgroundColor);
      if (bg) el.style.backgroundColor = bg;
    }
  }

  function formatWidgetDate(date, style) {
    const d = date instanceof Date ? date : new Date(date);
    const now = new Date();
    switch (style) {
      case "time":
        return d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
      case "date":
        return d.toLocaleDateString([], { weekday: "short", month: "short", day: "numeric" });
      case "timer": {
        const diff = Math.max(0, Math.floor(Math.abs(now.getTime() - d.getTime()) / 1000));
        const h = Math.floor(diff / 3600);
        const m = Math.floor((diff % 3600) / 60);
        const s = diff % 60;
        const pad = (n) => String(n).padStart(2, "0");
        return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
      }
      case "relative":
      case "offset": {
        const diffSec = Math.round((d.getTime() - now.getTime()) / 1000);
        const abs = Math.abs(diffSec);
        const sign = style === "offset" ? (diffSec >= 0 ? "+" : "-") : "";
        if (abs < 60) return `${sign}${abs}s`;
        if (abs < 3600) return `${sign}${Math.floor(abs / 60)}m`;
        if (abs < 86400) return `${sign}${Math.floor(abs / 3600)}h`;
        return `${sign}${Math.floor(abs / 86400)}d`;
      }
      default:
        return d.toLocaleDateString();
    }
  }

  function applyTextStyle(el, node) {
    if (node.font) {
      el.style.fontFamily = node.font.family;
      el.style.fontSize = `${node.font.size}px`;
      el.style.fontWeight = String(node.font.weight);
      el.style.fontStyle = node.font.style || "normal";
      if (node.font.monospaced) el.classList.add("sw-mono");
    } else {
      el.style.fontSize = "13px";
    }
    const col = colorToCSS(node.textColor);
    if (col) el.style.color = col;
    if (node.textOpacity !== undefined && node.textOpacity !== 1) {
      el.style.opacity = String(node.textOpacity);
    }
    if (node._align === "center") {
      el.style.textAlign = "center";
      el.style.alignSelf = "center";
    } else if (node._align === "right") {
      el.style.textAlign = "right";
      el.style.alignSelf = "flex-end";
    } else {
      el.style.textAlign = "left";
    }
    if (node.shadowColor && node.shadowRadius > 0) {
      const sc = colorToCSS(node.shadowColor);
      const ox = node.shadowOffset ? node.shadowOffset.x : 0;
      const oy = node.shadowOffset ? node.shadowOffset.y : 0;
      el.style.textShadow = `${ox}px ${oy}px ${node.shadowRadius}px ${sc}`;
    }
    if (node.lineLimit === 1) {
      el.classList.add("sw-clamp-1");
    } else if (node.lineLimit > 1) {
      el.classList.add("sw-clamp-n");
      el.style.webkitLineClamp = String(node.lineLimit);
    }
    if (node.minimumScaleFactor && node.minimumScaleFactor < 1 && node.lineLimit === 1) {
      el.dataset.minScale = String(node.minimumScaleFactor);
      el.dataset.baseFont = String(node.font ? node.font.size : 13);
    }
    if (node.url) {
      el.dataset.url = node.url;
    }
  }

  function tintRasterDataURL(dataURL, cssColor, imgEl) {
    const src = new window.Image();
    src.onload = () => {
      const c = document.createElement("canvas");
      c.width = src.naturalWidth || 32;
      c.height = src.naturalHeight || 32;
      const ctx = c.getContext("2d");
      ctx.drawImage(src, 0, 0);
      ctx.globalCompositeOperation = "source-in";
      ctx.fillStyle = cssColor;
      ctx.fillRect(0, 0, c.width, c.height);
      imgEl.src = c.toDataURL("image/png");
      c.width = 0;
      c.height = 0;
      src.onload = null;
      src.onerror = null;
      src.src = "";
    };
    src.onerror = () => {
      src.onload = null;
      src.onerror = null;
      src.src = "";
    };
    src.src = dataURL;
  }

  function releaseMediaIn(container) {
    if (!container) return;
    const imgs = container.querySelectorAll("img");
    for (let i = 0; i < imgs.length; i++) {
      imgs[i].onload = null;
      imgs[i].onerror = null;
      imgs[i].src = "";
      imgs[i].removeAttribute("src");
    }
    const canvases = container.querySelectorAll("canvas");
    for (let i = 0; i < canvases.length; i++) {
      canvases[i].width = 0;
      canvases[i].height = 0;
    }
  }

  function renderNode(node, parentDir, dateSink) {
    if (!node) return null;

    if (node._type === "spacer") {
      const sp = document.createElement("div");
      if (node.length !== null && node.length !== undefined) {
        sp.className = "sw-spacer-fixed";
        if (parentDir === "row") {
          sp.style.width = `${node.length}px`;
          sp.style.height = "1px";
        } else {
          sp.style.height = `${node.length}px`;
          sp.style.width = "1px";
        }
      } else {
        sp.className = "sw-spacer-flex";
      }
      return sp;
    }

    if (node._type === "text") {
      const el = document.createElement("div");
      el.className = "sw-text";
      el.textContent = node.text;
      applyTextStyle(el, node);
      return el;
    }

    if (node._type === "date") {
      const el = document.createElement("div");
      el.className = "sw-text";
      el.textContent = formatWidgetDate(node.date, node._dateStyle);
      applyTextStyle(el, node);
      if (dateSink) dateSink.push({ el, date: node.date, style: node._dateStyle });
      return el;
    }

    if (node._type === "image") {
      const wrap = document.createElement("div");
      wrap.className = "sw-image-wrap";
      if (node._align === "center") wrap.style.alignSelf = "center";
      else if (node._align === "right") wrap.style.alignSelf = "flex-end";
      if (node.imageOpacity !== undefined && node.imageOpacity !== 1) {
        wrap.style.opacity = String(node.imageOpacity);
      }
      if (node.cornerRadius > 0) wrap.style.borderRadius = `${node.cornerRadius}px`;
      if (node.borderWidth > 0) {
        wrap.style.border = `${node.borderWidth}px solid ${colorToCSS(node.borderColor) || "#ffffff"}`;
      }
      if (node.url) wrap.dataset.url = node.url;

      const img = node.image;
      const w = node.imageSize && node.imageSize.width > 0 ? node.imageSize.width : (img && img.size && img.size.width > 0 ? img.size.width : 0);
      const h = node.imageSize && node.imageSize.height > 0 ? node.imageSize.height : (img && img.size && img.size.height > 0 ? img.size.height : 0);

      if (img && img._isSymbol && img._svg) {
        const span = document.createElement("span");
        span.className = "sw-symbol";
        span.innerHTML = img._svg;
        const szW = w || 14;
        const szH = h || 14;
        span.style.width = `${szW}px`;
        span.style.height = `${szH}px`;
        span.style.color = colorToCSS(node.tintColor) || "#f8fafc";
        wrap.appendChild(span);
      } else if (img && img._canvas && !img._canvas._mounted && !img._canvas.parentNode && !node.tintColor) {
        const cEl = img._canvas;
        cEl._mounted = true;
        if (w > 0) cEl.style.width = `${w}px`;
        if (h > 0) cEl.style.height = `${h}px`;
        if (w === 0 && h === 0) {
          cEl.style.maxWidth = "100%";
          cEl.style.maxHeight = "100%";
        }
        cEl.style.objectFit = node._contentMode === "fill" ? "cover" : "contain";
        wrap.appendChild(cEl);
      } else if (img && img._dataURL) {
        const imgEl = document.createElement("img");
        imgEl.src = img._dataURL;
        imgEl.draggable = false;
        if (w > 0) imgEl.style.width = `${w}px`;
        if (h > 0) imgEl.style.height = `${h}px`;
        if (w === 0 && h === 0) {
          imgEl.style.maxWidth = "100%";
          imgEl.style.maxHeight = "100%";
        }
        imgEl.style.objectFit = node._contentMode === "fill" ? "cover" : "contain";
        if (node.tintColor) {
          tintRasterDataURL(img._dataURL, colorToCSS(node.tintColor), imgEl);
        }
        wrap.appendChild(imgEl);
      }
      return wrap;
    }

    if (node._type === "stack") {
      const el = document.createElement("div");
      const dir = node._direction === "column" ? "column" : "row";
      el.className = `sw-stack ${dir === "row" ? "sw-row" : "sw-col"}`;
      el.style.alignItems = node._alignContent || "flex-start";
      if (node.spacing > 0) el.style.gap = `${node.spacing}px`;
      if (node._padding) {
        el.style.padding = `${node._padding[0]}px ${node._padding[1]}px ${node._padding[2]}px ${node._padding[3]}px`;
      }
      if (node.size) {
        if (node.size.width > 0) {
          el.style.width = `${node.size.width}px`;
          el.style.flexShrink = "0";
          if (dir === "row") el.style.alignSelf = "auto";
        }
        if (node.size.height > 0) {
          el.style.height = `${node.size.height}px`;
          el.style.flexShrink = "0";
        }
      }
      if (node.cornerRadius > 0) el.style.borderRadius = `${node.cornerRadius}px`;
      if (node.borderWidth > 0) {
        el.style.border = `${node.borderWidth}px solid ${colorToCSS(node.borderColor) || "#ffffff"}`;
      }
      if (node.url) el.dataset.url = node.url;
      applyBackground(el, node);

      for (const child of node._children || []) {
        const dom = renderNode(child, dir, dateSink);
        if (dom) el.appendChild(dom);
      }
      return el;
    }

    return null;
  }

  function renderWidgetTree(widget) {
    const dateSink = [];
    const root = document.createElement("div");
    root.className = "sw-root";
    if (widget._padding) {
      root.style.padding = `${widget._padding[0]}px ${widget._padding[1]}px ${widget._padding[2]}px ${widget._padding[3]}px`;
    }
    if (widget.spacing > 0) {
      root.style.gap = `${widget.spacing}px`;
    }
    if (widget.url) {
      root.dataset.url = widget.url;
    }
    applyBackground(root, widget);

    for (const child of widget._children || []) {
      const dom = renderNode(child, "column", dateSink);
      if (dom) root.appendChild(dom);
    }
    return { root, dateSink };
  }

  function clearStaleBadge(slot) {
    if (!slot || !slot.wrapperEl) return;
    const existing = slot.wrapperEl.querySelector(".sw-stale-badge");
    if (existing) existing.remove();
  }

  function clearSlotRetry(slot) {
    if (slot && slot.retryTimer) {
      clearTimeout(slot.retryTimer);
      slot.retryTimer = null;
    }
  }

  function showStaleBadge(slot, msg) {
    if (!slot || !slot.wrapperEl) return;
    clearStaleBadge(slot);
    const badge = document.createElement("button");
    badge.type = "button";
    badge.className = "sw-stale-badge";
    badge.textContent = "!";
    badge.title = `Update failed (showing last good render): ${msg}\nClick to retry now.`;
    badge.addEventListener("pointerdown", (e) => {
      e.stopPropagation();
    });
    badge.addEventListener("click", (e) => {
      e.stopPropagation();
      clearSlotRetry(slot);
      runCardSlot(slot);
    });
    slot.wrapperEl.appendChild(badge);
  }

  function parseErrorLine(err) {
    const stack = String((err && err.stack) || "");
    const m = stack.match(/<anonymous>:(\d+):(\d+)/);
    if (!m) return 0;
    const rawLine = parseInt(m[1], 10);
    // AsyncFunction prepends 2 wrapper header lines in V8.
    return rawLine > 2 ? rawLine - 2 : rawLine;
  }

  function notifyPreviewStatus(ok, msg, line) {
    if (!isPreview || !window.parent || window.parent === window) return;
    try {
      window.parent.postMessage(
        ok ? { type: "scriptedPreviewOK" } : { type: "scriptedPreviewError", message: msg, line: line || 0 },
        "*"
      );
    } catch (_) {}
  }

  function mountSlotContent(slot, rootEl, dateSink) {
    if (!slot || !slot.wrapperEl) return;
    releaseMediaIn(slot.wrapperEl);
    slot.wrapperEl.innerHTML = "";
    slot.wrapperEl.appendChild(rootEl);
    slot.dateEls = dateSink || [];
    slot.hasRendered = true;
    slot.errorCount = 0;
    clearSlotRetry(slot);
    requestAnimationFrame(() => fitScaledText(rootEl));
    ensureDateTicker();
  }

  function mountSlotError(slot, title, msg) {
    if (!slot || !slot.wrapperEl) return;
    releaseMediaIn(slot.wrapperEl);
    slot.dateEls = [];
    slot.hasRendered = false;
    slot.wrapperEl.innerHTML = `<div class="sw-error-box"><div class="sw-error-title">${escapeHTML(title)}</div><div class="sw-error-msg">${escapeHTML(msg)}</div></div>`;
  }

  function tickVisibleDates() {
    const active = cardSlots[activeIndex];
    if (!active || !active.dateEls || active.dateEls.length === 0) return;
    for (const d of active.dateEls) {
      d.el.textContent = formatWidgetDate(d.date, d.style);
    }
  }

  function ensureDateTicker() {
    const anyDates = cardSlots.some((s) => s.dateEls && s.dateEls.length > 0);
    if (!anyDates) {
      if (dateTickTimer) {
        clearInterval(dateTickTimer);
        dateTickTimer = null;
      }
      return;
    }
    if (!dateTickTimer) {
      dateTickTimer = setInterval(tickVisibleDates, 1000);
    }
  }

  function fitScaledText(container) {
    const nodes = container.querySelectorAll("[data-min-scale]");
    for (const el of nodes) {
      const minScale = parseFloat(el.dataset.minScale) || 1;
      const baseFont = parseFloat(el.dataset.baseFont) || 12;
      if (minScale >= 1 || el.clientWidth <= 0) continue;
      if (el.scrollWidth <= el.clientWidth + 0.5) continue;

      const minFont = baseFont * minScale;
      let lo = minFont;
      let hi = baseFont;
      for (let i = 0; i < 6; i++) {
        const mid = (lo + hi) / 2;
        el.style.fontSize = `${mid.toFixed(2)}px`;
        if (el.scrollWidth <= el.clientWidth + 0.5) {
          lo = mid;
        } else {
          hi = mid;
        }
      }
      el.style.fontSize = `${lo.toFixed(2)}px`;
    }
  }

  function renderError(title, msg) {
    releaseMediaIn(stage);
    stage.innerHTML = `<div class="sw-error-box"><div class="sw-error-title">${escapeHTML(title)}</div><div class="sw-error-msg">${escapeHTML(msg)}</div></div>`;
  }

  function escapeHTML(s) {
    return String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
  }

  function pushLog(level, message) {
    if (isPreview) return;
    fetch("/api/logs", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Scripted-Token": token },
      body: JSON.stringify({ widgetId, level, message }),
    }).then(drainResponse).catch(() => {});
  }

  async function reportResult(payload) {
    if (isPreview) return;
    try {
      const resp = await fetch(`/api/widget/${encodeURIComponent(widgetId)}/result`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Scripted-Token": token },
        body: JSON.stringify(payload),
      });
      await drainResponse(resp);
    } catch (_) {}
  }

  const ERROR_RETRY_DELAYS_MS = [15000, 45000, 120000];

  function scheduleSlotRetry(slot) {
    if (isPreview || !slot) return;
    clearSlotRetry(slot);
    const attempt = Math.min(slot.errorCount || 0, ERROR_RETRY_DELAYS_MS.length - 1);
    const delay = ERROR_RETRY_DELAYS_MS[attempt];
    slot.errorCount = (slot.errorCount || 0) + 1;
    slot.retryTimer = setTimeout(() => {
      slot.retryTimer = null;
      if (cardSlots.includes(slot)) {
        runCardSlot(slot);
      }
    }, delay);
  }

  async function runCardSlot(slot, actionOpts = {}) {
    if (!slot || slot.isRunning) return;
    slot.isRunning = true;
    const started = performance.now();
    const item = slot.item || { id: "primary", scriptName: "" };
    const timeoutSec = Math.max(5, Math.min(300, Number((currentPayload && currentPayload.settings && currentPayload.settings.scriptTimeoutSeconds) || 45)));
    const abortCtrl = typeof AbortController === "function" ? new AbortController() : null;
    let timeoutHandle = null;

    try {
      if (slot.scriptErr) {
        mountSlotError(slot, "SCRIPT NOT FOUND", slot.scriptErr);
        notifyPreviewStatus(false, slot.scriptErr, 0);
        await reportResult({
          itemId: item.id,
          ok: false,
          durationMs: Math.round(performance.now() - started),
          error: slot.scriptErr,
        });
        return;
      }

      const spec = (currentPayload && currentPayload.spec) || { id: "medium" };
      const env = window.ScriptedRuntime.createScriptableEnv({
        token,
        widgetId,
        widgetFamily: spec.id,
        widgetParameter: item.widgetParameter || null,
        actionParameter: actionOpts.actionParameter ?? null,
        actionQuery: actionOpts.actionQuery || {},
        isPad: currentPayload.isPad,
        isDark: currentPayload.systemDark,
        screenWidth: currentPayload.screenWidth,
        screenHeight: currentPayload.screenHeight,
        screenScale: currentPayload.screenScale,
        scriptName: item.scriptName,
        sysinfo: currentPayload.sysinfo || null,
        signal: abortCtrl ? abortCtrl.signal : undefined,
        onLog: pushLog,
      });

      try {
        const timeoutPromise = new Promise((_, reject) => {
          timeoutHandle = setTimeout(() => {
            if (abortCtrl && !abortCtrl.signal.aborted) abortCtrl.abort();
            reject(new Error(`Script execution timed out after ${timeoutSec}s`));
          }, timeoutSec * 1000);
        });
        const result = await Promise.race([env.execute(slot.scriptSource), timeoutPromise]);
        const elapsed = Math.round(performance.now() - started);

        if (!result || !result.widget) {
          const msg = "Script finished without calling Script.setWidget(widget).";
          if (slot.hasRendered && !isPreview) {
            showStaleBadge(slot, msg);
            scheduleSlotRetry(slot);
          } else {
            mountSlotError(slot, "NO WIDGET OUTPUT", msg);
          }
          notifyPreviewStatus(false, msg, 0);
          await reportResult({ itemId: item.id, ok: false, durationMs: elapsed, error: msg });
          return;
        }

        const { root, dateSink } = renderWidgetTree(result.widget);
        mountSlotContent(slot, root, dateSink);
        notifyPreviewStatus(true);

        if (typeof result.relevance === "number" && isFinite(result.relevance)) {
          slot.relevance = result.relevance;
        } else {
          slot.relevance = 0;
        }

        let refreshAfter = "";
        if (result.widget.refreshAfterDate instanceof Date && !isNaN(result.widget.refreshAfterDate.getTime())) {
          refreshAfter = result.widget.refreshAfterDate.toISOString();
        }
        await reportResult({
          itemId: item.id,
          ok: true,
          durationMs: elapsed,
          refreshAfter,
          scriptUrl: result.widget.url || "",
          relevance: slot.relevance,
        });
      } finally {
        if (timeoutHandle) clearTimeout(timeoutHandle);
        if (typeof env.dispose === "function") env.dispose();
      }
    } catch (err) {
      const msg = String(err && (err.stack || err.message) ? (err.message || err.stack) : err);
      const line = parseErrorLine(err);
      if (slot.hasRendered && !isPreview) {
        showStaleBadge(slot, msg);
        scheduleSlotRetry(slot);
      } else {
        mountSlotError(slot, "SCRIPT ERROR", msg);
      }
      notifyPreviewStatus(false, msg, line);
      await reportResult({
        itemId: item.id,
        ok: false,
        durationMs: Math.round(performance.now() - started),
        error: msg,
      });
    } finally {
      if (timeoutHandle) clearTimeout(timeoutHandle);
      slot.isRunning = false;
    }
  }

  // --- Smart Rotation & Time Windows ---
  function parseHHMM(s) {
    const m = String(s || "").trim().match(/^(\d{1,2}):(\d{2})$/);
    if (!m) return null;
    const h = parseInt(m[1], 10);
    const min = parseInt(m[2], 10);
    if (h < 0 || h > 23 || min < 0 || min > 59) return null;
    return h * 60 + min;
  }

  function isWithinScheduleWindow(startStr, endStr, now) {
    const st = String(startStr || "").trim();
    const en = String(endStr || "").trim();
    if (!st && !en) return true;
    const sMin = parseHHMM(st);
    const eMin = parseHHMM(en);
    if (sMin === null || eMin === null || sMin === eMin) return true;
    const cur = now.getHours() * 60 + now.getMinutes();
    if (sMin < eMin) return cur >= sMin && cur < eMin;
    return cur >= sMin || cur < eMin;
  }

  function selectSmartNextIndex() {
    const now = new Date();
    let bestScore = 0;
    let bestIdx = -1;
    for (let off = 0; off < cardSlots.length; off++) {
      const idx = (activeIndex + off) % cardSlots.length;
      const rel = Number(cardSlots[idx].relevance || 0);
      if (rel > bestScore) {
        bestScore = rel;
        bestIdx = idx;
      }
    }
    if (bestIdx >= 0) return bestIdx;

    const matching = [];
    for (let i = 0; i < cardSlots.length; i++) {
      const it = cardSlots[i].item || {};
      if (isWithinScheduleWindow(it.scheduleStart, it.scheduleEnd, now)) {
        matching.push(i);
      }
    }
    if (matching.length === 0) {
      return (activeIndex + 1) % cardSlots.length;
    }
    for (const idx of matching) {
      if (idx > activeIndex) return idx;
    }
    return matching[0];
  }

  function startRotationScheduler() {
    if (autoRotateTimer) {
      clearInterval(autoRotateTimer);
      autoRotateTimer = null;
    }
    const sc = getStackConfig();
    if (!sc || sc.rotationMode === "manual" || sc.paused || cardSlots.length <= 1) return;

    autoRotateTimer = setInterval(() => {
      const liveSc = getStackConfig();
      if (!liveSc || liveSc.rotationMode === "manual" || liveSc.paused || cardSlots.length <= 1) return;
      if (liveSc.pauseOnHover && isHovering) return;
      const now = Date.now();
      if (now < manualPauseUntil) return;
      const cadenceMs = Math.max(5, Number(liveSc.rotateSeconds) || 30) * 1000;
      if (now - lastRotateAt < cadenceMs) return;

      if (liveSc.rotationMode === "smart") {
        const target = selectSmartNextIndex();
        lastRotateAt = now;
        if (target !== activeIndex) {
          navigateToCard(target, false);
        }
      } else {
        lastRotateAt = now;
        stepCard(1, false);
      }
    }, 1000);
  }

  // --- Interactive scripted:// & scriptable:// Action Protocol ---
  function stripJSExt(name) {
    return String(name || "").trim().replace(/\.js$/i, "").toLowerCase();
  }

  function parseScriptedURL(raw) {
    const trimmed = String(raw || "").trim();
    const schemeMatch = trimmed.match(/^(scripted|scriptable):\/\/+(.*)$/i);
    const scheme = schemeMatch ? schemeMatch[1].toLowerCase() : "scripted";
    const rest = schemeMatch ? schemeMatch[2] : trimmed;
    const qIdx = rest.indexOf("?");
    const rawPath = (qIdx >= 0 ? rest.slice(0, qIdx) : rest).replace(/^\/+|\/+$/g, "");
    const qStr = qIdx >= 0 ? rest.slice(qIdx + 1) : "";
    const sp = new URLSearchParams(qStr);
    const query = {};
    for (const [k, v] of sp.entries()) {
      query[k] = v;
    }

    let actionPath = rawPath.toLowerCase();
    let targetScript = "";
    if (scheme === "scriptable") {
      const segs = rawPath.split("/").filter(Boolean);
      const verb = (segs[0] || "").toLowerCase();
      actionPath = verb;
      if (segs.length > 1) {
        try {
          targetScript = decodeURIComponent(segs.slice(1).join("/"));
        } catch (_) {
          targetScript = segs.slice(1).join("/");
        }
      }
      if (!targetScript && query.scriptName) {
        targetScript = query.scriptName;
      }
    }
    return { scheme, actionPath, targetScript, query, raw: trimmed };
  }

  function executeScriptedAction(rawURL, sourceIdx) {
    const parsed = parseScriptedURL(rawURL);
    const fallbackIdx = sourceIdx >= 0 ? sourceIdx : activeIndex;
    const slot = cardSlots[fallbackIdx];
    const itemId = slot && slot.item ? slot.item.id : "";

    if (parsed.scheme === "scriptable") {
      if (parsed.actionPath === "run") {
        let targetSlot = slot;
        let targetIdx = fallbackIdx;
        if (parsed.targetScript) {
          const want = stripJSExt(parsed.targetScript);
          const curMatch = slot && slot.item && stripJSExt(slot.item.scriptName) === want;
          if (!curMatch) {
            const matchIdx = cardSlots.findIndex((s) => s.item && stripJSExt(s.item.scriptName) === want);
            if (matchIdx >= 0) {
              targetIdx = matchIdx;
              targetSlot = cardSlots[matchIdx];
              navigateToCard(matchIdx, true);
            } else if (!isPreview) {
              postNative({ type: "action", itemId, actionUrl: parsed.raw });
              return;
            }
          }
        }
        if (targetSlot) {
          runCardSlot(targetSlot, {
            actionParameter: parsed.query.action ?? parsed.query.actionParameter ?? "",
            actionQuery: parsed.query,
          });
        }
        return;
      }
      if (parsed.actionPath === "open" || parsed.actionPath === "add") {
        if (!isPreview) {
          postNative({ type: "action", itemId, actionUrl: parsed.raw });
        }
        return;
      }
    }

    switch (parsed.actionPath) {
      case "refresh":
        if (slot) runCardSlot(slot);
        break;
      case "refresh-all":
        if (isPreview) {
          cardSlots.forEach((s) => runCardSlot(s));
        } else {
          postNative({ type: "action", itemId, actionUrl: parsed.raw });
        }
        break;
      case "stack/next":
        stepCard(1, true);
        break;
      case "stack/prev":
        stepCard(-1, true);
        break;
      case "stack/goto": {
        let targetIdx = parseInt(parsed.query.index ?? "", 10);
        if (isNaN(targetIdx) && parsed.query.card) {
          const needle = parsed.query.card.toLowerCase();
          targetIdx = cardSlots.findIndex((s) =>
            String(s.item?.id || "").toLowerCase() === needle ||
            String(s.item?.label || "").toLowerCase() === needle
          );
        }
        if (!isNaN(targetIdx) && targetIdx >= 0 && targetIdx < cardSlots.length) {
          navigateToCard(targetIdx, true);
        }
        break;
      }
      case "stack/toggle-pause": {
        const sc = getStackConfig();
        if (sc) {
          if (isPreview) {
            sc.paused = !sc.paused;
            startRotationScheduler();
          } else {
            postNative({ type: "action", itemId, actionUrl: parsed.raw });
          }
        }
        break;
      }
      case "run":
        if (slot) {
          runCardSlot(slot, {
            actionParameter: parsed.query.action ?? parsed.query.actionParameter ?? "",
            actionQuery: parsed.query,
          });
        }
        break;
      case "manager":
      case "peek/dismiss":
        if (!isPreview) {
          postNative({ type: "action", itemId, actionUrl: parsed.raw });
        }
        break;
      default:
        if (slot && parsed.actionPath) {
          runCardSlot(slot, {
            actionParameter: parsed.query.action || parsed.actionPath,
            actionQuery: parsed.query,
          });
        }
    }
  }

  // --- Payload Loading & Lifecycle ---
  function normalizeCardsFromPayload(payload) {
    if (Array.isArray(payload.cards) && payload.cards.length > 0) {
      return payload.cards;
    }
    const w = payload.widget || {};
    return [{
      item: {
        id: "primary",
        label: w.name || "",
        scriptName: w.scriptName || "",
        widgetParameter: w.widgetParameter || "",
        enabled: true,
      },
      scriptSource: payload.scriptSource || "",
      scriptErr: payload.scriptErr || "",
    }];
  }

  function rebuildCardPool(cards, preserveIdx) {
    for (const s of cardSlots) clearSlotRetry(s);
    releaseMediaIn(stage);
    stage.innerHTML = "";
    cardSlots = [];

    stackViewport = document.createElement("div");
    stackViewport.className = "stack-viewport";
    stage.appendChild(stackViewport);

    cards.forEach((c) => {
      const wrapperEl = document.createElement("div");
      wrapperEl.className = "stack-card";
      wrapperEl.innerHTML = `<div id="loading-state"><div class="spinner"></div><span>Loading...</span></div>`;
      stackViewport.appendChild(wrapperEl);
      cardSlots.push({
        item: c.item,
        scriptSource: c.scriptSource || "",
        scriptErr: c.scriptErr || "",
        wrapperEl,
        dateEls: [],
        isRunning: false,
        hasRendered: false,
        errorCount: 0,
        retryTimer: null,
        relevance: 0,
      });
    });

    const w = currentPayload && currentPayload.widget;
    const savedIdx = w && w.stack ? Number(w.stack.activeIndex) || 0 : 0;
    const targetIdx = typeof preserveIdx === "number" ? preserveIdx : savedIdx;
    activeIndex = Math.max(0, Math.min(cardSlots.length - 1, targetIdx));
    positionCards(0, false);
    renderIndicator();
  }

  async function buildPreviewPayloadFromQuery() {
    const scriptName = params.get("script") || "";
    const sizeId = params.get("size") || "medium";
    const widgetParam = params.get("param") || "";
    const [stResp, scResp] = await Promise.all([
      fetch("/api/state", { headers: { "X-Scripted-Token": token } }),
      fetch(`/api/script?name=${encodeURIComponent(scriptName)}`, { headers: { "X-Scripted-Token": token } }),
    ]);
    const st = await stResp.json();
    const sc = await scResp.json();
    const spec = (st.sizeFormats || []).find((f) => f.id === sizeId) || { id: "medium", width: 360, height: 169, defaultPad: false };
    return {
      widget: {
        id: "preview",
        name: scriptName,
        scriptName,
        sizeFormat: spec.id,
        widgetParameter: widgetParam,
        locked: true,
      },
      spec,
      settings: st.settings || {},
      systemDark: st.systemDark !== false,
      isPad: Boolean(spec.defaultPad),
      screenWidth: 1920,
      screenHeight: 1080,
      screenScale: window.devicePixelRatio || 1,
      cards: [{
        item: { id: "primary", label: scriptName, scriptName, widgetParameter: widgetParam, enabled: true },
        scriptSource: sc.content || "",
        scriptErr: sc.error || "",
      }],
      sysinfo: st.sysinfo || null,
    };
  }

  async function loadAndRun() {
    if (isLoadingAll) return;
    isLoadingAll = true;

    try {
      let payload;
      if (isPreview) {
        payload = await buildPreviewPayloadFromQuery();
      } else {
        const resp = await fetch(`/api/widget/${encodeURIComponent(widgetId)}/payload`, {
          headers: { "X-Scripted-Token": token },
        });
        if (!resp.ok) {
          await drainResponse(resp);
          throw new Error(`Failed to load widget payload (HTTP ${resp.status})`);
        }
        payload = await resp.json();
      }

      currentPayload = payload;
      const spec = payload.spec || { width: 360, height: 169, id: "medium" };
      baseWidth = spec.width || 360;
      baseHeight = spec.height || 169;
      isLocked = isPreview || Boolean(payload.widget.locked) || Boolean(payload.settings && payload.settings.allWidgetsLocked);
      resizeLayer.classList.toggle("locked", isLocked);
      applyScale();

      const cards = normalizeCardsFromPayload(payload);
      delete payload.cards;
      delete payload.scriptSource;
      rebuildCardPool(cards);
      startRotationScheduler();

      await Promise.all(cardSlots.map((slot) => runCardSlot(slot)));

      // In smart mode, immediately check relevance priority right after cards execute
      const sc = getStackConfig();
      if (sc && sc.rotationMode === "smart" && cardSlots.length > 1) {
        const target = selectSmartNextIndex();
        if (target !== activeIndex && Number(cardSlots[target].relevance || 0) > 0) {
          navigateToCard(target, false);
        }
      }
    } catch (err) {
      const msg = String(err && (err.stack || err.message) ? (err.message || err.stack) : err);
      renderError("WIDGET ERROR", msg);
      await reportResult({ ok: false, durationMs: 0, error: msg });
    } finally {
      isLoadingAll = false;
    }
  }

  async function refreshSingleCard(itemId) {
    if (isPreview || isLoadingAll) return;
    const slot = cardSlots.find((s) => s.item && s.item.id === itemId);
    if (!slot) {
      loadAndRun();
      return;
    }
    try {
      const resp = await fetch(`/api/widget/${encodeURIComponent(widgetId)}/payload`, {
        headers: { "X-Scripted-Token": token },
      });
      if (!resp.ok) {
        await drainResponse(resp);
        return;
      }
      const payload = await resp.json();
      delete payload.cards;
      delete payload.scriptSource;
      currentPayload = payload;
      const freshCards = normalizeCardsFromPayload(payload);
      const freshMatch = freshCards.find((c) => c.item && c.item.id === itemId);
      if (!freshMatch) {
        loadAndRun();
        return;
      }
      slot.item = freshMatch.item;
      slot.scriptSource = freshMatch.scriptSource || "";
      slot.scriptErr = freshMatch.scriptErr || "";
      await runCardSlot(slot);
    } catch (_) {
      await runCardSlot(slot);
    }
  }

  async function syncConfigOnly() {
    if (isPreview) return;
    try {
      const resp = await fetch(`/api/widget/${encodeURIComponent(widgetId)}/payload`, {
        headers: { "X-Scripted-Token": token },
      });
      if (!resp.ok) {
        await drainResponse(resp);
        return;
      }
      const payload = await resp.json();
      delete payload.cards;
      delete payload.scriptSource;
      currentPayload = payload;
      isLocked = Boolean(payload.widget.locked) || Boolean(payload.settings && payload.settings.allWidgetsLocked);
      resizeLayer.classList.toggle("locked", isLocked);
      applyScale();
      positionCards(0, false);
      renderIndicator();
      startRotationScheduler();
    } catch (_) {}
  }

  // --- Live Manager Draft Preview Bridge (for Smart Stacks in Manager UI) ---
  let lastDraftScriptSig = "";
  async function applyPreviewDraft(draft) {
    if (!isPreview || !draft) return;
    try {
      const stResp = await fetch("/api/state", { headers: { "X-Scripted-Token": token } });
      const st = await stResp.json();
      const spec = (st.sizeFormats || []).find((f) => f.id === draft.sizeFormat) || { id: "medium", width: 360, height: 169, defaultPad: false };

      let items = [];
      if (draft.stack && Array.isArray(draft.stack.items) && draft.stack.items.length > 0) {
        items = draft.stack.items.filter((it) => it.enabled !== false);
        if (items.length === 0) items = [draft.stack.items[0]];
      } else {
        items = [{
          id: "primary",
          label: draft.name || draft.scriptName || "Preview",
          scriptName: draft.scriptName || "",
          widgetParameter: draft.widgetParameter || "",
          enabled: true,
        }];
      }

      const scriptSig = `${spec.id}::` + items.map((it) => `${it.id}:${it.scriptName}:${it.widgetParameter}`).join("|");
      baseWidth = spec.width || 360;
      baseHeight = spec.height || 169;
      isLocked = true;
      resizeLayer.classList.add("locked");
      applyScale();

      if (scriptSig === lastDraftScriptSig && currentPayload && cardSlots.length === items.length) {
        currentPayload.widget = draft;
        currentPayload.spec = spec;
        currentPayload.isPad = Boolean(spec.defaultPad);
        positionCards(0, false);
        renderIndicator();
        startRotationScheduler();
        return;
      }

      lastDraftScriptSig = scriptSig;
      const cards = await Promise.all(items.map(async (it) => {
        if (!it.scriptName) {
          return { item: it, scriptSource: "", scriptErr: "No script selected" };
        }
        const scResp = await fetch(`/api/script?name=${encodeURIComponent(it.scriptName)}`, {
          headers: { "X-Scripted-Token": token },
        });
        const sc = await scResp.json();
        return { item: it, scriptSource: sc.content || "", scriptErr: sc.error || "" };
      }));

      currentPayload = {
        widget: Object.assign({}, draft, { locked: true }),
        spec,
        settings: st.settings || {},
        systemDark: st.systemDark !== false,
        isPad: Boolean(spec.defaultPad),
        screenWidth: 1920,
        screenHeight: 1080,
        screenScale: window.devicePixelRatio || 1,
        cards,
        sysinfo: st.sysinfo || null,
      };
      rebuildCardPool(cards);
      startRotationScheduler();
      await Promise.all(cardSlots.map((slot) => runCardSlot(slot)));
    } catch (_) {}
  }

  if (isPreview) {
    window.addEventListener("message", (event) => {
      if (event && event.data && event.data.type === "preview:draft") {
        applyPreviewDraft(event.data.draft);
      }
    });
  }

  let highlightTimer = null;
  function handleHostMessage(data) {
    if (typeof data !== "string") return;
    if (data === "host:refresh") {
      loadAndRun();
    } else if (data === "host:refreshActive") {
      const slot = cardSlots[activeIndex];
      if (slot && slot.item && slot.item.id) refreshSingleCard(slot.item.id);
      else loadAndRun();
    } else if (data.startsWith("host:refreshCard:")) {
      refreshSingleCard(data.slice("host:refreshCard:".length));
    } else if (data === "host:syncConfig") {
      syncConfigOnly();
    } else if (data === "host:locked:1" || data === "host:locked:0") {
      if (!isPreview) {
        isLocked = data === "host:locked:1";
        resizeLayer.classList.toggle("locked", isLocked);
      }
    } else if (data === "host:stack:next") {
      stepCard(1, true);
    } else if (data === "host:stack:prev") {
      stepCard(-1, true);
    } else if (data.startsWith("host:stack:goto:")) {
      const idx = parseInt(data.slice("host:stack:goto:".length), 10);
      if (!isNaN(idx)) navigateToCard(idx, true);
    } else if (data.startsWith("host:action:")) {
      executeScriptedAction(data.slice("host:action:".length), activeIndex);
    } else if (data === "host:peek:on") {
      highlightRing.classList.add("peek");
    } else if (data === "host:peek:off") {
      highlightRing.classList.remove("peek");
    } else if (data === "host:snap:1" || data === "host:snap:0") {
      highlightRing.classList.toggle("snap", data === "host:snap:1");
    } else if (data.startsWith("host:dpi:")) {
      const scale = parseFloat(data.slice("host:dpi:".length));
      if (currentPayload && isFinite(scale) && scale > 0) {
        currentPayload.screenScale = scale;
        applyScale();
      }
    } else if (data === "host:theme:dark" || data === "host:theme:light") {
      if (currentPayload) {
        currentPayload.systemDark = data === "host:theme:dark";
        Promise.all(cardSlots.map((slot) => runCardSlot(slot)));
      }
    } else if (data.startsWith("host:highlight:")) {
      window.__scriptedHighlight(Number(data.slice("host:highlight:".length)));
    }
  }

  window.__scriptedRefresh = () => loadAndRun();
  window.__scriptedSyncConfig = () => syncConfigOnly();
  window.__scriptedHostMessage = handleHostMessage;
  window.__scriptedHighlight = (durationMs) => {
    const ms = Number(durationMs) > 0 ? Number(durationMs) : 5000;
    highlightRing.classList.add("pulse");
    clearTimeout(highlightTimer);
    highlightTimer = setTimeout(() => highlightRing.classList.remove("pulse"), ms);
  };

  if (window.chrome && window.chrome.webview && typeof window.chrome.webview.addEventListener === "function") {
    window.chrome.webview.addEventListener("message", (event) => {
      handleHostMessage(event && event.data);
    });
  }

  loadAndRun();
})();
