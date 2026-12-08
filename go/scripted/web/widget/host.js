// Scripted Widget Host — Executes Scriptable scripts, renders ListWidget trees,
// dynamically scales to window size while retaining chosen sizeFormat, and handles
// native borderless drag, resize, click actions, and right-click menus.
(function () {
  const params = new URLSearchParams(window.location.search);
  const widgetId = params.get("id") || "";
  const token = params.get("token") || "";
  const isPreview = params.get("preview") === "1";

  const stage = document.getElementById("stage");
  const resizeLayer = document.getElementById("resize-layer");
  const highlightRing = document.getElementById("highlight-ring");

  let baseWidth = 360;
  let baseHeight = 169;
  let isLocked = isPreview;
  let dateTickTimer = null;
  let activeDateEls = [];
  let isRunning = false;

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
    // Fallback over HTTP (e.g. non-WebView2 browser testing)
    const route = msg.type === "drag"
      ? `/api/widget/${encodeURIComponent(widgetId)}/drag`
      : msg.type === "resize"
      ? `/api/widget/${encodeURIComponent(widgetId)}/resize`
      : msg.type === "contextmenu"
      ? `/api/widget/${encodeURIComponent(widgetId)}/contextmenu`
      : `/api/widget/${encodeURIComponent(widgetId)}/click`;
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

  // --- Drag vs. Click Arbitration ---
  let dragStart = null;
  let dragTriggered = false;

  document.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || isPreview) return;
    if (e.target && e.target.classList && e.target.classList.contains("rz")) return;
    dragStart = { x: e.clientX, y: e.clientY, target: e.target };
    dragTriggered = false;
  });

  document.addEventListener("pointermove", (e) => {
    if (!dragStart || dragTriggered || isLocked || isPreview) return;
    const dx = e.clientX - dragStart.x;
    const dy = e.clientY - dragStart.y;
    if (Math.hypot(dx, dy) > 4) {
      dragTriggered = true;
      dragStart = null;
      postNative({ type: "drag" });
    }
  });

  document.addEventListener("pointerup", (e) => {
    if (e.button !== 0 || !dragStart || isPreview) return;
    const start = dragStart;
    dragStart = null;
    if (dragTriggered) {
      dragTriggered = false;
      return;
    }
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    if (Math.hypot(dx, dy) <= 5) {
      let elementUrl = "";
      let node = e.target;
      while (node && node !== document.body) {
        if (node.dataset && node.dataset.url) {
          elementUrl = node.dataset.url;
          break;
        }
        node = node.parentElement;
      }
      postNative({ type: "click", elementUrl });
    }
  });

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
      const ctx = c.getContext("2d", { willReadFrequently: true });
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

  function releaseStageMedia() {
    const imgs = stage.querySelectorAll("img");
    for (let i = 0; i < imgs.length; i++) {
      imgs[i].onload = null;
      imgs[i].onerror = null;
      imgs[i].src = "";
      imgs[i].removeAttribute("src");
    }
    const canvases = stage.querySelectorAll("canvas");
    for (let i = 0; i < canvases.length; i++) {
      canvases[i].width = 0;
      canvases[i].height = 0;
    }
  }

  function renderNode(node, parentDir) {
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
      activeDateEls.push({ el, date: node.date, style: node._dateStyle });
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
        const dom = renderNode(child, dir);
        if (dom) el.appendChild(dom);
      }
      return el;
    }

    return null;
  }

  function renderListWidget(widget) {
    if (dateTickTimer) {
      clearInterval(dateTickTimer);
      dateTickTimer = null;
    }
    activeDateEls = [];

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
      const dom = renderNode(child, "column");
      if (dom) root.appendChild(dom);
    }

    releaseStageMedia();
    stage.innerHTML = "";
    stage.appendChild(root);

    // Apply minimumScaleFactor shrinking after DOM layout
    requestAnimationFrame(() => {
      fitScaledText(root);
    });

    if (activeDateEls.length > 0) {
      dateTickTimer = setInterval(() => {
        for (const item of activeDateEls) {
          item.el.textContent = formatWidgetDate(item.date, item.style);
        }
      }, 1000);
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
    releaseStageMedia();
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

  async function loadAndRun() {
    if (isRunning) return;
    isRunning = true;
    const started = performance.now();

    try {
      let payload;
      if (isPreview) {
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
        payload = {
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
          scriptSource: sc.content || "",
          scriptErr: sc.error || "",
        };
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

      const spec = payload.spec || { width: 360, height: 169, id: "medium" };
      baseWidth = spec.width || 360;
      baseHeight = spec.height || 169;
      isLocked = isPreview || Boolean(payload.widget.locked) || Boolean(payload.settings && payload.settings.allWidgetsLocked);
      resizeLayer.classList.toggle("locked", isLocked);
      applyScale();

      if (payload.scriptErr) {
        renderError("SCRIPT NOT FOUND", payload.scriptErr);
        await reportResult({
          ok: false,
          durationMs: Math.round(performance.now() - started),
          error: payload.scriptErr,
        });
        return;
      }

      const env = window.ScriptedRuntime.createScriptableEnv({
        token,
        widgetId,
        widgetFamily: spec.id,
        widgetParameter: payload.widget.widgetParameter || null,
        isPad: payload.isPad,
        isDark: payload.systemDark,
        screenWidth: payload.screenWidth,
        screenHeight: payload.screenHeight,
        screenScale: payload.screenScale,
        scriptName: payload.widget.scriptName,
        sysinfo: payload.sysinfo || null,
        onLog: pushLog,
      });

      try {
        const result = await env.execute(payload.scriptSource);
        const elapsed = Math.round(performance.now() - started);

        if (!result || !result.widget) {
          const msg = "Script finished without calling Script.setWidget(widget).";
          renderError("NO WIDGET OUTPUT", msg);
          await reportResult({ ok: false, durationMs: elapsed, error: msg });
          return;
        }

        renderListWidget(result.widget);

        let refreshAfter = "";
        if (result.widget.refreshAfterDate instanceof Date && !isNaN(result.widget.refreshAfterDate.getTime())) {
          refreshAfter = result.widget.refreshAfterDate.toISOString();
        }
        await reportResult({
          ok: true,
          durationMs: elapsed,
          refreshAfter,
          scriptUrl: result.widget.url || "",
        });
      } finally {
        if (typeof env.dispose === "function") env.dispose();
      }
    } catch (err) {
      const msg = String(err && (err.stack || err.message) ? (err.message || err.stack) : err);
      renderError("SCRIPT ERROR", msg);
      await reportResult({
        ok: false,
        durationMs: Math.round(performance.now() - started),
        error: msg,
      });
    } finally {
      isRunning = false;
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
      isLocked = Boolean(payload.widget.locked) || Boolean(payload.settings && payload.settings.allWidgetsLocked);
      resizeLayer.classList.toggle("locked", isLocked);
      applyScale();
    } catch (_) {}
  }

  let highlightTimer = null;
  window.__scriptedRefresh = () => loadAndRun();
  window.__scriptedSyncConfig = () => syncConfigOnly();
  window.__scriptedHighlight = (durationMs) => {
    const ms = Number(durationMs) > 0 ? Number(durationMs) : 5000;
    highlightRing.classList.add("pulse");
    clearTimeout(highlightTimer);
    highlightTimer = setTimeout(() => highlightRing.classList.remove("pulse"), ms);
  };

  if (window.chrome && window.chrome.webview && typeof window.chrome.webview.addEventListener === "function") {
    window.chrome.webview.addEventListener("message", (event) => {
      const data = event && event.data;
      if (typeof data !== "string") return;
      if (data === "host:refresh") {
        loadAndRun();
      } else if (data === "host:syncConfig") {
        syncConfigOnly();
      } else if (data.startsWith("host:highlight:")) {
        window.__scriptedHighlight(Number(data.slice("host:highlight:".length)));
      }
    });
  }

  loadAndRun();
})();
