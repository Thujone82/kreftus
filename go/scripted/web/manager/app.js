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
      const card = document.createElement("div");
      card.className = "item-card" + (!isCreatingWidget && selectedWidgetId === w.id ? " selected" : "");
      card.innerHTML = `
        <div class="card-top">
          <span class="card-name">${esc(w.name)}</span>
          <span class="size-pill">${esc(spec.shortLabel)}</span>
        </div>
        <div class="card-meta">
          <span class="status-dot ${esc(st.state || "idle")}"></span>
          <span>${esc(w.scriptName)}</span>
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
    const sel = $("f-script");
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

  function updateClickActionFields() {
    const t = $("f-click-type").value;
    $("click-url-box").classList.toggle("hidden", t !== "url");
    $("click-cmd-box").classList.toggle("hidden", t !== "command");
  }

  function updateRefreshFields() {
    const m = $("f-refresh-mode").value;
    $("refresh-sec-wrap").classList.toggle("hidden", m === "manual");
  }

  let lastLoadedWidgetSnapshot = "";

  function loadWidgetIntoForm(w, forceReloadPreview) {
    if (!w) return;
    $("widget-empty-detail").classList.add("hidden");
    $("widget-form").classList.remove("hidden");

    const st = (state.statuses && state.statuses[w.id]) || {};
    $("editor-heading").textContent = isCreatingWidget ? "Add Desktop Widget" : w.name;
    $("editor-status-line").textContent = isCreatingWidget
      ? "Configure your new borderless Scriptable widget"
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
    $("f-all-desktops").checked = Boolean(w.allDesktops);
    $("f-visible").checked = w.visible !== false;

    if (forceReloadPreview) {
      refreshWidgetPreview();
    }
  }

  function refreshWidgetPreview() {
    const scriptName = $("f-script").value;
    updatePreviewScaleLabel($("widget-preview-stage"), $("preview-dims"), selectedSizeFormat);
    if (!scriptName) return;
    const param = $("f-param").value || "";
    const url = `/widget/?preview=1&script=${encodeURIComponent(scriptName)}&size=${encodeURIComponent(selectedSizeFormat)}&param=${encodeURIComponent(param)}&token=${encodeURIComponent(token)}&_=${Date.now()}`;
    $("widget-preview-frame").src = url;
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
    const payload = Object.assign({}, existing || {}, {
      id: existing ? existing.id : "",
      name: $("f-name").value.trim(),
      scriptName: $("f-script").value,
      sizeFormat: selectedSizeFormat,
      widgetParameter: $("f-param").value,
      clickAction: {
        type: $("f-click-type").value,
        url: $("f-click-url").value.trim(),
        preferScriptUrl: $("f-prefer-script-url").checked,
        command: $("f-click-cmd").value.trim(),
        args: $("f-click-args").value.trim(),
      },
      refreshMode: $("f-refresh-mode").value,
      refreshSeconds: parseInt($("f-refresh-sec").value, 10) || 600,
      zOrder: $("f-zorder").value,
      cornerStyle: $("f-corners").value,
      opacity: (parseInt($("f-opacity").value, 10) || 100) / 100,
      lockAspectRatio: $("f-lock-aspect").checked,
      locked: $("f-locked").checked,
      allDesktops: $("f-all-desktops").checked,
      visible: $("f-visible").checked,
    });

    if (!payload.scriptName) {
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

  async function loadScriptIntoEditor(name) {
    try {
      const res = await api(`/api/script?name=${encodeURIComponent(name)}`);
      selectedScriptName = name;
      $("s-name").value = name;
      $("s-code").value = res.content || "";
      scriptDirty = false;
      $("s-dirty-flag").textContent = "";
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

  function renderLogs() {
    const filter = $("log-filter").value;
    const container = $("log-list");
    const logs = (state.logs || []).filter((l) => {
      if (filter === "error") return l.level === "error";
      if (filter === "warn") return l.level === "error" || l.level === "warn";
      return true;
    });
    if (logs.length === 0) {
      container.innerHTML = `<div class="muted" style="padding:24px;text-align:center;">No console logs yet.</div>`;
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

  function renderSettings() {
    const s = state.settings || {};
    $("set-theme").value = s.theme || "dark";
    $("set-snap").value = String(s.snapGrid || 0);
    $("set-autostart").checked = Boolean(s.startWithWindows);
    $("set-minimized").checked = Boolean(s.startMinimized);
    $("set-storage-dir").textContent = state.storageDir || "";

    const arch = state.buildArch || "win";
    $("upd-current-ver").textContent = `v${state.appVersion || "1.1.2"} (${arch})`;
    const rawSha = (state.buildCommit || "dev").trim();
    const shortSha = rawSha === "dev" ? "dev" : rawSha.slice(0, 7);
    const bt = fmtShortDate(state.buildTime);
    $("upd-build-info").textContent = bt ? `${shortSha} · ${bt}` : shortSha;
    updateDownloadUrl = arch === "386"
      ? "https://kreft.us/go/scripted/bin/win/x86/scripted.exe"
      : "https://kreft.us/go/scripted/bin/win/x64/scripted.exe";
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

  async function importViaDialog() {
    try {
      const res = await api("/api/scripts/import-dialog", { method: "POST" });
      if (res.imported && res.imported.length > 0) {
        await fetchState();
        showToast(`Imported ${res.imported.length} script(s)`);
        if (isCreatingWidget || activeTab === "widgets") {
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
    const size = $("s-preview-size").value || "medium";
    $("s-preview-drawer").classList.remove("hidden");
    $("script-preview-frame").src = `/widget/?preview=1&script=${encodeURIComponent(saved)}&size=${encodeURIComponent(size)}&token=${encodeURIComponent(token)}&_=${Date.now()}`;
    requestAnimationFrame(() => updatePreviewScaleLabel($("script-preview-stage"), $("s-preview-meta"), size));
  });

  $("s-preview-size").addEventListener("change", () => {
    if (!$("s-preview-drawer").classList.contains("hidden") && selectedScriptName) {
      const size = $("s-preview-size").value || "medium";
      $("script-preview-frame").src = `/widget/?preview=1&script=${encodeURIComponent(selectedScriptName)}&size=${encodeURIComponent(size)}&token=${encodeURIComponent(token)}&_=${Date.now()}`;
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

  $("btn-s-delete").addEventListener("click", async () => {
    if (!selectedScriptName) return;
    await api(`/api/script?name=${encodeURIComponent(selectedScriptName)}`, { method: "DELETE" });
    selectedScriptName = "";
    $("s-name").value = "";
    $("s-code").value = "";
    await fetchState();
    showToast("Script deleted");
  });

  $("log-filter").addEventListener("change", renderLogs);
  $("btn-clear-logs").addEventListener("click", async () => {
    await api("/api/logs/clear", { method: "POST" });
    await fetchState();
  });

  $("btn-save-settings").addEventListener("click", async () => {
    const next = Object.assign({}, state.settings, {
      theme: $("set-theme").value,
      snapGrid: parseInt($("set-snap").value, 10) || 0,
      startWithWindows: $("set-autostart").checked,
      startMinimized: $("set-minimized").checked,
    });
    await api("/api/settings", { method: "POST", body: next });
    await fetchState();
    showToast("Settings saved");
  });

  $("btn-open-data").addEventListener("click", () => api("/api/open-data-dir", { method: "POST" }));
  $("btn-open-scripts").addEventListener("click", () => api("/api/open-scripts-dir", { method: "POST" }));
  $("btn-quit-app").addEventListener("click", () => api("/api/quit", { method: "POST" }));

  $("btn-check-update").addEventListener("click", async () => {
    const btn = $("btn-check-update");
    const pill = $("upd-pill");
    const detail = $("upd-detail");
    const dlBtn = $("btn-download-update");

    btn.disabled = true;
    btn.textContent = "Checking...";
    pill.className = "update-pill checking";
    pill.textContent = "Checking...";
    detail.classList.add("hidden");

    try {
      const res = await api("/api/check-update", { method: "POST" });
      if (res.downloadUrl) updateDownloadUrl = res.downloadUrl;
      if (res.projectUrl) updateProjectUrl = res.projectUrl;

      const latestSha = res.latestCommit ? res.latestCommit.slice(0, 7) : "";
      const latestDt = fmtShortDate(res.latestDate);
      const latestVer = res.latestVersion ? `v${String(res.latestVersion).replace(/^v/i, "")}` : "";
      const latestPrimary = latestVer || latestSha;
      if (latestPrimary) {
        $("upd-latest-info").textContent = latestDt ? `${latestPrimary} · ${latestDt}` : latestPrimary;
      }

      pill.className = `update-pill ${res.status || "error"}`;
      if (res.status === "up_to_date") {
        pill.textContent = "Up to date";
        dlBtn.classList.add("hidden");
        if (res.latestMessage) {
          detail.textContent = `Latest: ${res.latestMessage}`;
          detail.classList.remove("hidden");
        }
        showToast("Scripted is up to date");
      } else if (res.status === "update_available") {
        pill.textContent = "Update available";
        dlBtn.classList.remove("hidden");
        if (latestVer && res.latestMessage) {
          detail.textContent = `New version ${latestVer} available: ${res.latestMessage}`;
        } else if (latestVer) {
          detail.textContent = `New version ${latestVer} is available on kreft.us.`;
        } else if (res.latestMessage) {
          detail.textContent = `New build available: ${res.latestMessage}`;
        } else {
          detail.textContent = "A newer build is available on kreft.us.";
        }
        detail.classList.remove("hidden");
        showToast("Update available");
      } else if (res.status === "dev") {
        pill.textContent = "Dev build";
        dlBtn.classList.remove("hidden");
        if (res.latestMessage) {
          detail.textContent = `Development build · Latest published: ${res.latestMessage}`;
          detail.classList.remove("hidden");
        }
      } else {
        pill.textContent = "Check failed";
        dlBtn.classList.add("hidden");
        detail.textContent = res.error || "Unable to reach update server.";
        detail.classList.remove("hidden");
      }
    } catch (err) {
      pill.className = "update-pill error";
      pill.textContent = "Check failed";
      dlBtn.classList.add("hidden");
      detail.textContent = err.message || "Update check failed";
      detail.classList.remove("hidden");
    } finally {
      btn.disabled = false;
      btn.textContent = "Check for Updates";
    }
  });

  $("btn-download-update").addEventListener("click", () => {
    api("/api/open-url", { method: "POST", body: { url: updateDownloadUrl } });
  });

  $("btn-open-project").addEventListener("click", () => {
    api("/api/open-url", { method: "POST", body: { url: updateProjectUrl } });
  });

  // Ctrl+S shortcut in Script editor
  window.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s" && activeTab === "scripts") {
      e.preventDefault();
      saveCurrentScript();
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

  const urlParams = new URLSearchParams(window.location.search);
  const initAction = urlParams.get("action") || "";
  const initWidget = urlParams.get("widget") || "";

  fetchState().then(() => {
    if (initAction === "add") {
      startAddWidget();
    } else if (initWidget) {
      window.__scriptedFocusWidget(initWidget);
    }
    connectSSE();
  });
})();
