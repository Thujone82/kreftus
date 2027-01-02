// Scripted Manager Frontend
(function () {
  const token = new URLSearchParams(window.location.search).get("token") || "";

  let state = {
    widgets: [],
    statuses: {},
    scripts: [],
    settings: {},
    logs: [],
    sizeFormats: [],
    storageDir: "",
    scriptsDir: "",
    systemDark: true,
  };

  let activeTab = "widgets";
  let selectedWidgetId = null;
  let isCreatingWidget = false;
  let selectedSizeFormat = "medium";
  let selectedScriptName = "";
  let scriptDirty = false;
  let selectedStackCardIdx = 0;
  let draftStack = null;
  let toastTimer = null;

  const $ = (id) => document.getElementById(id);

  async function api(path, opts = {}) {
    const headers = Object.assign({ "X-Scripted-Token": token }, opts.headers || {});
    if (opts.body && typeof opts.body !== "string") {
      headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    const res = await fetch(path, Object.assign({}, opts, { headers }));
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    return data;
  }

  function showToast(msg) {
    const el = $("toast");
    el.textContent = msg;
    el.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove("show"), 2400);
  }

  function applyTheme() {
    const t = state.settings.theme || "dark";
    const dark = t === "dark" || (t === "system" && state.systemDark);
    document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
  }

  function switchTab(tab) {
    activeTab = tab;
    document.querySelectorAll(".tab").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.tab === tab);
    });
    document.querySelectorAll(".tab-panel").forEach((p) => {
      p.classList.toggle("active", p.id === `tab-${tab}`);
    });
  }

  async function fetchState() {
    state = await api("/api/state");
    applyTheme();
    renderAll();
  }

  function renderAll() {
    $("badge-widgets").textContent = String((state.widgets || []).length);
    $("badge-scripts").textContent = String((state.scripts || []).length);
    const errCount = (state.logs || []).filter((l) => l.level === "error").length;
    $("badge-logs").textContent = String(errCount > 0 ? errCount : (state.logs || []).length);

    const hideBtn = $("btn-toggle-hide");
    hideBtn.classList.toggle("active-toggle", Boolean(state.settings.allWidgetsHidden));
    hideBtn.title = state.settings.allWidgetsHidden ? "Show All Widgets" : "Hide All Widgets";

    const lockBtn = $("btn-toggle-lock");
    lockBtn.classList.toggle("active-toggle", Boolean(state.settings.allWidgetsLocked));
    lockBtn.textContent = state.settings.allWidgetsLocked ? "🔒" : "🔓";
    lockBtn.title = state.settings.allWidgetsLocked ? "Unlock All Widgets" : "Lock All Widgets";

    const peekBtn = $("btn-peek-widgets");
    if (peekBtn) {
      peekBtn.classList.toggle("active-toggle", Boolean(state.peekActive));
      const hk = (state.settings && state.settings.peekHotkey) || "Ctrl+Alt+W";
      peekBtn.title = state.peekActive ? "Exit Widget Peek" : `Peek All Widgets (${hk})`;
    }

    const updDot = $("tab-settings-dot");
    if (updDot) {
      updDot.classList.toggle("hidden", !(state.updateInfo && state.updateInfo.status === "update_available"));
    }

    renderWidgetList();
    renderSizeGrid();
    populateScriptDropdown();
    renderScriptList();
    renderLogs();
    renderSettings();

    if (!isCreatingWidget) {
      if (selectedWidgetId && !state.widgets.find((w) => w.id === selectedWidgetId)) {
        selectedWidgetId = state.widgets.length > 0 ? state.widgets[0].id : null;
      } else if (!selectedWidgetId && state.widgets.length > 0) {
        selectedWidgetId = state.widgets[0].id;
      }
      if (selectedWidgetId) {
        loadWidgetIntoForm(state.widgets.find((w) => w.id === selectedWidgetId), false);
      } else {
        $("widget-empty-detail").classList.remove("hidden");
        $("widget-form").classList.add("hidden");
      }
    }
  }

  function fmtRelativeTime(iso) {
    if (!iso) return "never";
    const diff = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
    if (diff < 5) return "just now";
    if (diff < 60) return `${diff}s ago`;
    if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
    return `${Math.floor(diff / 3600)}h ago`;
  }

  function renderWidgetList() {
    const list = $("widget-list");
    list.innerHTML = "";
    if (!state.widgets || state.widgets.length === 0) {
      list.innerHTML = `<div class="muted" style="padding:14px;text-align:center;">No widgets on desktop yet.<br>Click <strong>+ Add Widget</strong> to get started.</div>`;
      return;
    }

    for (const w of state.widgets) {
      const st = (state.statuses && state.statuses[w.id]) || { state: "idle" };
      const spec = (state.sizeFormats || []).find((f) => f.id === w.sizeFormat) || { shortLabel: "M" };
      const deskInfo = (state.virtualDesktops || []).find((d) => d.id && w.desktopId && d.id.toLowerCase() === w.desktopId.toLowerCase());
      const deskLabel = w.allDesktops ? "All Desktops" : (deskInfo ? deskInfo.name : "");
      const isStack = Boolean(w.stack && Array.isArray(w.stack.items) && w.stack.items.length > 0);
      const subScript = isStack
        ? `Stack (${w.stack.items.length} cards) · ${w.stack.items.map((it) => it.label || it.scriptName).join(", ")}`
        : w.scriptName;
      const card = document.createElement("div");
      card.className = "item-card" + (!isCreatingWidget && selectedWidgetId === w.id ? " selected" : "");
      card.innerHTML = `
        <div class="card-top">
          <span class="card-name">${esc(w.name)}</span>
          <span class="size-pill">${esc(spec.shortLabel)}${isStack ? ` · ${w.stack.items.length}` : ""}</span>
        </div>
        <div class="card-meta">
          <span class="status-dot ${esc(st.state || "idle")}"></span>
          <span>${esc(subScript)}</span>
        </div>
        <div class="card-desc">
          ${w.visible ? "" : "Hidden · "}${w.locked ? "Locked · " : ""}${deskLabel ? esc(deskLabel) + " · " : ""}${w.width}×${w.height} · ${st.lastRun ? "Updated " + fmtRelativeTime(st.lastRun) : "Pending"}
        </div>
      `;
      card.addEventListener("click", () => {
        isCreatingWidget = false;
        selectedWidgetId = w.id;
        renderWidgetList();
        loadWidgetIntoForm(w, true);
      });
      list.appendChild(card);
    }
  }

  function renderSizeGrid() {
    const grid = $("f-size-grid");
    grid.innerHTML = "";
    for (const sf of state.sizeFormats || []) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "size-option" + (selectedSizeFormat === sf.id ? " active" : "");
      btn.innerHTML = `<strong>${esc(sf.label)}</strong><span>${sf.width} × ${sf.height}</span>`;
      btn.addEventListener("click", () => {
        selectedSizeFormat = sf.id;
        renderSizeGrid();
        refreshWidgetPreview();
      });
      grid.appendChild(btn);
    }

    // Also populate script test preview size selector
    const sel = $("s-preview-size");
    const prevVal = sel.value || "medium";
    sel.innerHTML = "";
    for (const sf of state.sizeFormats || []) {
      const opt = document.createElement("option");
      opt.value = sf.id;
      opt.textContent = `${sf.label} (${sf.width}×${sf.height})`;
      sel.appendChild(opt);
    }
    sel.value = prevVal;
  }

  function populateScriptDropdown() {
    for (const id of ["f-script", "sc-script"]) {
      const sel = $(id);
      if (!sel) continue;
      const cur = sel.value;
      sel.innerHTML = "";
      for (const sc of state.scripts || []) {
        const opt = document.createElement("option");
        opt.value = sc.name;
        opt.textContent = sc.name;
        sel.appendChild(opt);
      }
      if (cur && (state.scripts || []).some((s) => s.name === cur)) {
        sel.value = cur;
      }
    }
  }

  function updateClickActionFields() {
    const t = $("f-click-type").value;
    $("click-url-box").classList.toggle("hidden", t !== "url");
    $("click-cmd-box").classList.toggle("hidden", t !== "command");
  }

  function updateRefreshFields() {
    const m = $("f-refresh-mode").value;
    $("refresh-sec-wrap").classList.toggle("hidden", m === "manual");
  }

  function cloneStack(st) {
    if (!st || !Array.isArray(st.items) || st.items.length === 0) return null;
    return {
      items: st.items.map((it) => Object.assign({}, it, { clickAction: Object.assign({ type: "refresh", preferScriptUrl: true }, it.clickAction || {}) })),
      activeIndex: Number(st.activeIndex) || 0,
      direction: st.direction || "vertical",
      rotationMode: st.rotationMode || "manual",
      rotateSeconds: Number(st.rotateSeconds) || 30,
      pauseOnHover: st.pauseOnHover !== false,
      pauseAfterManualSeconds: st.pauseAfterManualSeconds !== undefined ? Number(st.pauseAfterManualSeconds) : 60,
      wrapAround: st.wrapAround !== false,
      indicatorStyle: st.indicatorStyle || "auto",
      wheelScroll: st.wheelScroll !== false,
      paused: Boolean(st.paused),
    };
  }

  function updateStackClickActionFields() {
    const t = $("sc-click-type").value;
    $("sc-click-url-box").classList.toggle("hidden", t !== "url");
    $("sc-click-cmd-box").classList.toggle("hidden", t !== "command");
  }

  function updateStackRefreshFields() {
    const m = $("sc-refresh-mode").value;
    $("sc-refresh-sec-wrap").classList.toggle("hidden", m === "manual");
  }

  function saveCurrentStackCardEdits() {
    if (!draftStack || !draftStack.items[selectedStackCardIdx]) return;
    const it = draftStack.items[selectedStackCardIdx];
    it.label = $("sc-label").value.trim();
    it.scriptName = $("sc-script").value;
    it.widgetParameter = $("sc-param").value;
    it.scheduleStart = $("sc-win-start").value.trim();
    it.scheduleEnd = $("sc-win-end").value.trim();
    it.clickAction = {
      type: $("sc-click-type").value,
      url: $("sc-click-url").value.trim(),
      preferScriptUrl: $("sc-prefer-script-url").checked,
      command: $("sc-click-cmd").value.trim(),
      args: $("sc-click-args").value.trim(),
    };
    it.refreshMode = $("sc-refresh-mode").value;
    it.refreshSeconds = parseInt($("sc-refresh-sec").value, 10) || 600;
  }

  function renderStackEditor() {
    const isStack = Boolean(draftStack && Array.isArray(draftStack.items) && draftStack.items.length > 0);
    $("single-script-field").classList.toggle("hidden", isStack);
    $("single-card-fields").classList.toggle("hidden", isStack);
    $("stack-summary-field").classList.toggle("hidden", !isStack);
    $("stack-editor-section").classList.toggle("hidden", !isStack);
    if (!isStack) return;

    $("stack-mode-badge").textContent = `Smart Stack (${draftStack.items.length} cards)`;
    selectedStackCardIdx = Math.max(0, Math.min(draftStack.items.length - 1, selectedStackCardIdx));

    const list = $("stack-cards-list");
    list.innerHTML = "";
    draftStack.items.forEach((it, idx) => {
      const row = document.createElement("div");
      row.className = "stack-card-row" + (idx === selectedStackCardIdx ? " selected" : "");
      const winStr = it.scheduleStart && it.scheduleEnd ? ` · ${it.scheduleStart}–${it.scheduleEnd}` : "";
      row.innerHTML = `
        <input type="checkbox" class="sc-enable-chk" ${it.enabled !== false ? "checked" : ""} title="Enable card">
        <div class="stack-card-info">
          <div class="stack-card-title">${esc(it.label || it.scriptName || `Card ${idx + 1}`)}</div>
          <div class="stack-card-sub">${esc(it.scriptName || "No script")}${it.widgetParameter ? " · param: " + esc(it.widgetParameter) : ""}${esc(winStr)}</div>
        </div>
        <div class="stack-card-actions">
          <button type="button" class="btn-mini sc-up" title="Move up" ${idx === 0 ? "disabled" : ""}>↑</button>
          <button type="button" class="btn-mini sc-dn" title="Move down" ${idx === draftStack.items.length - 1 ? "disabled" : ""}>↓</button>
          <button type="button" class="btn-mini sc-del" title="Remove card" ${draftStack.items.length <= 1 ? "disabled" : ""}>✕</button>
        </div>
      `;
      row.querySelector(".sc-enable-chk").addEventListener("click", (ev) => {
        ev.stopPropagation();
        it.enabled = ev.target.checked;
        renderStackEditor();
        postPreviewDraft();
      });
      row.querySelector(".sc-up").addEventListener("click", (ev) => {
        ev.stopPropagation();
        if (idx <= 0) return;
        saveCurrentStackCardEdits();
        const tmp = draftStack.items[idx - 1];
        draftStack.items[idx - 1] = draftStack.items[idx];
        draftStack.items[idx] = tmp;
        selectedStackCardIdx = idx - 1;
        renderStackEditor();
        postPreviewDraft();
      });
      row.querySelector(".sc-dn").addEventListener("click", (ev) => {
        ev.stopPropagation();
        if (idx >= draftStack.items.length - 1) return;
        saveCurrentStackCardEdits();
        const tmp = draftStack.items[idx + 1];
        draftStack.items[idx + 1] = draftStack.items[idx];
        draftStack.items[idx] = tmp;
        selectedStackCardIdx = idx + 1;
        renderStackEditor();
        postPreviewDraft();
      });
      row.querySelector(".sc-del").addEventListener("click", (ev) => {
        ev.stopPropagation();
        if (draftStack.items.length <= 1) return;
        draftStack.items.splice(idx, 1);
        selectedStackCardIdx = Math.max(0, Math.min(draftStack.items.length - 1, selectedStackCardIdx));
        renderStackEditor();
        postPreviewDraft();
      });
      row.addEventListener("click", () => {
        saveCurrentStackCardEdits();
        selectedStackCardIdx = idx;
        renderStackEditor();
      });
      list.appendChild(row);
    });

    const card = draftStack.items[selectedStackCardIdx];
    const editor = $("stack-card-editor");
    if (card) {
      editor.classList.remove("hidden");
      $("sc-editor-title").textContent = `Editing Card ${selectedStackCardIdx + 1} of ${draftStack.items.length}`;
      $("sc-label").value = card.label || "";
      populateScriptDropdown();
      if (card.scriptName) $("sc-script").value = card.scriptName;
      $("sc-param").value = card.widgetParameter || "";
      $("sc-win-start").value = card.scheduleStart || "";
      $("sc-win-end").value = card.scheduleEnd || "";
      const cAct = card.clickAction || { type: "refresh", preferScriptUrl: true };
      $("sc-click-type").value = cAct.type || "refresh";
      $("sc-click-url").value = cAct.url || "";
      $("sc-prefer-script-url").checked = Boolean(cAct.preferScriptUrl);
      $("sc-click-cmd").value = cAct.command || "";
      $("sc-click-args").value = cAct.args || "";
      updateStackClickActionFields();
      $("sc-refresh-mode").value = card.refreshMode || "auto";
      $("sc-refresh-sec").value = String(card.refreshSeconds || 600);
      updateStackRefreshFields();
    } else {
      editor.classList.add("hidden");
    }

    $("st-direction").value = draftStack.direction || "vertical";
    $("st-rotation").value = draftStack.rotationMode || "manual";
    $("st-rotate-sec").value = String(draftStack.rotateSeconds || 30);
    $("st-cooldown").value = String(draftStack.pauseAfterManualSeconds !== undefined ? draftStack.pauseAfterManualSeconds : 60);
    $("st-indicator").value = draftStack.indicatorStyle || "auto";
    $("st-pause-hover").checked = draftStack.pauseOnHover !== false;
    $("st-wrap").checked = draftStack.wrapAround !== false;
    $("st-wheel").checked = draftStack.wheelScroll !== false;
  }

  function buildWidgetDraftPayload() {
    const existing = !isCreatingWidget && selectedWidgetId ? state.widgets.find((w) => w.id === selectedWidgetId) : null;
    if (draftStack) {
      saveCurrentStackCardEdits();
      draftStack.direction = $("st-direction").value;
      draftStack.rotationMode = $("st-rotation").value;
      draftStack.rotateSeconds = parseInt($("st-rotate-sec").value, 10) || 30;
      draftStack.pauseAfterManualSeconds = parseInt($("st-cooldown").value, 10);
      if (isNaN(draftStack.pauseAfterManualSeconds)) draftStack.pauseAfterManualSeconds = 60;
      draftStack.indicatorStyle = $("st-indicator").value;
      draftStack.pauseOnHover = $("st-pause-hover").checked;
      draftStack.wrapAround = $("st-wrap").checked;
      draftStack.wheelScroll = $("st-wheel").checked;
    }

    const firstCard = draftStack && draftStack.items && draftStack.items[0];
    return Object.assign({}, existing || {}, {
      id: existing ? existing.id : "",
      name: $("f-name").value.trim(),
      scriptName: firstCard ? firstCard.scriptName : $("f-script").value,
      sizeFormat: selectedSizeFormat,
      widgetParameter: firstCard ? firstCard.widgetParameter : $("f-param").value,
      clickAction: firstCard ? firstCard.clickAction : {
        type: $("f-click-type").value,
        url: $("f-click-url").value.trim(),
        preferScriptUrl: $("f-prefer-script-url").checked,
        command: $("f-click-cmd").value.trim(),
        args: $("f-click-args").value.trim(),
      },
      refreshMode: firstCard ? firstCard.refreshMode : $("f-refresh-mode").value,
      refreshSeconds: firstCard ? firstCard.refreshSeconds : (parseInt($("f-refresh-sec").value, 10) || 600),
      stack: draftStack ? cloneStack(draftStack) : null,
      zOrder: $("f-zorder").value,
      cornerStyle: $("f-corners").value,
      opacity: (parseInt($("f-opacity").value, 10) || 100) / 100,
      lockAspectRatio: $("f-lock-aspect").checked,
      locked: $("f-locked").checked,
      clickThrough: $("f-click-through").checked,
      allDesktops: $("f-all-desktops").checked,
      visible: $("f-visible").checked,
    });
  }

  let previewFrameReady = false;
  function postPreviewDraft() {
    const frame = $("widget-preview-frame");
    updatePreviewScaleLabel($("widget-preview-stage"), $("preview-dims"), selectedSizeFormat);
    const draft = buildWidgetDraftPayload();
    if (!draft.scriptName && !(draft.stack && draft.stack.items && draft.stack.items.length > 0)) return;
    if (!previewFrameReady || !frame.contentWindow || !frame.src || frame.src === "about:blank") {
      const refScript = draft.scriptName || (draft.stack && draft.stack.items[0] && draft.stack.items[0].scriptName) || "";
      if (!refScript) return;
      frame.onload = () => {
        previewFrameReady = true;
        if (frame.contentWindow) {
          frame.contentWindow.postMessage({ type: "preview:draft", draft: buildWidgetDraftPayload() }, "*");
        }
      };
      frame.src = `/widget/?preview=1&script=${encodeURIComponent(refScript)}&size=${encodeURIComponent(selectedSizeFormat)}&param=${encodeURIComponent(draft.widgetParameter || "")}&token=${encodeURIComponent(token)}&_=${Date.now()}`;
      return;
    }
    frame.contentWindow.postMessage({ type: "preview:draft", draft }, "*");
  }

  let lastLoadedWidgetSnapshot = "";

  function loadWidgetIntoForm(w, forceReloadPreview) {
    if (!w) return;
    $("widget-empty-detail").classList.add("hidden");
    $("widget-form").classList.remove("hidden");

    const st = (state.statuses && state.statuses[w.id]) || {};
    $("editor-heading").textContent = isCreatingWidget ? "Add Desktop Widget" : w.name;
    $("editor-status-line").textContent = isCreatingWidget
      ? "Configure your new borderless Scriptable widget or Smart Stack"
      : st.lastError
      ? `Error: ${st.lastError}`
      : st.lastRun
      ? `Last run ${fmtRelativeTime(st.lastRun)} (${st.lastDurationMs || 0}ms)`
      : "Ready";

    $("btn-w-center").classList.toggle("hidden", isCreatingWidget);
    $("btn-w-focus").classList.toggle("hidden", isCreatingWidget);
    $("btn-w-refresh").classList.toggle("hidden", isCreatingWidget);
    $("btn-w-dup").classList.toggle("hidden", isCreatingWidget);
    $("btn-w-delete").classList.toggle("hidden", isCreatingWidget);
    $("btn-w-reset-size").classList.toggle("hidden", isCreatingWidget);
    $("btn-w-save").textContent = isCreatingWidget ? "Add to Desktop" : "Save & Apply";

    // Avoid wiping unsaved edits when background status SSE ticks
    const key = isCreatingWidget ? "__new__" : `${w.id}:${w.modified}:${w.width}x${w.height}`;
    if (!forceReloadPreview && lastLoadedWidgetSnapshot === key) {
      $("f-cur-geom").textContent = `${w.width} × ${w.height} @ (${w.x}, ${w.y})`;
      return;
    }
    lastLoadedWidgetSnapshot = key;

    $("f-name").value = w.name || "";
    populateScriptDropdown();
    if (w.scriptName) $("f-script").value = w.scriptName;
    selectedSizeFormat = w.sizeFormat || "medium";
    renderSizeGrid();

    draftStack = cloneStack(w.stack);
    selectedStackCardIdx = 0;
    renderStackEditor();

    const act = w.clickAction || { type: "refresh" };
    $("f-click-type").value = act.type || "refresh";
    $("f-click-url").value = act.url || "";
    $("f-prefer-script-url").checked = Boolean(act.preferScriptUrl);
    $("f-click-cmd").value = act.command || "";
    $("f-click-args").value = act.args || "";
    updateClickActionFields();

    $("f-param").value = w.widgetParameter || "";
    $("f-refresh-mode").value = w.refreshMode || "auto";
    $("f-refresh-sec").value = String(w.refreshSeconds || 600);
    updateRefreshFields();

    $("f-zorder").value = w.zOrder || "desktop";
    $("f-corners").value = w.cornerStyle || "auto";
    const opPct = Math.round((w.opacity || 1) * 100);
    $("f-opacity").value = String(opPct);
    $("f-opacity-val").textContent = `${opPct}%`;
    $("f-cur-geom").textContent = isCreatingWidget ? "Auto (100%)" : `${w.width} × ${w.height} @ (${w.x}, ${w.y})`;

    $("f-lock-aspect").checked = w.lockAspectRatio !== false;
    $("f-locked").checked = Boolean(w.locked);
    $("f-click-through").checked = Boolean(w.clickThrough);
    $("f-all-desktops").checked = Boolean(w.allDesktops);
    $("f-visible").checked = w.visible !== false;

    if (forceReloadPreview) {
      previewFrameReady = false;
      refreshWidgetPreview();
    }
  }

  function refreshWidgetPreview() {
    postPreviewDraft();
  }

  function startAddWidget(prefillScript) {
    switchTab("widgets");
    isCreatingWidget = true;
    selectedWidgetId = null;
    lastLoadedWidgetSnapshot = "";
    const script = prefillScript || (state.scripts[0] ? state.scripts[0].name : "");
    const defaultName = script ? script.replace(/\.js$/i, "") : "New Widget";
    renderWidgetList();
    loadWidgetIntoForm({
      id: "",
      name: defaultName,
      scriptName: script,
      sizeFormat: "medium",
      widgetParameter: "",
      clickAction: { type: "refresh", preferScriptUrl: true },
      refreshMode: "auto",
      refreshSeconds: state.settings.defaultRefreshSeconds || 600,
      lockAspectRatio: true,
      locked: false,
      visible: true,
      zOrder: "desktop",
      opacity: 1.0,
      cornerStyle: "auto",
    }, true);
  }

  async function saveWidgetForm(e) {
    e.preventDefault();
    const existing = !isCreatingWidget && selectedWidgetId ? state.widgets.find((w) => w.id === selectedWidgetId) : null;
    const payload = buildWidgetDraftPayload();

    if (!payload.scriptName && !(payload.stack && payload.stack.items && payload.stack.items.length > 0)) {
      showToast("Please select or import a Scriptable script first.");
      return;
    }

    try {
      const saved = await api("/api/widgets", { method: "POST", body: payload });
      isCreatingWidget = false;
      selectedWidgetId = saved.id;
      lastLoadedWidgetSnapshot = "";
      await fetchState();
      showToast(existing ? "Widget updated" : "Widget added to desktop");
    } catch (err) {
      showToast(`Error: ${err.message}`);
    }
  }

  // --- Script Library ---
  function renderScriptList() {
    const list = $("script-list");
    list.innerHTML = "";
    for (const sc of state.scripts || []) {
      const card = document.createElement("div");
      card.className = "item-card" + (selectedScriptName === sc.name ? " selected" : "");
      const kb = sc.size < 1024 ? `${sc.size} B` : `${(sc.size / 1024).toFixed(1)} KB`;
      card.innerHTML = `
        <div class="card-top">
          <span class="card-name">${esc(sc.name)}</span>
          <span class="muted" style="font-size:11px;">${kb}</span>
        </div>
        ${sc.description ? `<div class="card-desc">${esc(sc.description)}</div>` : ""}
      `;
      card.addEventListener("click", () => loadScriptIntoEditor(sc.name));
      list.appendChild(card);
    }

    if (!selectedScriptName && state.scripts && state.scripts.length > 0) {
      loadScriptIntoEditor(state.scripts[0].name);
    }
  }

  let editorErrorLine = 0;

  function renderEditorGutter() {
    const code = $("s-code");
    const gutter = $("s-gutter");
    if (!code || !gutter) return;
    const count = Math.max(1, code.value.split("\n").length);
    const lines = [];
    for (let i = 1; i <= count; i++) {
      if (i === editorErrorLine) {
        lines.push(`<span class="gutter-err">${i}</span>`);
      } else {
        lines.push(String(i));
      }
    }
    gutter.innerHTML = lines.join("\n");
    gutter.scrollTop = code.scrollTop;
  }

  function clearPreviewErrorBanner() {
    editorErrorLine = 0;
    const bar = $("s-preview-err-bar");
    if (bar) {
      bar.classList.add("hidden");
      bar.textContent = "";
    }
    renderEditorGutter();
  }

  function jumpEditorToLine(lineNum) {
    const code = $("s-code");
    if (!code || !lineNum || lineNum < 1) return;
    const parts = code.value.split("\n");
    const idx = Math.min(parts.length - 1, lineNum - 1);
    let pos = 0;
    for (let i = 0; i < idx; i++) pos += parts[i].length + 1;
    code.focus();
    code.setSelectionRange(pos, pos + parts[idx].length);
    const lineH = 12.5 * 1.5;
    code.scrollTop = Math.max(0, (idx - 3) * lineH);
    $("s-gutter").scrollTop = code.scrollTop;
  }

  async function loadScriptIntoEditor(name) {
    try {
      const res = await api(`/api/script?name=${encodeURIComponent(name)}`);
      selectedScriptName = name;
      $("s-name").value = name;
      $("s-code").value = res.content || "";
      scriptDirty = false;
      $("s-dirty-flag").textContent = "";
      clearPreviewErrorBanner();
      renderEditorGutter();
      renderScriptList();
    } catch (err) {
      showToast(`Unable to open script: ${err.message}`);
    }
  }

  async function saveCurrentScript() {
    const name = $("s-name").value.trim();
    const content = $("s-code").value;
    if (!name) {
      showToast("Enter a script filename (e.g. weather.js)");
      return null;
    }
    try {
      const res = await api("/api/scripts", { method: "POST", body: { name, content } });
      selectedScriptName = res.name;
      $("s-name").value = res.name;
      scriptDirty = false;
      $("s-dirty-flag").textContent = "";
      await fetchState();
      showToast(`Saved ${res.name}`);
      return res.name;
    } catch (err) {
      showToast(`Save failed: ${err.message}`);
      return null;
    }
  }

  function getFilteredLogs() {
    const filter = $("log-filter").value;
    const srcFilter = $("log-source-filter") ? $("log-source-filter").value : "all";
    const query = $("log-search") ? $("log-search").value.trim().toLowerCase() : "";
    return (state.logs || []).filter((l) => {
      if (filter === "error" && l.level !== "error") return false;
      if (filter === "warn" && l.level !== "error" && l.level !== "warn") return false;
      if (srcFilter !== "all" && String(l.source || "") !== srcFilter) return false;
      if (query && !(`${l.source} ${l.level} ${l.message}`.toLowerCase().includes(query))) return false;
      return true;
    });
  }

  function renderLogs() {
    const srcSel = $("log-source-filter");
    if (srcSel) {
      const prev = srcSel.value || "all";
      const sources = new Set();
      for (const l of state.logs || []) {
        if (l.source) sources.add(String(l.source));
      }
      for (const w of state.widgets || []) {
        if (w.name) sources.add(String(w.name));
      }
      const sorted = Array.from(sources).sort((a, b) => a.localeCompare(b));
      srcSel.innerHTML = `<option value="all">All Sources</option>` + sorted.map((s) => `<option value="${esc(s)}">${esc(s)}</option>`).join("");
      if (sorted.includes(prev)) srcSel.value = prev;
    }

    const container = $("log-list");
    const logs = getFilteredLogs();
    if (logs.length === 0) {
      container.innerHTML = `<div class="muted" style="padding:24px;text-align:center;">No matching console logs.</div>`;
      return;
    }
    container.innerHTML = logs.map((l) => {
      const ts = new Date(l.time).toLocaleTimeString();
      return `<div class="log-row ${esc(l.level)}">
        <span class="log-time">${esc(ts)}</span>
        <span class="log-src">[${esc(l.source)}]</span>
        <span class="log-msg">${esc(l.message)}</span>
      </div>`;
    }).join("");
  }

  function fmtShortDate(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return "";
    return d.toLocaleDateString([], { month: "short", day: "numeric", year: "numeric" });
  }

  let updateDownloadUrl = "https://kreft.us/go/scripted/bin/win/x64/scripted.exe";
  let updateProjectUrl = "https://kreft.us/scripted/";

  function syncPeekPresetUI(hk) {
    const preset = $("set-peek-preset");
    const input = $("set-peek-hotkey");
    if (!preset || !input) return;
    const opts = ["Ctrl+Alt+W", "Ctrl+Shift+W", "Alt+Space", "Win+Alt+W", ""];
    const match = opts.find((o) => o.toLowerCase() === String(hk || "").trim().toLowerCase());
    if (match !== undefined) {
      preset.value = match;
    } else {
      preset.value = "__custom__";
    }
    input.value = hk || "";
  }

  function renderProfiles() {
    const list = $("profile-list");
    if (!list) return;
    const profiles = state.profiles || [];
    const activeId = (state.settings && state.settings.activeProfile) || "";
    if (profiles.length === 0) {
      list.innerHTML = `<div class="muted" style="font-size:12px;">No saved profiles yet. Arrange your desktop widgets and save a layout above.</div>`;
      return;
    }
    list.innerHTML = "";
    for (const p of profiles) {
      const row = document.createElement("div");
      row.className = "profile-row";
      const isAct = p.id === activeId;
      const wCount = Array.isArray(p.widgets) ? p.widgets.length : 0;
      row.innerHTML = `
        <div class="profile-meta">
          <strong>${esc(p.name)}</strong>
          <span class="muted">${wCount} widget${wCount === 1 ? "" : "s"}</span>
          ${isAct ? `<span class="profile-active-tag">Active</span>` : ""}
        </div>
        <div class="inline-row">
          <button type="button" class="btn-mini btn-accent prof-load">Load</button>
          <button type="button" class="btn-mini prof-save" title="Overwrite this profile with current widgets">Overwrite</button>
          <button type="button" class="btn-mini prof-del" title="Delete profile">✕</button>
        </div>
      `;
      row.querySelector(".prof-load").addEventListener("click", async () => {
        try {
          await api("/api/profiles/switch", { method: "POST", body: { id: p.id } });
          selectedWidgetId = null;
          lastLoadedWidgetSnapshot = "";
          await fetchState();
          showToast(`Loaded profile "${p.name}"`);
        } catch (err) {
          showToast(`Switch failed: ${err.message}`);
        }
      });
      row.querySelector(".prof-save").addEventListener("click", async () => {
        try {
          await api("/api/profiles", { method: "POST", body: { name: p.name } });
          await fetchState();
          showToast(`Updated profile "${p.name}"`);
        } catch (err) {
          showToast(`Save failed: ${err.message}`);
        }
      });
      row.querySelector(".prof-del").addEventListener("click", async () => {
        await api(`/api/profiles/${encodeURIComponent(p.id)}`, { method: "DELETE" });
        await fetchState();
        showToast(`Deleted profile "${p.name}"`);
      });
      list.appendChild(row);
    }
  }

  function applyUpdateResultUI(res, withToast) {
    if (!res) return;
    const pill = $("upd-pill");
    const detail = $("upd-detail");
    const dlBtn = $("btn-download-update");
    const instBtn = $("btn-install-update");

    if (res.downloadUrl) updateDownloadUrl = res.downloadUrl;
    if (res.projectUrl) updateProjectUrl = res.projectUrl;

    const latestSha = res.latestCommit ? res.latestCommit.slice(0, 7) : "";
    const latestDt = fmtShortDate(res.latestDate);
    const latestVer = res.latestVersion ? `v${String(res.latestVersion).replace(/^v/i, "")}` : "";
    const latestPrimary = latestVer || latestSha;
    if (latestPrimary) {
      $("upd-latest-info").textContent = latestDt ? `${latestPrimary} · ${latestDt}` : latestPrimary;
    }

    const notesHTML = Array.isArray(res.releaseNotes) && res.releaseNotes.length > 0
      ? `<ul class="modal-list" style="margin-top:6px;">${res.releaseNotes.map((n) => `<li>${esc(n)}</li>`).join("")}</ul>`
      : "";

    pill.className = `update-pill ${res.status || "error"}`;
    if (res.status === "up_to_date") {
      pill.textContent = "Up to date";
      dlBtn.classList.add("hidden");
      instBtn.classList.add("hidden");
      if (res.latestMessage || notesHTML) {
        detail.innerHTML = `${res.latestMessage ? esc(`Latest: ${res.latestMessage}`) : ""}${notesHTML}`;
        detail.classList.remove("hidden");
      }
      if (withToast) showToast("Scripted is up to date");
    } else if (res.status === "update_available") {
      pill.textContent = "Update available";
      dlBtn.classList.remove("hidden");
      instBtn.classList.toggle("hidden", !res.canSelfUpdate);
      const heading = latestVer && res.latestMessage
        ? `New version ${latestVer} available: ${res.latestMessage}`
        : latestVer
        ? `New version ${latestVer} is available on kreft.us.`
        : res.latestMessage
        ? `New build available: ${res.latestMessage}`
        : "A newer build is available on kreft.us.";
      detail.innerHTML = esc(heading) + notesHTML;
      detail.classList.remove("hidden");
      if (withToast) showToast("Update available");
    } else if (res.status === "dev") {
      pill.textContent = "Dev build";
      dlBtn.classList.remove("hidden");
      instBtn.classList.add("hidden");
      if (res.latestMessage || notesHTML) {
        detail.innerHTML = esc(res.latestMessage ? `Development build · Latest published: ${res.latestMessage}` : "Development build") + notesHTML;
        detail.classList.remove("hidden");
      }
    } else {
      pill.textContent = "Check failed";
      dlBtn.classList.add("hidden");
      instBtn.classList.add("hidden");
      detail.textContent = res.error || "Unable to reach update server.";
      detail.classList.remove("hidden");
    }
  }

  let modalConfirmFn = null;
  function openModal({ title, bodyHTML, confirmLabel = "Confirm", confirmClass = "btn-danger", onConfirm }) {
    $("modal-title").textContent = title || "Confirm";
    $("modal-body").innerHTML = bodyHTML || "";
    const btn = $("btn-modal-confirm");
    btn.textContent = confirmLabel;
    btn.className = `btn ${confirmClass}`;
    modalConfirmFn = onConfirm || null;
    $("app-modal").classList.remove("hidden");
  }
  function closeModal() {
    $("app-modal").classList.add("hidden");
    modalConfirmFn = null;
  }

  async function renderKeychainKeys() {
    const list = $("keychain-list");
    if (!list) return;
    try {
      const res = await api("/api/keychain/keys");
      const keys = res.keys || [];
      if (keys.length === 0) {
        list.innerHTML = `<div class="muted" style="font-size:12px;">No secrets stored yet.</div>`;
        return;
      }
      list.innerHTML = "";
      for (const k of keys) {
        const row = document.createElement("div");
        row.className = "profile-row";
        row.innerHTML = `
          <div class="profile-meta"><strong><code>${esc(k)}</code></strong><span class="muted">encrypted</span></div>
          <div class="inline-row">
            <button type="button" class="btn-mini kc-edit" title="Replace value">Replace</button>
            <button type="button" class="btn-mini kc-del" title="Delete key">✕</button>
          </div>
        `;
        row.querySelector(".kc-edit").addEventListener("click", () => {
          $("kc-key").value = k;
          $("kc-val").value = "";
          $("kc-val").focus();
        });
        row.querySelector(".kc-del").addEventListener("click", async () => {
          await api("/api/keychain", { method: "POST", body: { op: "remove", key: k } });
          showToast(`Removed Keychain key "${k}"`);
          renderKeychainKeys();
        });
        list.appendChild(row);
      }
    } catch (_) {}
  }

  function renderSettings() {
    const s = state.settings || {};
    $("set-theme").value = s.theme || "dark";
    $("set-snap").value = String(s.snapGrid || 0);
    $("set-magnetic-snap").checked = s.magneticSnap !== false;
    $("set-auto-update").checked = s.autoCheckUpdates !== false;
    $("set-script-timeout").value = String(s.scriptTimeoutSeconds || 45);
    syncPeekPresetUI(s.peekHotkey || "");
    $("set-autostart").checked = Boolean(s.startWithWindows);
    $("set-minimized").checked = Boolean(s.startMinimized);
    $("set-storage-dir").textContent = state.storageDir || "";
    renderProfiles();
    renderKeychainKeys();

    const arch = state.buildArch || "win";
    $("upd-current-ver").textContent = `v${state.appVersion || "1.3.1"} (${arch})`;
    const rawSha = (state.buildCommit || "dev").trim();
    const shortSha = rawSha === "dev" ? "dev" : rawSha.slice(0, 7);
    const bt = fmtShortDate(state.buildTime);
    $("upd-build-info").textContent = bt ? `${shortSha} · ${bt}` : shortSha;
    updateDownloadUrl = arch === "386"
      ? "https://kreft.us/go/scripted/bin/win/x86/scripted.exe"
      : "https://kreft.us/go/scripted/bin/win/x64/scripted.exe";
    if (state.updateInfo) {
      applyUpdateResultUI(state.updateInfo, false);
    }
  }

  function esc(s) {
    return String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  // --- Wire Events ---
  document.querySelectorAll(".tab").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.dataset.tab));
  });

  $("btn-add-widget").addEventListener("click", () => startAddWidget());
  $("btn-empty-add").addEventListener("click", () => startAddWidget());
  $("widget-form").addEventListener("submit", saveWidgetForm);
  $("btn-w-cancel").addEventListener("click", () => {
    isCreatingWidget = false;
    lastLoadedWidgetSnapshot = "";
    renderAll();
  });

  $("f-script").addEventListener("change", () => {
    if (isCreatingWidget) {
      $("f-name").value = $("f-script").value.replace(/\.js$/i, "");
    }
    refreshWidgetPreview();
  });
  $("f-param").addEventListener("change", refreshWidgetPreview);
  $("btn-preview-reload").addEventListener("click", refreshWidgetPreview);
  $("f-click-type").addEventListener("change", updateClickActionFields);
  $("f-refresh-mode").addEventListener("change", updateRefreshFields);
  $("f-opacity").addEventListener("input", () => {
    $("f-opacity-val").textContent = `${$("f-opacity").value}%`;
  });

  $("btn-test-cmd").addEventListener("click", async () => {
    try {
      await api("/api/test-command", {
        method: "POST",
        body: { command: $("f-click-cmd").value, args: $("f-click-args").value },
      });
      showToast("Command launched");
    } catch (err) {
      showToast(`Command failed: ${err.message}`);
    }
  });

  $("btn-w-refresh").addEventListener("click", async () => {
    if (!selectedWidgetId) return;
    await api(`/api/widget/${encodeURIComponent(selectedWidgetId)}/refresh`, { method: "POST" });
    refreshWidgetPreview();
    showToast("Refreshing widget...");
  });

  $("btn-w-center").addEventListener("click", async () => {
    if (!selectedWidgetId) return;
    await api(`/api/widget/${encodeURIComponent(selectedWidgetId)}/center`, { method: "POST" });
    lastLoadedWidgetSnapshot = "";
    await fetchState();
    showToast("Widget centered on active desktop");
  });

  $("btn-w-focus").addEventListener("click", async () => {
    if (!selectedWidgetId) return;
    await api(`/api/widget/${encodeURIComponent(selectedWidgetId)}/focus`, { method: "POST" });
  });

  $("btn-w-dup").addEventListener("click", async () => {
    if (!selectedWidgetId) return;
    const dup = await api(`/api/widget/${encodeURIComponent(selectedWidgetId)}/duplicate`, { method: "POST" });
    selectedWidgetId = dup.id;
    lastLoadedWidgetSnapshot = "";
    await fetchState();
    showToast("Widget duplicated");
  });

  $("btn-w-reset-size").addEventListener("click", async () => {
    if (!selectedWidgetId) return;
    await api(`/api/widget/${encodeURIComponent(selectedWidgetId)}/reset-size`, { method: "POST" });
    lastLoadedWidgetSnapshot = "";
    await fetchState();
    showToast("Size reset to 100%");
  });

  $("btn-w-delete").addEventListener("click", async () => {
    if (!selectedWidgetId) return;
    await api(`/api/widget/${encodeURIComponent(selectedWidgetId)}`, { method: "DELETE" });
    selectedWidgetId = null;
    lastLoadedWidgetSnapshot = "";
    await fetchState();
    showToast("Widget removed");
  });

  $("btn-refresh-all").addEventListener("click", async () => {
    await api("/api/widgets/refresh-all", { method: "POST" });
    showToast("Refreshing all widgets");
  });

  $("btn-toggle-hide").addEventListener("click", async () => {
    await api("/api/widgets/toggle-hide-all", { method: "POST" });
    await fetchState();
  });

  $("btn-toggle-lock").addEventListener("click", async () => {
    await api("/api/widgets/toggle-lock-all", { method: "POST" });
    await fetchState();
  });

  $("btn-peek-widgets").addEventListener("click", async () => {
    await api("/api/peek/toggle", { method: "POST" });
    await fetchState();
  });

  // --- Smart Stack Editor Events ---
  $("btn-promote-stack").addEventListener("click", () => {
    const primaryScript = $("f-script").value || (state.scripts[0] ? state.scripts[0].name : "");
    const secondScript = (state.scripts || []).find((s) => s.name !== primaryScript)?.name || primaryScript;
    const baseName = $("f-name").value.trim() || primaryScript.replace(/\.js$/i, "");
    draftStack = {
      items: [
        {
          id: "c" + Date.now().toString(36) + "a",
          label: baseName,
          scriptName: primaryScript,
          widgetParameter: $("f-param").value,
          clickAction: {
            type: $("f-click-type").value || "refresh",
            url: $("f-click-url").value.trim(),
            preferScriptUrl: $("f-prefer-script-url").checked,
            command: $("f-click-cmd").value.trim(),
            args: $("f-click-args").value.trim(),
          },
          refreshMode: $("f-refresh-mode").value || "auto",
          refreshSeconds: parseInt($("f-refresh-sec").value, 10) || 600,
          enabled: true,
        },
        {
          id: "c" + Date.now().toString(36) + "b",
          label: secondScript ? secondScript.replace(/\.js$/i, "") : "Card 2",
          scriptName: secondScript,
          widgetParameter: "",
          clickAction: { type: "refresh", preferScriptUrl: true },
          refreshMode: "auto",
          refreshSeconds: state.settings.defaultRefreshSeconds || 600,
          enabled: true,
        },
      ],
      activeIndex: 0,
      direction: "vertical",
      rotationMode: "manual",
      rotateSeconds: 30,
      pauseOnHover: true,
      pauseAfterManualSeconds: 60,
      wrapAround: true,
      indicatorStyle: "auto",
      wheelScroll: true,
      paused: false,
    };
    selectedStackCardIdx = 1;
    renderStackEditor();
    postPreviewDraft();
  });

  $("btn-stack-flatten").addEventListener("click", () => {
    if (!draftStack || !draftStack.items || draftStack.items.length === 0) return;
    saveCurrentStackCardEdits();
    const keep = draftStack.items[selectedStackCardIdx] || draftStack.items[0];
    draftStack = null;
    if (keep) {
      $("f-script").value = keep.scriptName || "";
      $("f-param").value = keep.widgetParameter || "";
      const act = keep.clickAction || { type: "refresh" };
      $("f-click-type").value = act.type || "refresh";
      $("f-click-url").value = act.url || "";
      $("f-prefer-script-url").checked = Boolean(act.preferScriptUrl);
      $("f-click-cmd").value = act.command || "";
      $("f-click-args").value = act.args || "";
      updateClickActionFields();
      $("f-refresh-mode").value = keep.refreshMode || "auto";
      $("f-refresh-sec").value = String(keep.refreshSeconds || 600);
      updateRefreshFields();
    }
    renderStackEditor();
    postPreviewDraft();
  });

  $("btn-stack-add-card").addEventListener("click", () => {
    if (!draftStack) return;
    saveCurrentStackCardEdits();
    const defaultScript = (state.scripts[0] && state.scripts[0].name) || "";
    draftStack.items.push({
      id: "c" + Date.now().toString(36) + Math.random().toString(36).slice(2, 5),
      label: defaultScript ? defaultScript.replace(/\.js$/i, "") : `Card ${draftStack.items.length + 1}`,
      scriptName: defaultScript,
      widgetParameter: "",
      clickAction: { type: "refresh", preferScriptUrl: true },
      refreshMode: "auto",
      refreshSeconds: state.settings.defaultRefreshSeconds || 600,
      enabled: true,
    });
    selectedStackCardIdx = draftStack.items.length - 1;
    renderStackEditor();
    postPreviewDraft();
  });

  ["sc-label", "sc-script", "sc-param", "sc-win-start", "sc-win-end", "sc-click-type", "sc-click-url", "sc-prefer-script-url", "sc-click-cmd", "sc-click-args", "sc-refresh-mode", "sc-refresh-sec"].forEach((id) => {
    $(id).addEventListener("change", () => {
      if (id === "sc-click-type") updateStackClickActionFields();
      if (id === "sc-refresh-mode") updateStackRefreshFields();
      saveCurrentStackCardEdits();
      renderStackEditor();
      postPreviewDraft();
    });
  });

  ["st-direction", "st-rotation", "st-rotate-sec", "st-cooldown", "st-indicator", "st-pause-hover", "st-wrap", "st-wheel"].forEach((id) => {
    $(id).addEventListener("change", postPreviewDraft);
  });

  $("btn-stack-import").addEventListener("click", importViaDialog);

  async function importViaDialog() {
    try {
      const res = await api("/api/scripts/import-dialog", { method: "POST" });
      if (res.imported && res.imported.length > 0) {
        await fetchState();
        showToast(`Imported ${res.imported.length} script(s)`);
        if (draftStack && draftStack.items && draftStack.items[selectedStackCardIdx]) {
          draftStack.items[selectedStackCardIdx].scriptName = res.imported[0];
          renderStackEditor();
          postPreviewDraft();
        } else if (isCreatingWidget || activeTab === "widgets") {
          $("f-script").value = res.imported[0];
          if (isCreatingWidget) $("f-name").value = res.imported[0].replace(/\.js$/i, "");
          refreshWidgetPreview();
        }
      }
    } catch (err) {
      showToast(`Import error: ${err.message}`);
    }
  }

  $("btn-import-scripts").addEventListener("click", importViaDialog);
  $("btn-inline-import").addEventListener("click", importViaDialog);

  $("btn-new-script").addEventListener("click", () => {
    selectedScriptName = "";
    $("s-name").value = "new-widget.js";
    $("s-code").value = `// New Scriptable Widget\nconst w = new ListWidget();\nw.backgroundColor = new Color("#0f172a");\nw.setPadding(14, 16, 14, 16);\nconst t = w.addText("Hello from Scripted!");\nt.font = Font.boldSystemFont(15);\nt.textColor = new Color("#38bdf8");\nScript.setWidget(w);\nScript.complete();\n`;
    scriptDirty = true;
    $("s-dirty-flag").textContent = "Unsaved";
    renderScriptList();
    $("s-name").focus();
  });

  $("s-code").addEventListener("input", () => {
    scriptDirty = true;
    $("s-dirty-flag").textContent = "Unsaved";
    renderEditorGutter();
  });

  $("s-code").addEventListener("scroll", () => {
    const g = $("s-gutter");
    if (g) g.scrollTop = $("s-code").scrollTop;
  });

  $("s-code").addEventListener("keydown", (e) => {
    const ta = $("s-code");
    if (e.key === "Tab") {
      e.preventDefault();
      const start = ta.selectionStart;
      const end = ta.selectionEnd;
      const val = ta.value;
      if (!e.shiftKey && start === end) {
        ta.value = val.slice(0, start) + "  " + val.slice(end);
        ta.selectionStart = ta.selectionEnd = start + 2;
      } else {
        const lineStart = val.lastIndexOf("\n", start - 1) + 1;
        const block = val.slice(lineStart, end);
        const lines = block.split("\n");
        let deltaStart = 0;
        let deltaEnd = 0;
        const updated = lines.map((line, i) => {
          if (e.shiftKey) {
            if (line.startsWith("  ")) {
              if (i === 0) deltaStart = -2;
              deltaEnd -= 2;
              return line.slice(2);
            } else if (line.startsWith("\t") || line.startsWith(" ")) {
              if (i === 0) deltaStart = -1;
              deltaEnd -= 1;
              return line.slice(1);
            }
            return line;
          }
          if (i === 0) deltaStart = 2;
          deltaEnd += 2;
          return "  " + line;
        }).join("\n");
        ta.value = val.slice(0, lineStart) + updated + val.slice(end);
        ta.selectionStart = Math.max(lineStart, start + deltaStart);
        ta.selectionEnd = Math.max(ta.selectionStart, end + deltaEnd);
      }
      scriptDirty = true;
      $("s-dirty-flag").textContent = "Unsaved";
      renderEditorGutter();
      return;
    }
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
      const start = ta.selectionStart;
      const val = ta.value;
      const lineStart = val.lastIndexOf("\n", start - 1) + 1;
      const curLine = val.slice(lineStart, start);
      const indentMatch = curLine.match(/^(\s*)/);
      const indent = indentMatch ? indentMatch[1] : "";
      const extra = /\{\s*$/.test(curLine) ? "  " : "";
      if (indent || extra) {
        e.preventDefault();
        const ins = "\n" + indent + extra;
        ta.value = val.slice(0, start) + ins + val.slice(ta.selectionEnd);
        ta.selectionStart = ta.selectionEnd = start + ins.length;
        scriptDirty = true;
        $("s-dirty-flag").textContent = "Unsaved";
        renderEditorGutter();
      }
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key === "/") {
      e.preventDefault();
      const start = ta.selectionStart;
      const end = ta.selectionEnd;
      const val = ta.value;
      const lineStart = val.lastIndexOf("\n", start - 1) + 1;
      const lineEndIdx = val.indexOf("\n", end);
      const blockEnd = lineEndIdx === -1 ? val.length : lineEndIdx;
      const lines = val.slice(lineStart, blockEnd).split("\n");
      const allCommented = lines.every((l) => /^\s*\/\//.test(l) || l.trim() === "");
      const updated = lines.map((l) => {
        if (allCommented) return l.replace(/^(\s*)\/\/\s?/, "$1");
        return l.trim() === "" ? l : "// " + l;
      }).join("\n");
      ta.value = val.slice(0, lineStart) + updated + val.slice(blockEnd);
      ta.selectionStart = lineStart;
      ta.selectionEnd = lineStart + updated.length;
      scriptDirty = true;
      $("s-dirty-flag").textContent = "Unsaved";
      renderEditorGutter();
    }
  });

  // Inline Find Bar
  let findMatches = [];
  let findIdx = 0;
  function updateFindMatches(jump) {
    const q = $("s-find-input").value;
    findMatches = [];
    if (!q) {
      $("s-find-count").textContent = "0/0";
      return;
    }
    const hay = $("s-code").value.toLowerCase();
    const needle = q.toLowerCase();
    let pos = 0;
    while ((pos = hay.indexOf(needle, pos)) !== -1) {
      findMatches.push(pos);
      pos += Math.max(1, needle.length);
    }
    if (findMatches.length === 0) {
      $("s-find-count").textContent = "0/0";
      return;
    }
    findIdx = ((findIdx % findMatches.length) + findMatches.length) % findMatches.length;
    $("s-find-count").textContent = `${findIdx + 1}/${findMatches.length}`;
    if (jump) {
      const ta = $("s-code");
      const idx = findMatches[findIdx];
      ta.focus();
      ta.setSelectionRange(idx, idx + q.length);
      const lineNum = ta.value.slice(0, idx).split("\n").length;
      const lineH = 12.5 * 1.5;
      ta.scrollTop = Math.max(0, (lineNum - 4) * lineH);
      $("s-gutter").scrollTop = ta.scrollTop;
    }
  }
  function openFindBar() {
    $("s-find-bar").classList.remove("hidden");
    $("s-find-input").focus();
    $("s-find-input").select();
    updateFindMatches(false);
  }
  $("s-find-input").addEventListener("input", () => { findIdx = 0; updateFindMatches(false); });
  $("s-find-input").addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      if (findMatches.length > 0) {
        findIdx += e.shiftKey ? -1 : 1;
        updateFindMatches(true);
      }
    } else if (e.key === "Escape") {
      $("s-find-bar").classList.add("hidden");
      $("s-code").focus();
    }
  });
  $("btn-find-next").addEventListener("click", () => { findIdx++; updateFindMatches(true); });
  $("btn-find-prev").addEventListener("click", () => { findIdx--; updateFindMatches(true); });
  $("btn-find-close").addEventListener("click", () => { $("s-find-bar").classList.add("hidden"); $("s-code").focus(); });

  $("s-preview-err-bar").addEventListener("click", () => {
    if (editorErrorLine > 0) jumpEditorToLine(editorErrorLine);
  });

  window.addEventListener("message", (event) => {
    const d = event && event.data;
    if (!d || activeTab !== "scripts") return;
    if (d.type === "scriptedPreviewOK") {
      clearPreviewErrorBanner();
    } else if (d.type === "scriptedPreviewError") {
      editorErrorLine = Number(d.line) || 0;
      const bar = $("s-preview-err-bar");
      if (bar) {
        const prefix = editorErrorLine > 0 ? `Line ${editorErrorLine}: ` : "";
        bar.textContent = `${prefix}${d.message || "Script error"}` + (editorErrorLine > 0 ? "  (click to jump)" : "");
        bar.classList.remove("hidden");
      }
      renderEditorGutter();
    }
  });

  $("btn-s-save").addEventListener("click", saveCurrentScript);

  function updatePreviewScaleLabel(stageEl, labelEl, sizeId) {
    const spec = (state.sizeFormats || []).find((f) => f.id === sizeId) || { width: 360, height: 169 };
    const availW = Math.max(1, (stageEl.clientWidth || spec.width) - 20);
    const availH = Math.max(1, (stageEl.clientHeight || spec.height) - 20);
    const scale = Math.min(1, availW / spec.width, availH / spec.height);
    const pct = Math.round(scale * 100);
    labelEl.textContent = `${spec.width} × ${spec.height} · ${pct}%`;
  }

  function setScriptPreviewHeight(px, persist = true) {
    const ws = document.querySelector(".script-workspace");
    const maxH = ws ? Math.max(220, ws.clientHeight - 110) : 640;
    const clamped = Math.max(120, Math.min(maxH, Math.round(px)));
    $("script-preview-stage").style.height = `${clamped}px`;
    if (persist) {
      try { localStorage.setItem("scripted.scriptPreviewHeight", String(clamped)); } catch (_) {}
    }
    updatePreviewScaleLabel($("script-preview-stage"), $("s-preview-meta"), $("s-preview-size").value || "medium");
  }

  function setWidgetPreviewHeight(px, persist = true) {
    const clamped = Math.max(120, Math.min(660, Math.round(px)));
    $("widget-preview-stage").style.height = `${clamped}px`;
    if (persist) {
      try { localStorage.setItem("scripted.widgetPreviewHeight", String(clamped)); } catch (_) {}
    }
    updatePreviewScaleLabel($("widget-preview-stage"), $("preview-dims"), selectedSizeFormat);
  }

  function wirePreviewResizer(handleEl, stageEl, direction, applyFn) {
    if (!handleEl || !stageEl) return;
    handleEl.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      const startY = e.clientY;
      const startH = stageEl.getBoundingClientRect().height;
      handleEl.classList.add("dragging");
      document.body.classList.add("resizing-preview");

      const onMove = (ev) => {
        const dy = ev.clientY - startY;
        const nextH = direction === "top" ? startH - dy : startH + dy;
        applyFn(nextH, false);
      };
      const onUp = () => {
        window.removeEventListener("pointermove", onMove);
        window.removeEventListener("pointerup", onUp);
        handleEl.classList.remove("dragging");
        document.body.classList.remove("resizing-preview");
        applyFn(stageEl.getBoundingClientRect().height, true);
      };
      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", onUp);
    });
  }

  wirePreviewResizer($("s-preview-resizer"), $("script-preview-stage"), "top", setScriptPreviewHeight);
  wirePreviewResizer($("w-preview-resizer"), $("widget-preview-stage"), "bottom", setWidgetPreviewHeight);

  // Restore saved preview heights
  try {
    const savedSH = parseInt(localStorage.getItem("scripted.scriptPreviewHeight") || "", 10);
    if (savedSH >= 120) $("script-preview-stage").style.height = `${savedSH}px`;
    const savedWH = parseInt(localStorage.getItem("scripted.widgetPreviewHeight") || "", 10);
    if (savedWH >= 120) $("widget-preview-stage").style.height = `${savedWH}px`;
  } catch (_) {}

  $("btn-s-fit-100").addEventListener("click", () => {
    const size = $("s-preview-size").value || "medium";
    const spec = (state.sizeFormats || []).find((f) => f.id === size) || { height: 169 };
    setScriptPreviewHeight(spec.height + 24, true);
  });

  $("btn-w-fit-100").addEventListener("click", () => {
    const spec = (state.sizeFormats || []).find((f) => f.id === selectedSizeFormat) || { height: 169 };
    setWidgetPreviewHeight(spec.height + 24, true);
  });

  $("btn-s-test").addEventListener("click", async () => {
    const saved = await saveCurrentScript();
    if (!saved) return;
    clearPreviewErrorBanner();
    const size = $("s-preview-size").value || "medium";
    const param = $("s-preview-param") ? $("s-preview-param").value : "";
    $("s-preview-drawer").classList.remove("hidden");
    $("script-preview-frame").src = `/widget/?preview=1&script=${encodeURIComponent(saved)}&size=${encodeURIComponent(size)}&param=${encodeURIComponent(param)}&token=${encodeURIComponent(token)}&_=${Date.now()}`;
    requestAnimationFrame(() => updatePreviewScaleLabel($("script-preview-stage"), $("s-preview-meta"), size));
  });

  $("s-preview-size").addEventListener("change", () => {
    if (!$("s-preview-drawer").classList.contains("hidden") && selectedScriptName) {
      const size = $("s-preview-size").value || "medium";
      const param = $("s-preview-param") ? $("s-preview-param").value : "";
      $("script-preview-frame").src = `/widget/?preview=1&script=${encodeURIComponent(selectedScriptName)}&size=${encodeURIComponent(size)}&param=${encodeURIComponent(param)}&token=${encodeURIComponent(token)}&_=${Date.now()}`;
      updatePreviewScaleLabel($("script-preview-stage"), $("s-preview-meta"), size);
    }
  });

  window.addEventListener("resize", () => {
    if (!$("s-preview-drawer").classList.contains("hidden")) {
      updatePreviewScaleLabel($("script-preview-stage"), $("s-preview-meta"), $("s-preview-size").value || "medium");
    }
    if (!$("widget-form").classList.contains("hidden")) {
      updatePreviewScaleLabel($("widget-preview-stage"), $("preview-dims"), selectedSizeFormat);
    }
  });

  $("btn-s-close-preview").addEventListener("click", () => {
    $("s-preview-drawer").classList.add("hidden");
    $("script-preview-frame").src = "about:blank";
  });

  $("btn-s-add-widget").addEventListener("click", async () => {
    const saved = scriptDirty ? await saveCurrentScript() : selectedScriptName;
    if (saved) startAddWidget(saved);
  });

  $("btn-s-delete").addEventListener("click", () => {
    if (!selectedScriptName) return;
    const targetName = selectedScriptName;
    const refs = [];
    for (const w of state.widgets || []) {
      if (w.stack && Array.isArray(w.stack.items)) {
        const hit = w.stack.items.some((it) => String(it.scriptName || "").toLowerCase() === targetName.toLowerCase());
        if (hit) refs.push(`${w.name} (Smart Stack)`);
      } else if (String(w.scriptName || "").toLowerCase() === targetName.toLowerCase()) {
        refs.push(w.name);
      }
    }
    const bodyHTML = refs.length > 0
      ? `<p>Are you sure you want to delete <strong>${esc(targetName)}</strong>?</p><p>It is currently used by:</p><ul class="modal-list">${refs.map((r) => `<li>${esc(r)}</li>`).join("")}</ul>`
      : `<p>Are you sure you want to permanently delete <strong>${esc(targetName)}</strong>?</p>`;
    openModal({
      title: "Delete Script",
      bodyHTML,
      confirmLabel: "Delete Script",
      confirmClass: "btn-danger",
      onConfirm: async () => {
        await api(`/api/script?name=${encodeURIComponent(targetName)}`, { method: "DELETE" });
        selectedScriptName = "";
        $("s-name").value = "";
        $("s-code").value = "";
        clearPreviewErrorBanner();
        renderEditorGutter();
        await fetchState();
        showToast("Script deleted");
      },
    });
  });

  $("log-filter").addEventListener("change", renderLogs);
  $("log-source-filter").addEventListener("change", renderLogs);
  $("log-search").addEventListener("input", renderLogs);
  $("btn-copy-logs").addEventListener("click", async () => {
    const lines = getFilteredLogs().map((l) => `[${new Date(l.time).toISOString()}] [${String(l.level).toUpperCase()}] [${l.source}] ${l.message}`).join("\n");
    if (!lines) {
      showToast("No logs to copy");
      return;
    }
    try {
      await api("/api/clipboard", { method: "POST", body: { op: "set", text: lines } });
      showToast("Logs copied to clipboard");
    } catch (_) {
      try { await navigator.clipboard.writeText(lines); showToast("Logs copied"); } catch (__) {}
    }
  });
  $("btn-clear-logs").addEventListener("click", async () => {
    await api("/api/logs/clear", { method: "POST" });
    await fetchState();
  });

  $("btn-modal-cancel").addEventListener("click", closeModal);
  $("btn-modal-confirm").addEventListener("click", async () => {
    const fn = modalConfirmFn;
    closeModal();
    if (typeof fn === "function") await fn();
  });
  $("app-modal").addEventListener("click", (e) => {
    if (e.target === $("app-modal")) closeModal();
  });

  $("btn-kc-save").addEventListener("click", async () => {
    const key = $("kc-key").value.trim();
    const value = $("kc-val").value;
    if (!key) {
      showToast("Enter a Keychain key name");
      return;
    }
    try {
      await api("/api/keychain", { method: "POST", body: { op: "set", key, value } });
      $("kc-key").value = "";
      $("kc-val").value = "";
      showToast(`Saved Keychain secret "${key}"`);
      renderKeychainKeys();
    } catch (err) {
      showToast(`Keychain error: ${err.message}`);
    }
  });

  $("set-peek-preset").addEventListener("change", () => {
    const v = $("set-peek-preset").value;
    if (v !== "__custom__") {
      $("set-peek-hotkey").value = v;
    } else {
      $("set-peek-hotkey").focus();
    }
  });

  $("set-peek-hotkey").addEventListener("input", () => {
    syncPeekPresetUI($("set-peek-hotkey").value);
  });

  $("btn-test-peek").addEventListener("click", async () => {
    await api("/api/peek/toggle", { method: "POST" });
    await fetchState();
  });

  async function persistSettingsFromForm(toastMsg) {
    const next = Object.assign({}, state.settings, {
      theme: $("set-theme").value,
      snapGrid: parseInt($("set-snap").value, 10) || 0,
      magneticSnap: $("set-magnetic-snap").checked,
      autoCheckUpdates: $("set-auto-update").checked,
      scriptTimeoutSeconds: Math.max(5, Math.min(300, parseInt($("set-script-timeout").value, 10) || 45)),
      peekHotkey: $("set-peek-hotkey").value.trim(),
      startWithWindows: $("set-autostart").checked,
      startMinimized: $("set-minimized").checked,
    });
    try {
      await api("/api/settings", { method: "POST", body: next });
      await fetchState();
      if (toastMsg) showToast(toastMsg);
    } catch (err) {
      await fetchState();
      showToast(`Settings warning: ${err.message}`);
    }
  }

  $("set-magnetic-snap").addEventListener("change", () => {
    persistSettingsFromForm($("set-magnetic-snap").checked ? "Magnetic alignment snap enabled" : "Magnetic alignment snap disabled");
  });

  $("set-snap").addEventListener("change", () => {
    persistSettingsFromForm("Desktop grid snap updated");
  });

  $("btn-save-settings").addEventListener("click", () => persistSettingsFromForm("Settings saved"));

  $("btn-save-profile").addEventListener("click", async () => {
    const name = $("profile-new-name").value.trim();
    if (!name) {
      showToast("Enter a profile name");
      return;
    }
    try {
      await api("/api/profiles", { method: "POST", body: { name } });
      $("profile-new-name").value = "";
      await fetchState();
      showToast(`Saved profile "${name}"`);
    } catch (err) {
      showToast(`Profile error: ${err.message}`);
    }
  });

  $("btn-open-data").addEventListener("click", () => api("/api/open-data-dir", { method: "POST" }));
  $("btn-open-scripts").addEventListener("click", () => api("/api/open-scripts-dir", { method: "POST" }));
  $("btn-export-backup").addEventListener("click", async () => {
    try {
      const includeKeychain = $("chk-backup-keychain").checked;
      const res = await api("/api/backup/export-dialog", { method: "POST", body: { includeKeychain } });
      if (!res.cancelled && res.path) {
        showToast("Backup exported successfully");
      }
    } catch (err) {
      showToast(`Backup export failed: ${err.message}`);
    }
  });

  $("btn-import-backup").addEventListener("click", async () => {
    try {
      const res = await api("/api/backup/import-dialog", { method: "POST" });
      if (res.cancelled) return;
      if (res.needsConfirm && res.confirmToken) {
        const cmds = (res.inspect && res.inspect.commandActions) || [];
        const itemsHTML = cmds.map((c) => `<li><strong>${esc(c.widgetName)}${c.cardLabel ? " / " + esc(c.cardLabel) : ""}</strong>: ${esc(c.command)}${c.args ? " " + esc(c.args) : ""}</li>`).join("");
        openModal({
          title: "Confirm Backup Import (Command Actions)",
          bodyHTML: `<p>This backup contains widget click actions that launch local commands on your PC:</p><ul class="modal-list">${itemsHTML}</ul><p style="margin-top:8px;">Only continue if you trust the source of this backup archive.</p>`,
          confirmLabel: "Import Backup",
          confirmClass: "btn-primary",
          onConfirm: async () => {
            try {
              const done = await api("/api/backup/import-confirm", { method: "POST", body: { confirmToken: res.confirmToken } });
              selectedWidgetId = null;
              lastLoadedWidgetSnapshot = "";
              await fetchState();
              showToast(`Restored ${done.summary.scripts} script(s), ${done.summary.widgets} widget(s)`);
            } catch (err) {
              showToast(`Backup import failed: ${err.message}`);
            }
          },
        });
        return;
      }
      if (res.summary) {
        selectedWidgetId = null;
        lastLoadedWidgetSnapshot = "";
        await fetchState();
        showToast(`Restored ${res.summary.scripts} script(s), ${res.summary.widgets} widget(s)`);
      }
    } catch (err) {
      showToast(`Backup import failed: ${err.message}`);
    }
  });

  $("btn-quit-app").addEventListener("click", () => api("/api/quit", { method: "POST" }));

  $("btn-check-update").addEventListener("click", async () => {
    const btn = $("btn-check-update");
    const pill = $("upd-pill");
    const detail = $("upd-detail");
    const dlBtn = $("btn-download-update");
    const instBtn = $("btn-install-update");

    btn.disabled = true;
    btn.textContent = "Checking...";
    pill.className = "update-pill checking";
    pill.textContent = "Checking...";
    detail.classList.add("hidden");

    try {
      const res = await api("/api/check-update", { method: "POST" });
      state.updateInfo = res;
      applyUpdateResultUI(res, true);
      const updDot = $("tab-settings-dot");
      if (updDot) updDot.classList.toggle("hidden", res.status !== "update_available");
    } catch (err) {
      pill.className = "update-pill error";
      pill.textContent = "Check failed";
      dlBtn.classList.add("hidden");
      instBtn.classList.add("hidden");
      detail.textContent = err.message || "Update check failed";
      detail.classList.remove("hidden");
    } finally {
      btn.disabled = false;
      btn.textContent = "Check for Updates";
    }
  });

  $("btn-install-update").addEventListener("click", async () => {
    const instBtn = $("btn-install-update");
    const chkBtn = $("btn-check-update");
    instBtn.disabled = true;
    chkBtn.disabled = true;
    instBtn.textContent = "Downloading & Verifying...";
    try {
      const res = await api("/api/install-update", { method: "POST" });
      showToast(`Verified v${res.version || "latest"} — restarting Scripted...`);
    } catch (err) {
      instBtn.disabled = false;
      chkBtn.disabled = false;
      instBtn.textContent = "Install & Restart";
      showToast(`Update failed: ${err.message}`);
    }
  });

  $("btn-download-update").addEventListener("click", () => {
    api("/api/open-url", { method: "POST", body: { url: updateDownloadUrl } });
  });

  $("btn-open-project").addEventListener("click", () => {
    api("/api/open-url", { method: "POST", body: { url: updateProjectUrl } });
  });

  // Ctrl+S / Ctrl+F shortcuts in Script editor
  window.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s" && activeTab === "scripts") {
      e.preventDefault();
      saveCurrentScript();
    } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "f" && activeTab === "scripts") {
      e.preventDefault();
      openFindBar();
    } else if (e.key === "Escape" && !$("app-modal").classList.contains("hidden")) {
      closeModal();
    }
  });

  // HTML5 Drag & Drop .js files directly onto Manager UI
  let dragDepth = 0;
  const dropOverlay = $("drop-overlay");

  window.addEventListener("dragenter", (e) => {
    e.preventDefault();
    dragDepth++;
    if (dropOverlay) dropOverlay.classList.remove("hidden");
  });

  window.addEventListener("dragover", (e) => {
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
  });

  window.addEventListener("dragleave", (e) => {
    e.preventDefault();
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0 && dropOverlay) dropOverlay.classList.add("hidden");
  });

  window.addEventListener("drop", async (e) => {
    e.preventDefault();
    dragDepth = 0;
    if (dropOverlay) dropOverlay.classList.add("hidden");
    const files = Array.from(e.dataTransfer?.files || []).filter((f) => f.name.toLowerCase().endsWith(".js"));
    if (files.length === 0) {
      showToast("Drop .js Scriptable script files to import");
      return;
    }
    const imported = [];
    for (const file of files) {
      const text = await file.text();
      const res = await api("/api/scripts", { method: "POST", body: { name: file.name, content: text } });
      if (res && res.name) imported.push(res.name);
    }
    if (imported.length > 0) {
      await fetchState();
      showToast(`Imported ${imported.length} script(s): ${imported[0]}`);
      if (activeTab === "widgets" || (state.widgets || []).length === 0) {
        startAddWidget(imported[0]);
      } else {
        loadScriptIntoEditor(imported[0]);
      }
    }
  });

  // Live SSE updates from Go
  function connectSSE() {
    const es = new EventSource(`/api/events?token=${encodeURIComponent(token)}`);
    es.addEventListener("state", () => fetchState().catch(() => {}));
    es.addEventListener("logs", () => fetchState().catch(() => {}));
    es.onerror = () => {
      es.close();
      setTimeout(connectSSE, 2000);
    };
  }

  // Native Win32 tray hooks
  window.__scriptedOpenAdd = () => startAddWidget();
  window.__scriptedSwitchTab = (tab) => {
    if (["widgets", "scripts", "console", "settings"].includes(tab)) {
      switchTab(tab);
    }
  };
  window.__scriptedFocusWidget = (id) => {
    switchTab("widgets");
    isCreatingWidget = false;
    selectedWidgetId = id;
    lastLoadedWidgetSnapshot = "";
    const w = state.widgets.find((item) => item.id === id);
    if (w) {
      renderWidgetList();
      loadWidgetIntoForm(w, true);
    } else {
      fetchState();
    }
  };

  window.__scriptedFocusScript = (name) => {
    switchTab("scripts");
    const target = String(name || "").trim();
    if (!target) {
      $("btn-new-script").click();
      return;
    }
    const normTarget = target.replace(/\.js$/i, "").toLowerCase();
    const match = (state.scripts || []).find((s) => s.name.replace(/\.js$/i, "").toLowerCase() === normTarget);
    if (match) {
      loadScriptIntoEditor(match.name);
    } else {
      loadScriptIntoEditor(target.endsWith(".js") ? target : `${target}.js`);
    }
  };

  const urlParams = new URLSearchParams(window.location.search);
  const initAction = urlParams.get("action") || "";
  const initTab = urlParams.get("tab") || "";
  const initWidget = urlParams.get("widget") || "";
  const initScript = urlParams.get("script");

  fetchState().then(() => {
    if (initAction === "add") {
      startAddWidget();
    } else if (initTab) {
      window.__scriptedSwitchTab(initTab);
    } else if (initScript !== null) {
      window.__scriptedFocusScript(initScript);
    } else if (initWidget) {
      window.__scriptedFocusWidget(initWidget);
    }
    connectSSE();
  });
})();
