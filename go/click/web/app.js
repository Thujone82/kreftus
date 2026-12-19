(function () {
  "use strict";

  let appState = {
    state: "idle",
    statusText: "Ready",
    activeMacroId: "",
    playingStepIdx: -1,
    macros: [],
    schedules: [],
    settings: {},
    history: [],
    storageDir: ""
  };

  let selectedStepIndex = -1;
  let activeScheduleEditId = "";
  let schedNameUserCustomized = false;
  let schedSuggestedName = "";
  let dragFromIndex = -1;
  let saveDebounceTimer = null;
  let undoStack = [];
  let redoStack = [];
  let lastUndoMacroId = "";
  let settingsDirty = false;
  let settingsLoadedOnce = false;
  let draftHotkeys = {};
  let activeKeyCaptureCleanup = null;
  let pickSeq = 0;
  const pendingPicks = new Map();
  const colorSchemeMQL = window.matchMedia("(prefers-color-scheme: dark)");

  const DEFAULT_HOTKEYS = {
    hotkeyRecord: { mods: 0x0001 | 0x0004, vk: 0xbd, text: "Alt+Shift+_" },
    hotkeyPlay: { mods: 0x0001 | 0x0004, vk: 0x39, text: "Alt+Shift+(" },
    hotkeyAbort: { mods: 0x0001 | 0x0004, vk: 0x30, text: "Alt+Shift+)" }
  };

  const $ = (sel) => document.querySelector(sel);
  const $$ = (sel) => Array.from(document.querySelectorAll(sel));

  function showToast(kind, msg) {
    const container = $("#toastContainer");
    if (!container) return;
    const el = document.createElement("div");
    el.className = "toast " + (kind || "info");
    el.textContent = msg;
    container.appendChild(el);
    setTimeout(() => {
      el.remove();
    }, 3400);
  }

  window.__onClickToast = showToast;

  window.__onPickPointResult = function (reqId, res) {
    const resolve = pendingPicks.get(reqId);
    if (resolve) {
      pendingPicks.delete(reqId);
      resolve(res || { ok: false });
    }
  };

  function pickPointAsync() {
    return new Promise((resolve) => {
      const reqId = "pick-" + (++pickSeq);
      pendingPicks.set(reqId, resolve);
      if (typeof window.apiStartPickPoint !== "function") {
        pendingPicks.delete(reqId);
        resolve({ ok: false });
        return;
      }
      Promise.resolve(window.apiStartPickPoint(reqId)).catch(() => {
        if (pendingPicks.has(reqId)) {
          pendingPicks.delete(reqId);
          resolve({ ok: false });
        }
      });
    });
  }

  window.__onClickStatus = function (st) {
    if (!st) return;
    appState.state = st.state;
    appState.statusText = st.statusText;
    appState.note = st.note;
    appState.playingStepIdx = st.playingStepIdx;
    appState.recEvents = st.recEvents;
    appState.recElapsedMs = st.recElapsedMs;
    appState.countdownRemMs = st.countdownRemMs;
    renderTopBar();
    $$("#stepList .step-row").forEach((row, i) => {
      row.classList.toggle("playing", i === appState.playingStepIdx);
    });
  };

  window.__onClickState = function (snap) {
    if (!snap) return;
    const prevMacroId = appState.activeMacroId;
    appState = snap;
    if (prevMacroId !== appState.activeMacroId) {
      selectedStepIndex = -1;
      undoStack = [];
      redoStack = [];
      lastUndoMacroId = appState.activeMacroId;
    }
    const macroScroll = $("#macroList") ? $("#macroList").scrollTop : 0;
    const stepScroll = $("#stepList") ? $("#stepList").scrollTop : 0;
    const schedScroll = $("#scheduleList") ? $("#scheduleList").scrollTop : 0;
    const histScroll = $("#historyList") ? $("#historyList").scrollTop : 0;

    applyTheme(appState.settings.theme);
    renderHotkeyLabels();
    renderTopBar();
    renderMacroPanel();
    renderEditorPane();
    renderSchedulerTab();
    renderActivityTab();
    if (!settingsDirty || !settingsLoadedOnce) {
      renderSettingsTab();
      settingsLoadedOnce = true;
    }

    if ($("#macroList")) $("#macroList").scrollTop = macroScroll;
    if ($("#stepList")) $("#stepList").scrollTop = stepScroll;
    if ($("#scheduleList")) $("#scheduleList").scrollTop = schedScroll;
    if ($("#historyList")) $("#historyList").scrollTop = histScroll;
  };

  function updateSystemThemeOptionLabel() {
    const opt = $("#setTheme option[value='system']");
    if (!opt) return;
    opt.textContent = colorSchemeMQL.matches
      ? "System (Currently dark)"
      : "System (Currently light)";
  }

  function applyTheme(theme) {
    const meta = document.querySelector('meta[name="color-scheme"]');
    updateSystemThemeOptionLabel();
    if (theme === "system") {
      if (meta) meta.setAttribute("content", "light dark");
      const effective = colorSchemeMQL.matches ? "dark" : "light";
      document.documentElement.setAttribute("data-theme", effective);
      return;
    }
    const t = theme === "light" ? "light" : "dark";
    if (meta) meta.setAttribute("content", t);
    document.documentElement.setAttribute("data-theme", t);
  }

  function renderHotkeyLabels() {
    const s = appState.settings || {};
    const recTxt = (s.hotkeyRecord && s.hotkeyRecord.text) || DEFAULT_HOTKEYS.hotkeyRecord.text;
    const playTxt = (s.hotkeyPlay && s.hotkeyPlay.text) || DEFAULT_HOTKEYS.hotkeyPlay.text;
    const abortTxt = (s.hotkeyAbort && s.hotkeyAbort.text) || DEFAULT_HOTKEYS.hotkeyAbort.text;
    const footer = $("#footerHotkeys");
    if (footer) {
      footer.textContent = `${recTxt} record · ${playTxt} play · ${abortTxt} stop`;
    }
    if ($("#btnRecord")) $("#btnRecord").title = `Start or stop macro recording (${recTxt})`;
    if ($("#btnPlay")) $("#btnPlay").title = `Play selected macro after countdown (${playTxt})`;
    if ($("#btnAbort")) $("#btnAbort").title = `Cancel countdown or stop playback (${abortTxt})`;
  }

  function cancelActiveKeyCapture() {
    if (typeof activeKeyCaptureCleanup === "function") {
      const fn = activeKeyCaptureCleanup;
      activeKeyCaptureCleanup = null;
      fn();
    }
  }

  function confirmAction({ title, message, confirmLabel }) {
    const dlg = $("#confirmDialog");
    if (!dlg || typeof dlg.showModal !== "function") {
      return Promise.resolve(true);
    }
    $("#confirmTitle").textContent = title || "Confirm Action";
    $("#confirmMessage").textContent = message || "";
    $("#btnConfirmOk").textContent = confirmLabel || "Confirm";
    return new Promise((resolve) => {
      const onClose = () => {
        dlg.removeEventListener("close", onClose);
        const val = dlg.returnValue;
        dlg.returnValue = "";
        resolve(val === "confirm");
      };
      dlg.addEventListener("close", onClose);
      dlg.showModal();
    });
  }

  function currentMacro() {
    return (appState.macros || []).find((m) => m.id === appState.activeMacroId) || null;
  }

  function pushUndoSnapshot(m) {
    if (!m) return;
    if (lastUndoMacroId !== m.id) {
      undoStack = [];
      redoStack = [];
      lastUndoMacroId = m.id;
    }
    undoStack.push(JSON.stringify(m));
    if (undoStack.length > 40) undoStack.shift();
    redoStack = [];
    updateUndoRedoButtons();
  }

  function updateUndoRedoButtons() {
    $("#btnUndo").disabled = undoStack.length === 0;
    $("#btnRedo").disabled = redoStack.length === 0;
  }

  function scheduleSaveMacro(m) {
    if (!m) return;
    const sub = $("#editorSubtitle");
    if (sub) sub.textContent = formatEditorSubtitle(m, false);
    clearTimeout(saveDebounceTimer);
    saveDebounceTimer = setTimeout(async () => {
      try {
        await window.apiSaveMacro(m);
      } catch (e) {
        showToast("error", String(e));
      }
    }, 220);
  }

  function effectiveStepDelayMs(st, idx) {
    const raw = st.delayMs || 0;
    if (raw <= 0) return 0;
    if (idx === 0 && !st.delayEdited && st.type !== "wait") return 0;
    return raw;
  }

  function formatEditorSubtitle(m, saved) {
    const steps = m.steps || [];
    const count = steps.length;
    let totalMs = 0;
    for (let i = 0; i < count; i++) {
      const s = steps[i];
      totalMs += effectiveStepDelayMs(s, i);
      if (s.holdMs > 0) totalMs += s.holdMs;
    }
    const spd = m.speed && m.speed > 0 ? m.speed : 1.0;
    const secs = (totalMs / spd / 1000).toFixed(1);
    return `${count} step${count === 1 ? "" : "s"} · ${secs} s · ${saved ? "Saved ✓" : "Saving…"}`;
  }

  function renderTopBar() {
    const btnRec = $("#btnRecord");
    const lblRec = $("#lblRecord");
    const btnPlay = $("#btnPlay");
    const btnAbort = $("#btnAbort");
    const pill = $("#statusPill");
    const stText = $("#statusText");

    const isRec = appState.state === "recording";
    const isIdle = appState.state === "idle";
    btnRec.classList.toggle("recording", isRec);
    lblRec.textContent = isRec ? "Stop" : "Record";
    btnRec.disabled = !(isIdle || isRec);

    const m = currentMacro();
    btnPlay.disabled = !isIdle || !m || !m.steps || m.steps.length === 0;
    btnAbort.disabled = !(appState.state === "countdown" || appState.state === "playing");

    pill.setAttribute("data-state", appState.state);
    stText.textContent = appState.statusText || "Ready";
  }

  function renderMacroPanel() {
    const listEl = $("#macroList");
    const q = ($("#inpSearchMacros").value || "").trim().toLowerCase();
    listEl.innerHTML = "";

    const schedByMacro = {};
    for (const sc of appState.schedules || []) {
      if (!schedByMacro[sc.macroId] || (sc.enabled && !schedByMacro[sc.macroId].enabled)) {
        schedByMacro[sc.macroId] = sc;
      }
    }

    for (const m of appState.macros || []) {
      if (q && !m.name.toLowerCase().includes(q)) continue;
      const card = document.createElement("div");
      card.className = "macro-card" + (m.id === appState.activeMacroId ? " selected" : "");

      const sc = schedByMacro[m.id];
      let badgeHTML = "";
      if (sc && sc.enabled && sc.nextRun) {
        const dt = new Date(sc.nextRun);
        const timeStr = dt.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
        badgeHTML = `<span class="badge" title="${escapeHtml(sc.summary)}">Next: ${escapeHtml(timeStr)}</span>`;
      } else if (sc) {
        badgeHTML = `<span class="badge">${escapeHtml(sc.summary)}</span>`;
      }

      const stepsCount = (m.steps || []).length;
      let totalMs = 0;
      for (let i = 0; i < stepsCount; i++) {
        const s = m.steps[i];
        totalMs += effectiveStepDelayMs(s, i);
        if (s.holdMs > 0) totalMs += s.holdMs;
      }
      const durStr = formatDurationShort(totalMs / (m.speed || 1));

      card.innerHTML = `
        <div class="macro-card-top">
          <div class="macro-card-name">${escapeHtml(m.name)}</div>
          ${badgeHTML}
        </div>
        <div class="macro-card-meta">${stepsCount} step${stepsCount === 1 ? "" : "s"} · ${durStr}</div>
        <div class="macro-card-actions">
          <button class="card-act-btn" data-act="play" title="Play macro">▶ Play</button>
          <button class="card-act-btn" data-act="schedule" title="Schedule this macro">🗓 Schedule</button>
          <button class="card-act-btn" data-act="dup" title="Duplicate macro">⧉</button>
          <button class="card-act-btn danger" data-act="del" title="Delete macro">🗑</button>
        </div>
      `;

      card.addEventListener("click", async (e) => {
        const actBtn = e.target.closest("[data-act]");
        if (actBtn) {
          e.stopPropagation();
          const act = actBtn.getAttribute("data-act");
          if (act === "play") {
            await window.apiStartPlay(m.id, $("#inpCountdown").value, 0);
          } else if (act === "schedule") {
            openSchedulerForMacro(m.id);
          } else if (act === "dup") {
            await window.apiDuplicateMacro(m.id);
            showToast("info", "Duplicated macro");
          } else if (act === "del") {
            const refCount = (appState.schedules || []).filter((sc) => sc.macroId === m.id).length;
            const msg = refCount > 0
              ? `Delete "${m.name}"? ${refCount} schedule${refCount === 1 ? "" : "s"} referencing it will be disabled.`
              : `Delete "${m.name}"? This cannot be undone.`;
            const ok = await confirmAction({ title: "Delete Macro", message: msg, confirmLabel: "Delete" });
            if (!ok) return;
            const snap = await window.apiDeleteMacro(m.id);
            window.__onClickState(snap);
            showToast("info", "Deleted " + m.name);
          }
          return;
        }
        const snap = await window.apiSelectMacro(m.id);
        window.__onClickState(snap);
      });

      listEl.appendChild(card);
    }
  }

  function renderEditorPane() {
    const m = currentMacro();
    const emptyEl = $("#editorEmpty");
    const contentEl = $("#editorContent");

    if (!m) {
      emptyEl.classList.remove("hidden");
      contentEl.classList.add("hidden");
      return;
    }
    emptyEl.classList.add("hidden");
    contentEl.classList.remove("hidden");

    const nameInput = $("#inpMacroName");
    if (document.activeElement !== nameInput) {
      nameInput.value = m.name;
    }
    const notesInput = $("#inpMacroNotes");
    if (notesInput && document.activeElement !== notesInput) {
      notesInput.value = m.notes || "";
    }

    const dupCount = (appState.macros || []).filter(
      (x) => x.id !== m.id && x.name.trim().toLowerCase() === m.name.trim().toLowerCase()
    ).length;
    $("#dupNameWarn").classList.toggle("hidden", dupCount === 0);

    $("#editorSubtitle").textContent = formatEditorSubtitle(m, true);
    $("#selMacroSpeed").value = String(m.speed || 1);
    updateUndoRedoButtons();

    const stepList = $("#stepList");
    // Avoid clobbering focused inline input while typing
    if (stepList.contains(document.activeElement) && document.activeElement.tagName === "INPUT") {
      return;
    }
    stepList.innerHTML = "";

    (m.steps || []).forEach((st, idx) => {
      const row = document.createElement("div");
      row.className =
        "step-row" +
        (idx === selectedStepIndex ? " selected" : "") +
        (idx === appState.playingStepIdx ? " playing" : "");
      row.draggable = true;
      row.dataset.index = String(idx);

      const effDelayMs = effectiveStepDelayMs(st, idx);
      const delaySec = (effDelayMs / 1000).toFixed(2);
      const retainedHint =
        idx === 0 && !st.delayEdited && st.delayMs > 0 && st.type !== "wait"
          ? ` (recorded +${(st.delayMs / 1000).toFixed(2)}s retained if reordered; edit to override initial pause)`
          : "";

      row.innerHTML = `
        <span class="drag-grip" title="Drag to reorder step (or press Alt+↑/↓)">⋮⋮</span>
        <span class="step-index">${idx + 1}</span>
        <span class="step-type-badge">${stepTypeLabel(st)}</span>
        <div class="step-controls">${buildStepControlsHTML(st, idx)}</div>
        <label class="delay-chip" title="Delay before this step executes (seconds)${retainedHint}">
          <span>+</span>
          <input type="number" step="0.05" min="0" max="86400" data-field="delaySec" value="${delaySec}" />
          <span>s</span>
        </label>
        <button class="icon-btn" data-step-dup="${idx}" title="Duplicate step below">⧉</button>
        <button class="icon-btn danger" data-step-del="${idx}" title="Delete step">🗑</button>
      `;

      // Row selection
      row.addEventListener("click", (e) => {
        if (e.target.closest("input, button, select")) return;
        selectedStepIndex = idx;
        $$("#stepList .step-row").forEach((r, i) => r.classList.toggle("selected", i === idx));
      });

      // Drag and drop reordering
      row.addEventListener("dragstart", (e) => {
        dragFromIndex = idx;
        row.classList.add("dragging");
        e.dataTransfer.effectAllowed = "move";
      });
      row.addEventListener("dragend", () => {
        dragFromIndex = -1;
        $$("#stepList .step-row").forEach((r) =>
          r.classList.remove("dragging", "drag-over-top", "drag-over-bottom")
        );
      });
      row.addEventListener("dragover", (e) => {
        e.preventDefault();
        if (dragFromIndex < 0 || dragFromIndex === idx) return;
        const rect = row.getBoundingClientRect();
        const topHalf = e.clientY < rect.top + rect.height / 2;
        row.classList.toggle("drag-over-top", topHalf);
        row.classList.toggle("drag-over-bottom", !topHalf);
      });
      row.addEventListener("dragleave", () => {
        row.classList.remove("drag-over-top", "drag-over-bottom");
      });
      row.addEventListener("drop", (e) => {
        e.preventDefault();
        row.classList.remove("drag-over-top", "drag-over-bottom");
        if (dragFromIndex < 0 || dragFromIndex === idx) return;
        const rect = row.getBoundingClientRect();
        const insertAfter = e.clientY >= rect.top + rect.height / 2;
        reorderStep(m, dragFromIndex, idx, insertAfter);
      });

      // Bind inline edits
      bindRowControls(row, m, st, idx);
      stepList.appendChild(row);
    });
  }

  function stepTypeLabel(st) {
    switch (st.type) {
      case "click":
        return "🖱️ Click";
      case "double_click":
        return "🖱️ Double Click";
      case "drag":
        return "📐 Drag";
      case "wheel":
        return "🧭 Scroll";
      case "key":
        return "⌨️ Key";
      case "text":
        return "🔤 Type Text";
      case "wait":
        return "⏱️ Wait";
      default:
        return st.type;
    }
  }

  function buildStepControlsHTML(st, idx) {
    const glideOn = st.glide !== false;
    const glideBtn = `<button type="button" class="glide-toggle ${glideOn ? "active" : ""}" data-glide="1" title="Toggle smooth cursor glide vs instant jump">${glideOn ? "Glide" : "Instant"}</button>`;
    if (st.type === "click" || st.type === "double_click") {
      const btn = st.button || "left";
      return `
        <div class="seg-group" role="group" aria-label="Mouse button">
          <button type="button" class="seg-btn ${btn === "left" ? "active" : ""}" data-btn="left">Left</button>
          <button type="button" class="seg-btn ${btn === "right" ? "active" : ""}" data-btn="right">Right</button>
          <button type="button" class="seg-btn ${btn === "middle" ? "active" : ""}" data-btn="middle">Middle</button>
        </div>
        <label class="coord-chip"><span>X</span><input type="number" data-field="x" value="${st.x || 0}" /></label>
        <label class="coord-chip"><span>Y</span><input type="number" data-field="y" value="${st.y || 0}" /></label>
        <button type="button" class="icon-btn" data-pick="xy" title="Pick coordinate on screen">🎯 Pick</button>
        ${glideBtn}
      `;
    }
    if (st.type === "drag") {
      const btn = st.button || "left";
      return `
        <div class="seg-group">
          <button type="button" class="seg-btn ${btn === "left" ? "active" : ""}" data-btn="left">Left</button>
          <button type="button" class="seg-btn ${btn === "right" ? "active" : ""}" data-btn="right">Right</button>
          <button type="button" class="seg-btn ${btn === "middle" ? "active" : ""}" data-btn="middle">Middle</button>
        </div>
        <label class="coord-chip"><span>X1</span><input type="number" data-field="x" value="${st.x || 0}" /></label>
        <label class="coord-chip"><span>Y1</span><input type="number" data-field="y" value="${st.y || 0}" /></label>
        <button type="button" class="icon-btn" data-pick="xy" title="Pick start coordinate on screen">🎯 Start</button>
        <span>→</span>
        <label class="coord-chip"><span>X2</span><input type="number" data-field="x2" value="${st.x2 || 0}" /></label>
        <label class="coord-chip"><span>Y2</span><input type="number" data-field="y2" value="${st.y2 || 0}" /></label>
        <button type="button" class="icon-btn" data-pick="xy2" title="Pick end coordinate on screen">🎯 End</button>
        ${glideBtn}
      `;
    }
    if (st.type === "wheel") {
      const notches = Math.round((st.wheel || -120) / 120);
      return `
        <label class="coord-chip">
          <span>Notches (+up / -down)</span>
          <input type="number" data-field="notches" value="${notches}" />
        </label>
        <label class="coord-chip"><span>X</span><input type="number" data-field="x" value="${st.x || 0}" /></label>
        <label class="coord-chip"><span>Y</span><input type="number" data-field="y" value="${st.y || 0}" /></label>
        <button type="button" class="icon-btn" data-pick="xy" title="Pick scroll coordinate on screen">🎯 Pick</button>
        ${glideBtn}
      `;
    }
    if (st.type === "key") {
      const label = st.keyName || "Press key…";
      return `
        <button type="button" class="key-capture-btn" data-keycap="${idx}" title="Click then press any key or modifier chord">${escapeHtml(label)}</button>
        <label class="coord-chip" title="Key hold duration (ms)">
          <span>Hold</span>
          <input type="number" min="0" max="60000" data-field="holdMs" value="${st.holdMs || 40}" />
          <span>ms</span>
        </label>
      `;
    }
    if (st.type === "text") {
      return `
        <input type="text" class="step-text-input" data-field="text" value="${escapeAttr(st.text || "")}" placeholder="Text to type…" />
      `;
    }
    if (st.type === "wait") {
      return `<span style="color:var(--text-secondary)">Pure wait step (adjust delay on right)</span>`;
    }
    return "";
  }

  function bindRowControls(row, m, st, idx) {
    // Button switchers (Left / Right / Middle)
    row.querySelectorAll("[data-btn]").forEach((btnEl) => {
      btnEl.addEventListener("click", () => {
        pushUndoSnapshot(m);
        st.button = btnEl.getAttribute("data-btn");
        scheduleSaveMacro(m);
        renderEditorPane();
      });
    });

    // Glide vs Instant toggle
    const glideBtn = row.querySelector("[data-glide]");
    if (glideBtn) {
      glideBtn.addEventListener("click", () => {
        pushUndoSnapshot(m);
        st.glide = st.glide === false;
        scheduleSaveMacro(m);
        renderEditorPane();
      });
    }

    // Screen coordinate picker(s)
    row.querySelectorAll("[data-pick]").forEach((pickBtn) => {
      pickBtn.addEventListener("click", async () => {
        const target = pickBtn.getAttribute("data-pick");
        showToast("info", "Click anywhere on screen to capture coordinates (Esc to cancel)…");
        const res = await pickPointAsync();
        if (res && res.ok) {
          pushUndoSnapshot(m);
          if (target === "xy2") {
            st.x2 = res.x;
            st.y2 = res.y;
          } else {
            st.x = res.x;
            st.y = res.y;
          }
          scheduleSaveMacro(m);
          renderEditorPane();
        }
      });
    });

    // Key chord capture button (single active listener, cancels cleanly on blur/click-away/Esc)
    const keyBtn = row.querySelector("[data-keycap]");
    if (keyBtn) {
      keyBtn.addEventListener("click", (e) => {
        e.stopPropagation();
        cancelActiveKeyCapture();
        const prevLabel = st.keyName || "Press key…";
        keyBtn.classList.add("capturing");
        keyBtn.textContent = "Press key chord…";
        const cleanup = () => {
          window.removeEventListener("keydown", onKeyDown, true);
          window.removeEventListener("pointerdown", onOutside, true);
          keyBtn.removeEventListener("blur", onCancel);
          keyBtn.classList.remove("capturing");
          keyBtn.textContent = prevLabel;
        };
        const onCancel = () => {
          cancelActiveKeyCapture();
        };
        const onOutside = (ev) => {
          if (ev.target !== keyBtn) cancelActiveKeyCapture();
        };
        const onKeyDown = (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          if (["Control", "Shift", "Alt", "Meta"].includes(ev.key)) return;
          if (ev.key === "Escape" && !ev.ctrlKey && !ev.altKey && !ev.shiftKey && !ev.metaKey) {
            cancelActiveKeyCapture();
            return;
          }
          activeKeyCaptureCleanup = null;
          cleanup();

          pushUndoSnapshot(m);
          let mods = 0;
          const parts = [];
          if (ev.ctrlKey) {
            mods |= 1;
            parts.push("Ctrl");
          }
          if (ev.altKey) {
            mods |= 2;
            parts.push("Alt");
          }
          if (ev.shiftKey) {
            mods |= 4;
            parts.push("Shift");
          }
          if (ev.metaKey) {
            mods |= 8;
            parts.push("Win");
          }
          const kName = normalizeBrowserKeyName(ev.key, ev.code);
          parts.push(kName);
          st.mods = mods;
          st.key = browserEventToWinVK(ev);
          st.keyName = parts.join("+");
          scheduleSaveMacro(m);
          renderEditorPane();
        };
        activeKeyCaptureCleanup = cleanup;
        window.addEventListener("keydown", onKeyDown, true);
        window.addEventListener("pointerdown", onOutside, true);
        keyBtn.addEventListener("blur", onCancel);
      });
    }

    // Numeric & text field changes
    row.querySelectorAll("input[data-field]").forEach((inp) => {
      inp.addEventListener("focus", () => {
        selectedStepIndex = idx;
      });
      inp.addEventListener("change", () => {
        pushUndoSnapshot(m);
        const f = inp.getAttribute("data-field");
        if (f === "delaySec") {
          const sec = Math.max(0, parseFloat(inp.value) || 0);
          st.delayMs = Math.round(sec * 1000);
          st.delayEdited = sec > 0;
        } else if (f === "x") {
          st.x = parseInt(inp.value, 10) || 0;
        } else if (f === "y") {
          st.y = parseInt(inp.value, 10) || 0;
        } else if (f === "x2") {
          st.x2 = parseInt(inp.value, 10) || 0;
        } else if (f === "y2") {
          st.y2 = parseInt(inp.value, 10) || 0;
        } else if (f === "notches") {
          const n = parseInt(inp.value, 10) || -1;
          st.wheel = n * 120;
        } else if (f === "holdMs") {
          st.holdMs = Math.max(0, parseInt(inp.value, 10) || 0);
        } else if (f === "text") {
          st.text = inp.value;
        }
        scheduleSaveMacro(m);
      });
    });

    // Duplicate step button
    const dupBtn = row.querySelector("[data-step-dup]");
    if (dupBtn) {
      dupBtn.addEventListener("click", () => {
        pushUndoSnapshot(m);
        const copy = JSON.parse(JSON.stringify(st));
        copy.id = "";
        m.steps.splice(idx + 1, 0, copy);
        selectedStepIndex = idx + 1;
        scheduleSaveMacro(m);
        renderEditorPane();
      });
    }

    // Delete step button
    const delBtn = row.querySelector("[data-step-del]");
    if (delBtn) {
      delBtn.addEventListener("click", () => {
        pushUndoSnapshot(m);
        m.steps.splice(idx, 1);
        if (selectedStepIndex >= m.steps.length) {
          selectedStepIndex = m.steps.length - 1;
        }
        scheduleSaveMacro(m);
        renderEditorPane();
      });
    }
  }

  function reorderStep(m, fromIdx, toIdx, insertAfter) {
    pushUndoSnapshot(m);
    const [moved] = m.steps.splice(fromIdx, 1);
    let target = toIdx;
    if (fromIdx < toIdx) target--;
    if (insertAfter) target++;
    if (target < 0) target = 0;
    if (target > m.steps.length) target = m.steps.length;
    m.steps.splice(target, 0, moved);
    selectedStepIndex = target;
    scheduleSaveMacro(m);
    renderEditorPane();
  }

  function normalizeBrowserKeyName(key, code) {
    if (key === " ") return "Space";
    if (key === "Escape") return "Esc";
    if (key === "ArrowUp") return "Up";
    if (key === "ArrowDown") return "Down";
    if (key === "ArrowLeft") return "Left";
    if (key === "ArrowRight") return "Right";
    if (key.length === 1) return key.toUpperCase();
    return key;
  }

  function browserEventToWinVK(ev) {
    const c = ev.code || "";
    if (/^Key[A-Z]$/.test(c)) return c.charCodeAt(3);
    if (/^Digit[0-9]$/.test(c)) return c.charCodeAt(5);
    const fMatch = /^F(\d{1,2})$/.exec(c);
    if (fMatch) {
      const n = parseInt(fMatch[1], 10);
      if (n >= 1 && n <= 24) return 0x6f + n;
    }
    const npMatch = /^Numpad([0-9])$/.exec(c);
    if (npMatch) return 0x60 + parseInt(npMatch[1], 10);
    const map = {
      Backspace: 0x08, Tab: 0x09, Enter: 0x0d, NumpadEnter: 0x0d,
      Pause: 0x13, CapsLock: 0x14, Escape: 0x1b, Space: 0x20,
      PageUp: 0x21, PageDown: 0x22, End: 0x23, Home: 0x24,
      ArrowLeft: 0x25, ArrowUp: 0x26, ArrowRight: 0x27, ArrowDown: 0x28,
      PrintScreen: 0x2c, Insert: 0x2d, Delete: 0x2e,
      NumpadMultiply: 0x6a, NumpadAdd: 0x6b, NumpadSubtract: 0x6d,
      NumpadDecimal: 0x6e, NumpadDivide: 0x6f,
      NumLock: 0x90, ScrollLock: 0x91,
      Semicolon: 0xba, Equal: 0xbb, Comma: 0xbc, Minus: 0xbd,
      Period: 0xbe, Slash: 0xbf, Backquote: 0xc0,
      BracketLeft: 0xdb, Backslash: 0xdc, BracketRight: 0xdd, Quote: 0xde
    };
    if (map[c]) return map[c];
    return ev.keyCode || 0;
  }

  // --- Scheduler Tab ---

  function suggestScheduleName(baseName, excludeSchedId) {
    let base = String(baseName || "").trim();
    if (!base) base = "Scheduled Macro";
    const taken = (cand) => {
      const low = cand.toLowerCase();
      return (appState.schedules || []).some(
        (sc) => (!excludeSchedId || sc.id !== excludeSchedId) && String(sc.name || "").trim().toLowerCase() === low
      );
    };
    if (!taken(base)) return base;
    const root = base.replace(/\s+-\s+\d{2,}$/, "").trim() || base;
    for (let n = 2; ; n++) {
      const suffix = n < 10 ? "0" + n : String(n);
      const cand = `${root} - ${suffix}`;
      if (!taken(cand)) return cand;
    }
  }

  function openSchedulerForMacro(macroId) {
    switchTab("scheduler");
    populateNewScheduleForm(macroId);
  }

  function populateNewScheduleForm(prefillMacroId) {
    activeScheduleEditId = "";
    schedNameUserCustomized = false;
    $("#schedFormTitle").textContent = "Create Schedule";
    $("#btnRunSchedNow").classList.add("hidden");
    $("#btnDeleteSched").classList.add("hidden");
    $("#schedId").value = "";

    const macroSel = $("#schedMacro");
    macroSel.innerHTML = "";
    for (const m of appState.macros || []) {
      const opt = document.createElement("option");
      opt.value = m.id;
      opt.textContent = m.name;
      macroSel.appendChild(opt);
    }
    if (prefillMacroId) {
      macroSel.value = prefillMacroId;
    } else if (appState.activeMacroId) {
      macroSel.value = appState.activeMacroId;
    }

    const selMacro = (appState.macros || []).find((m) => m.id === macroSel.value);
    schedSuggestedName = suggestScheduleName(selMacro ? selMacro.name : "", "");
    $("#schedName").value = schedSuggestedName;
    $("#schedEnabled").checked = true;

    const in5 = new Date(Date.now() + 5 * 60 * 1000);
    $("#schedStart").value = toLocalDateTimeInput(in5);
    $("#schedRepeat").value = "none";
    $("#schedInterval").value = "15m";
    $$("#fieldWeekdays input[type=checkbox]").forEach((cb) => (cb.checked = false));
    $("#schedEnd").value = "never";
    $("#schedEndRuns").value = "10";
    $("#schedEndDuration").value = "2h";
    $("#schedEndUntil").value = "";
    $("#schedWinStart").value = "";
    $("#schedWinEnd").value = "";
    $("#schedPlaysPerRun").value = "1";
    $("#schedPlayGap").value = "1s";
    $("#schedMissed").value = "skip";
    $("#schedOverlap").value = "skip";

    syncScheduleFormVisibility();
    refreshSchedulePreview();
  }

  function loadScheduleIntoForm(sc) {
    activeScheduleEditId = sc.id;
    $("#schedFormTitle").textContent = "Edit Schedule";
    $("#btnRunSchedNow").classList.remove("hidden");
    $("#btnDeleteSched").classList.remove("hidden");
    $("#schedId").value = sc.id;

    const macroSel = $("#schedMacro");
    macroSel.innerHTML = "";
    for (const m of appState.macros || []) {
      const opt = document.createElement("option");
      opt.value = m.id;
      opt.textContent = m.name;
      macroSel.appendChild(opt);
    }
    macroSel.value = sc.macroId;
    const selMacro = (appState.macros || []).find((m) => m.id === sc.macroId);
    const defaultForMacro = suggestScheduleName(selMacro ? selMacro.name : "", sc.id);
    schedSuggestedName = sc.name || defaultForMacro;
    schedNameUserCustomized =
      !!sc.name &&
      selMacro &&
      sc.name.replace(/\s+-\s+\d{2,}$/, "").trim().toLowerCase() !== selMacro.name.trim().toLowerCase();
    $("#schedName").value = sc.name || defaultForMacro;
    $("#schedEnabled").checked = !!sc.enabled;
    $("#schedStart").value = toLocalDateTimeInput(new Date(sc.start));
    $("#schedRepeat").value = sc.repeat || "none";
    $("#schedInterval").value = formatDurationShort(sc.intervalMs || 900000);

    const mask = sc.weekdays || 0;
    $$("#fieldWeekdays input[type=checkbox]").forEach((cb) => {
      const bit = parseInt(cb.getAttribute("data-day"), 10);
      cb.checked = (mask & (1 << bit)) !== 0;
    });

    $("#schedEnd").value = sc.end || "never";
    $("#schedEndRuns").value = String(sc.endRuns || 10);
    $("#schedEndDuration").value = formatDurationShort(sc.endDurationMs || 7200000);
    $("#schedEndUntil").value = sc.endAt ? toLocalDateTimeInput(new Date(sc.endAt)) : "";

    $("#schedWinStart").value = sc.windowStart ? formatHHMM(sc.windowStart) : "";
    $("#schedWinEnd").value = sc.windowEnd ? formatHHMM(sc.windowEnd) : "";
    $("#schedPlaysPerRun").value = String(sc.playsPerRun || 1);
    $("#schedPlayGap").value = formatDurationShort(sc.playGapMs || 1000);
    $("#schedMissed").value = sc.missed || "skip";
    $("#schedOverlap").value = sc.overlap || "skip";

    syncScheduleFormVisibility();
    refreshSchedulePreview();
  }

  function renderSchedulerTab() {
    const macroSel = $("#schedMacro");
    if (macroSel && macroSel.options.length !== (appState.macros || []).length) {
      const cur = macroSel.value;
      macroSel.innerHTML = "";
      for (const m of appState.macros || []) {
        const opt = document.createElement("option");
        opt.value = m.id;
        opt.textContent = m.name;
        macroSel.appendChild(opt);
      }
      if (cur) macroSel.value = cur;
    }

    const listEl = $("#scheduleList");
    listEl.innerHTML = "";
    for (const sc of appState.schedules || []) {
      const card = document.createElement("div");
      card.className = "macro-card" + (sc.id === activeScheduleEditId ? " selected" : "");
      const nextStr = sc.nextRun
        ? "Next: " + new Date(sc.nextRun).toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })
        : sc.enabled
        ? "Finished"
        : "Paused";

      card.innerHTML = `
        <div class="macro-card-top">
          <div class="macro-card-name">${escapeHtml(sc.name || sc.macroName)}</div>
          <label class="toggle-row" title="Enable or pause schedule">
            <input type="checkbox" data-sched-toggle="${sc.id}" ${sc.enabled ? "checked" : ""} />
          </label>
        </div>
        <div class="macro-card-meta">${escapeHtml(sc.macroName)} · ${escapeHtml(sc.summary)}</div>
        <div class="macro-card-meta"><span class="badge">${escapeHtml(nextStr)}</span></div>
      `;

      card.addEventListener("click", (e) => {
        const toggle = e.target.closest("[data-sched-toggle]");
        if (toggle) {
          e.stopPropagation();
          window.apiToggleSchedule(sc.id, toggle.checked).then((snap) => window.__onClickState(snap));
          return;
        }
        loadScheduleIntoForm(sc);
        renderSchedulerTab();
      });

      listEl.appendChild(card);
    }
  }

  function syncScheduleFormVisibility() {
    const rep = $("#schedRepeat").value;
    $("#fieldInterval").classList.toggle("hidden", rep !== "interval");
    $("#fieldWeekdays").classList.toggle("hidden", rep !== "weekly");

    const end = $("#schedEnd").value;
    $("#fieldEndRuns").classList.toggle("hidden", end !== "after_runs");
    $("#fieldEndDuration").classList.toggle("hidden", end !== "for_duration");
    $("#fieldEndUntil").classList.toggle("hidden", end !== "until_time");
  }

  function buildScheduleFromForm() {
    const macroId = $("#schedMacro").value;
    const selMacro = (appState.macros || []).find((m) => m.id === macroId);
    const name = ($("#schedName").value || "").trim() || (selMacro ? selMacro.name : "Scheduled Macro");
    const startVal = $("#schedStart").value;
    const startDate = parseLocalDateTimeInput(startVal);

    let mask = 0;
    $$("#fieldWeekdays input[type=checkbox]").forEach((cb) => {
      if (cb.checked) {
        mask |= 1 << parseInt(cb.getAttribute("data-day"), 10);
      }
    });

    const ws = parseHHMMInput($("#schedWinStart").value);
    const we = parseHHMMInput($("#schedWinEnd").value);
    const endUntilVal = $("#schedEndUntil").value;
    const endAt = endUntilVal ? toLocalISOString(parseLocalDateTimeInput(endUntilVal)) : null;

    return {
      id: $("#schedId").value || "",
      macroId: macroId,
      name: name,
      enabled: $("#schedEnabled").checked,
      start: toLocalISOString(startDate),
      repeat: $("#schedRepeat").value,
      intervalMs: parseDurationToMs($("#schedInterval").value, 900000),
      weekdays: mask,
      windowStart: ws,
      windowEnd: we,
      end: $("#schedEnd").value,
      endRuns: parseInt($("#schedEndRuns").value, 10) || 10,
      endAt: endAt,
      endDurationMs: parseDurationToMs($("#schedEndDuration").value, 7200000),
      playsPerRun: Math.max(1, parseInt($("#schedPlaysPerRun").value, 10) || 1),
      playGapMs: parseDurationToMs($("#schedPlayGap").value, 1000),
      missed: $("#schedMissed").value,
      overlap: $("#schedOverlap").value
    };
  }

  async function refreshSchedulePreview() {
    const ul = $("#schedPreviewList");
    if (!ul || typeof window.apiPreviewSchedule !== "function") return;
    try {
      const sc = buildScheduleFromForm();
      const list = await window.apiPreviewSchedule(sc);
      ul.innerHTML = "";
      if (!list || list.length === 0) {
        ul.innerHTML = `<li>No future runs (check start time or end condition)</li>`;
        return;
      }
      for (const item of list) {
        const li = document.createElement("li");
        li.textContent = item;
        ul.appendChild(li);
      }
    } catch (_) {}
  }

  // --- Activity & Settings Tabs ---

  function renderActivityTab() {
    const wrap = $("#historyList");
    const hist = appState.history || [];
    if (hist.length === 0) {
      wrap.innerHTML = `<div class="empty-state"><p>No macro runs logged yet.</p></div>`;
      return;
    }
    let rows = "";
    for (const h of hist) {
      const dt = new Date(h.time).toLocaleString();
      rows += `
        <tr>
          <td>${escapeHtml(dt)}</td>
          <td><strong>${escapeHtml(h.macroName || "")}</strong></td>
          <td>${escapeHtml(h.trigger || "")}${h.scheduleName ? " (" + escapeHtml(h.scheduleName) + ")" : ""}</td>
          <td><span class="badge">${escapeHtml(h.result || "")}</span></td>
          <td>${escapeHtml(h.detail || "")}</td>
        </tr>
      `;
    }
    wrap.innerHTML = `
      <table class="history-table">
        <thead>
          <tr><th>Time</th><th>Macro</th><th>Trigger</th><th>Result</th><th>Notes</th></tr>
        </thead>
        <tbody>${rows}</tbody>
      </table>
    `;
  }

  function renderSettingsTab() {
    const s = appState.settings || {};
    $("#setRecordMouse").checked = s.recordMouse !== false;
    $("#setRecordKeyboard").checked = s.recordKeyboard !== false;
    $("#setMergeTyping").checked = s.mergeTyping !== false;
    $("#setHideWhilePlaying").checked = s.hideWhilePlaying !== false;
    $("#setWarnSecs").value = String(s.scheduleWarnSecs ?? 5);
    $("#setTheme").value = s.theme || "dark";
    $("#setKeepAwake").checked = !!s.keepAwake;
    $("#setStartWithWin").checked = !!s.startWithWindows;
    $("#lblStorageDir").textContent = appState.storageDir || "";
    updateSystemThemeOptionLabel();

    draftHotkeys = {
      hotkeyRecord: Object.assign({}, s.hotkeyRecord || DEFAULT_HOTKEYS.hotkeyRecord),
      hotkeyPlay: Object.assign({}, s.hotkeyPlay || DEFAULT_HOTKEYS.hotkeyPlay),
      hotkeyAbort: Object.assign({}, s.hotkeyAbort || DEFAULT_HOTKEYS.hotkeyAbort)
    };
    renderDraftHotkeyButtons();
  }

  function renderDraftHotkeyButtons() {
    const r = $("#hkRecord");
    const p = $("#hkPlay");
    const a = $("#hkAbort");
    if (r && draftHotkeys.hotkeyRecord) r.textContent = draftHotkeys.hotkeyRecord.text || "";
    if (p && draftHotkeys.hotkeyPlay) p.textContent = draftHotkeys.hotkeyPlay.text || "";
    if (a && draftHotkeys.hotkeyAbort) a.textContent = draftHotkeys.hotkeyAbort.text || "";
  }

  // --- Navigation & Event Wiring ---

  function switchTab(tabName) {
    $$(".nav-item").forEach((b) => b.classList.toggle("active", b.getAttribute("data-tab") === tabName));
    $$(".tab-view").forEach((v) => v.classList.toggle("active", v.id === "tab-" + tabName));
    if (tabName === "scheduler" && !activeScheduleEditId) {
      populateNewScheduleForm(appState.activeMacroId);
    }
  }

  function initEvents() {
    $$(".nav-item").forEach((btn) => {
      btn.addEventListener("click", () => switchTab(btn.getAttribute("data-tab")));
    });

    $("#btnRecord").addEventListener("click", () => window.apiToggleRecord(""));
    $("#btnNewRecording").addEventListener("click", () => window.apiToggleRecord(""));
    $("#btnAppendRec").addEventListener("click", () => {
      const m = currentMacro();
      if (m) window.apiToggleRecord(m.id);
    });

    $("#btnPlay").addEventListener("click", () => {
      const m = currentMacro();
      if (m) window.apiStartPlay(m.id, $("#inpCountdown").value, 0);
    });

    $("#btnAbort").addEventListener("click", () => window.apiAbort());

    $("#btnNewBlankMacro").addEventListener("click", async () => {
      await window.apiCreateMacro("");
      showToast("success", "Created new blank macro");
    });

    $("#inpSearchMacros").addEventListener("input", renderMacroPanel);

    $("#inpMacroName").addEventListener("change", () => {
      const m = currentMacro();
      if (!m) return;
      const val = $("#inpMacroName").value.trim();
      if (!val) {
        $("#inpMacroName").value = m.name;
        showToast("error", "Macro name cannot be empty");
        return;
      }
      pushUndoSnapshot(m);
      m.name = val;
      scheduleSaveMacro(m);
    });

    $("#inpMacroNotes").addEventListener("change", () => {
      const m = currentMacro();
      if (!m) return;
      pushUndoSnapshot(m);
      m.notes = $("#inpMacroNotes").value.trim();
      scheduleSaveMacro(m);
    });

    $("#selMacroSpeed").addEventListener("change", () => {
      const m = currentMacro();
      if (!m) return;
      pushUndoSnapshot(m);
      m.speed = parseFloat($("#selMacroSpeed").value) || 1.0;
      scheduleSaveMacro(m);
    });

    $("#btnScheduleThis").addEventListener("click", () => {
      const m = currentMacro();
      if (m) openSchedulerForMacro(m.id);
    });

    $("#btnTestFromHere").addEventListener("click", () => {
      const m = currentMacro();
      if (!m) return;
      const idx = selectedStepIndex >= 0 ? selectedStepIndex : 0;
      window.apiStartPlay(m.id, $("#inpCountdown").value, idx);
    });

    // Insert Step Dropdown
    $("#btnInsertStep").addEventListener("click", (e) => {
      e.stopPropagation();
      $("#menuInsertStep").classList.toggle("hidden");
    });
    document.addEventListener("click", () => $("#menuInsertStep").classList.add("hidden"));

    $$("#menuInsertStep [data-insert]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const m = currentMacro();
        if (!m) return;
        pushUndoSnapshot(m);
        const kind = btn.getAttribute("data-insert");
        const newStep = createDefaultStep(kind);
        const insertAt = selectedStepIndex >= 0 ? selectedStepIndex + 1 : m.steps.length;
        m.steps.splice(insertAt, 0, newStep);
        selectedStepIndex = insertAt;
        scheduleSaveMacro(m);
        renderEditorPane();
      });
    });

    // Undo / Redo
    $("#btnUndo").addEventListener("click", doUndo);
    $("#btnRedo").addEventListener("click", doRedo);
    window.addEventListener("keydown", (e) => {
      if (e.ctrlKey && e.key.toLowerCase() === "z") {
        if (document.activeElement && ["INPUT", "TEXTAREA"].includes(document.activeElement.tagName)) return;
        e.preventDefault();
        doUndo();
      } else if (e.ctrlKey && e.key.toLowerCase() === "y") {
        if (document.activeElement && ["INPUT", "TEXTAREA"].includes(document.activeElement.tagName)) return;
        e.preventDefault();
        doRedo();
      } else if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
        const m = currentMacro();
        if (!m || selectedStepIndex < 0) return;
        e.preventDefault();
        const dir = e.key === "ArrowUp" ? -1 : 1;
        const target = selectedStepIndex + dir;
        if (target >= 0 && target < m.steps.length) {
          reorderStep(m, selectedStepIndex, target, dir > 0);
        }
      }
    });

    // Export / Import JSON Modal (native <dialog>)
    const jsonModal = $("#jsonModal");
    if (jsonModal && !("closedBy" in HTMLDialogElement.prototype)) {
      const outside = (e) => {
        const r = jsonModal.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressedOutside = false;
      jsonModal.addEventListener("pointerdown", (e) => {
        pressedOutside = outside(e);
      });
      jsonModal.addEventListener("pointerup", (e) => {
        if (pressedOutside && outside(e)) jsonModal.close();
      });
    }

    $("#btnExportMacro").addEventListener("click", async () => {
      const m = currentMacro();
      if (!m) return;
      const jsonStr = await window.apiExportMacroJSON(m.id);
      $("#jsonModalTitle").textContent = "Export Macro JSON — " + m.name;
      $("#txtModalJSON").value = jsonStr;
      $("#txtModalJSON").readOnly = true;
      $("#btnModalCopy").classList.remove("hidden");
      $("#btnModalImportConfirm").classList.add("hidden");
      jsonModal.showModal();
    });

    $("#btnImportMacro").addEventListener("click", () => {
      $("#jsonModalTitle").textContent = "Import Macro JSON";
      $("#txtModalJSON").value = "";
      $("#txtModalJSON").readOnly = false;
      $("#btnModalCopy").classList.add("hidden");
      $("#btnModalImportConfirm").classList.remove("hidden");
      jsonModal.showModal();
    });

    $("#btnCloseModal").addEventListener("click", () => jsonModal.close());
    $("#btnModalCopy").addEventListener("click", () => {
      navigator.clipboard.writeText($("#txtModalJSON").value);
      showToast("success", "Copied JSON to clipboard");
    });
    $("#btnModalImportConfirm").addEventListener("click", async () => {
      try {
        await window.apiImportMacroJSON($("#txtModalJSON").value);
        jsonModal.close();
        showToast("success", "Imported macro");
      } catch (e) {
        showToast("error", String(e));
      }
    });

    // Scheduler Form Events
    $("#btnNewSchedule").addEventListener("click", () => populateNewScheduleForm(appState.activeMacroId));
    $("#schedMacro").addEventListener("change", () => {
      const selMacro = (appState.macros || []).find((m) => m.id === $("#schedMacro").value);
      const nextSuggested = suggestScheduleName(selMacro ? selMacro.name : "", activeScheduleEditId);
      const curVal = ($("#schedName").value || "").trim();
      if (!schedNameUserCustomized || curVal === "" || curVal === schedSuggestedName) {
        schedSuggestedName = nextSuggested;
        $("#schedName").value = nextSuggested;
        schedNameUserCustomized = false;
      }
      refreshSchedulePreview();
    });
    $("#schedName").addEventListener("input", () => {
      const curVal = ($("#schedName").value || "").trim();
      schedNameUserCustomized = curVal !== "" && curVal !== schedSuggestedName;
    });
    $("#schedRepeat").addEventListener("change", () => {
      syncScheduleFormVisibility();
      refreshSchedulePreview();
    });
    $("#schedEnd").addEventListener("change", () => {
      syncScheduleFormVisibility();
      refreshSchedulePreview();
    });
    $("#formSchedule").addEventListener("input", () => refreshSchedulePreview());

    $$(".quick-chips .chip").forEach((chip) => {
      chip.addEventListener("click", () => {
        if (chip.hasAttribute("data-plus-min")) {
          const mins = parseInt(chip.getAttribute("data-plus-min"), 10);
          $("#schedStart").value = toLocalDateTimeInput(new Date(Date.now() + mins * 60000));
        } else if (chip.hasAttribute("data-tomorrow")) {
          const d = new Date();
          d.setDate(d.getDate() + 1);
          d.setHours(9, 0, 0, 0);
          $("#schedStart").value = toLocalDateTimeInput(d);
        }
        refreshSchedulePreview();
      });
    });

    $("#formSchedule").addEventListener("submit", async (e) => {
      e.preventDefault();
      try {
        const sc = buildScheduleFromForm();
        const saved = await window.apiSaveSchedule(sc);
        // After saving a schedule, advance to a fresh schedule form so the label
        // immediately increments (e.g. "Macro ... - 02") instead of offering the same name twice.
        populateNewScheduleForm(saved.macroId);
        showToast("success", "Saved schedule: " + saved.name);
      } catch (err) {
        showToast("error", String(err));
      }
    });

    $("#btnRunSchedNow").addEventListener("click", async () => {
      if (!activeScheduleEditId) return;
      await window.apiRunScheduleNow(activeScheduleEditId);
      showToast("info", "Triggered schedule");
    });

    $("#btnDeleteSched").addEventListener("click", async () => {
      if (!activeScheduleEditId) return;
      const sc = (appState.schedules || []).find((x) => x.id === activeScheduleEditId);
      const label = sc ? (sc.name || sc.macroName) : "this schedule";
      const ok = await confirmAction({
        title: "Delete Schedule",
        message: `Delete schedule "${label}"? This cannot be undone.`,
        confirmLabel: "Delete"
      });
      if (!ok) return;
      const snap = await window.apiDeleteSchedule(activeScheduleEditId);
      activeScheduleEditId = "";
      window.__onClickState(snap);
      populateNewScheduleForm(appState.activeMacroId);
      showToast("info", "Deleted schedule");
    });

    $("#btnClearHistory").addEventListener("click", async () => {
      if (!(appState.history || []).length) return;
      const ok = await confirmAction({
        title: "Clear Activity Log",
        message: "Clear all execution history entries? This cannot be undone.",
        confirmLabel: "Clear Log"
      });
      if (!ok) return;
      const snap = await window.apiClearHistory();
      window.__onClickState(snap);
      showToast("info", "Activity log cleared");
    });

    // Track unsaved edits in Settings tab so background state pushes don't clobber them
    const settingsTab = $("#tab-settings");
    if (settingsTab) {
      settingsTab.addEventListener("input", () => { settingsDirty = true; });
      settingsTab.addEventListener("change", () => { settingsDirty = true; });
    }

    // Settings Hotkey Capture buttons
    $$("[data-hotkey]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        cancelActiveKeyCapture();
        const field = btn.getAttribute("data-hotkey");
        const prevText = (draftHotkeys[field] && draftHotkeys[field].text) || btn.textContent;
        btn.classList.add("capturing");
        btn.textContent = "Press modifier + key…";
        const cleanup = () => {
          window.removeEventListener("keydown", onKeyDown, true);
          window.removeEventListener("pointerdown", onOutside, true);
          btn.removeEventListener("blur", onCancel);
          btn.classList.remove("capturing");
          btn.textContent = (draftHotkeys[field] && draftHotkeys[field].text) || prevText;
        };
        const onCancel = () => cancelActiveKeyCapture();
        const onOutside = (ev) => {
          if (ev.target !== btn) cancelActiveKeyCapture();
        };
        const onKeyDown = (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          if (["Control", "Shift", "Alt", "Meta"].includes(ev.key)) return;
          if (ev.key === "Escape" && !ev.ctrlKey && !ev.altKey && !ev.shiftKey && !ev.metaKey) {
            cancelActiveKeyCapture();
            return;
          }
          // Win32 RegisterHotKey constants: MOD_ALT=1, MOD_CONTROL=2, MOD_SHIFT=4, MOD_WIN=8
          let mods = 0;
          const parts = [];
          if (ev.ctrlKey) { mods |= 2; parts.push("Ctrl"); }
          if (ev.altKey) { mods |= 1; parts.push("Alt"); }
          if (ev.shiftKey) { mods |= 4; parts.push("Shift"); }
          if (ev.metaKey) { mods |= 8; parts.push("Win"); }
          if (mods === 0) {
            showToast("warn", "Include at least one modifier key (Ctrl, Alt, Shift, or Win).");
            return;
          }
          const vk = browserEventToWinVK(ev);
          if (!vk) return;
          parts.push(normalizeBrowserKeyName(ev.key, ev.code));
          draftHotkeys[field] = { mods: mods, vk: vk, text: parts.join("+") };
          settingsDirty = true;
          activeKeyCaptureCleanup = null;
          cleanup();
          renderDraftHotkeyButtons();
        };
        activeKeyCaptureCleanup = cleanup;
        window.addEventListener("keydown", onKeyDown, true);
        window.addEventListener("pointerdown", onOutside, true);
        btn.addEventListener("blur", onCancel);
      });
    });

    $("#btnResetHotkeys").addEventListener("click", () => {
      cancelActiveKeyCapture();
      draftHotkeys = {
        hotkeyRecord: Object.assign({}, DEFAULT_HOTKEYS.hotkeyRecord),
        hotkeyPlay: Object.assign({}, DEFAULT_HOTKEYS.hotkeyPlay),
        hotkeyAbort: Object.assign({}, DEFAULT_HOTKEYS.hotkeyAbort)
      };
      settingsDirty = true;
      renderDraftHotkeyButtons();
    });

    $("#btnSaveSettings").addEventListener("click", async () => {
      try {
        const cfg = Object.assign({}, appState.settings, {
          recordMouse: $("#setRecordMouse").checked,
          recordKeyboard: $("#setRecordKeyboard").checked,
          mergeTyping: $("#setMergeTyping").checked,
          hideWhilePlaying: $("#setHideWhilePlaying").checked,
          scheduleWarnSecs: Math.max(0, Math.min(60, parseInt($("#setWarnSecs").value, 10) || 0)),
          theme: $("#setTheme").value,
          keepAwake: $("#setKeepAwake").checked,
          startWithWindows: $("#setStartWithWin").checked,
          defaultCountdown: $("#inpCountdown").value || "5s",
          hotkeyRecord: draftHotkeys.hotkeyRecord || DEFAULT_HOTKEYS.hotkeyRecord,
          hotkeyPlay: draftHotkeys.hotkeyPlay || DEFAULT_HOTKEYS.hotkeyPlay,
          hotkeyAbort: draftHotkeys.hotkeyAbort || DEFAULT_HOTKEYS.hotkeyAbort
        });
        const snap = await window.apiSaveSettings(cfg);
        settingsDirty = false;
        window.__onClickState(snap);
        showToast("success", "Settings saved");
      } catch (err) {
        showToast("error", String(err));
      }
    });

    colorSchemeMQL.addEventListener("change", () => {
      updateSystemThemeOptionLabel();
      if ((appState.settings && appState.settings.theme) === "system") {
        applyTheme("system");
      }
    });
  }

  function doUndo() {
    const m = currentMacro();
    if (!m || undoStack.length === 0) return;
    redoStack.push(JSON.stringify(m));
    const prev = JSON.parse(undoStack.pop());
    Object.assign(m, prev);
    updateUndoRedoButtons();
    scheduleSaveMacro(m);
    renderEditorPane();
  }

  function doRedo() {
    const m = currentMacro();
    if (!m || redoStack.length === 0) return;
    undoStack.push(JSON.stringify(m));
    const next = JSON.parse(redoStack.pop());
    Object.assign(m, next);
    updateUndoRedoButtons();
    scheduleSaveMacro(m);
    renderEditorPane();
  }

  function createDefaultStep(kind) {
    switch (kind) {
      case "click":
      case "double_click":
        return { type: kind, button: "left", x: 500, y: 400, delayMs: 250, holdMs: 40, glide: true };
      case "drag":
        return { type: "drag", button: "left", x: 400, y: 400, x2: 650, y2: 400, delayMs: 250, holdMs: 250, glide: true };
      case "key":
        return { type: "key", key: 13, keyName: "Enter", mods: 0, delayMs: 200, holdMs: 40 };
      case "text":
        return { type: "text", text: "Hello", delayMs: 200 };
      case "wheel":
        return { type: "wheel", wheel: -360, x: 500, y: 400, delayMs: 200, glide: true };
      case "wait":
      default:
        return { type: "wait", delayMs: 1000 };
    }
  }

  function parseLocalDateTimeInput(val) {
    if (!val) return new Date(Date.now() + 60000);
    const parts = String(val).trim().split("T");
    if (parts.length === 2) {
      const dParts = parts[0].split("-").map((x) => parseInt(x, 10));
      const tParts = parts[1].split(":").map((x) => parseInt(x, 10));
      if (dParts.length === 3 && tParts.length >= 2) {
        return new Date(
          dParts[0],
          dParts[1] - 1,
          dParts[2],
          tParts[0],
          tParts[1],
          tParts[2] || 0
        );
      }
    }
    return new Date(val);
  }

  function toLocalISOString(d) {
    if (!d || isNaN(d.getTime())) return null;
    const pad = (n) => String(n).padStart(2, "0");
    const off = -d.getTimezoneOffset();
    const sign = off >= 0 ? "+" : "-";
    const absOff = Math.abs(off);
    const offH = pad(Math.floor(absOff / 60));
    const offM = pad(absOff % 60);
    return (
      d.getFullYear() +
      "-" +
      pad(d.getMonth() + 1) +
      "-" +
      pad(d.getDate()) +
      "T" +
      pad(d.getHours()) +
      ":" +
      pad(d.getMinutes()) +
      ":" +
      pad(d.getSeconds()) +
      sign +
      offH +
      ":" +
      offM
    );
  }

  function toLocalDateTimeInput(d) {
    if (!d || isNaN(d.getTime())) return "";
    const pad = (n) => String(n).padStart(2, "0");
    return (
      d.getFullYear() +
      "-" +
      pad(d.getMonth() + 1) +
      "-" +
      pad(d.getDate()) +
      "T" +
      pad(d.getHours()) +
      ":" +
      pad(d.getMinutes()) +
      ":" +
      pad(d.getSeconds())
    );
  }

  function formatHHMM(tod) {
    return String(tod.hour || 0).padStart(2, "0") + ":" + String(tod.minute || 0).padStart(2, "0");
  }

  function parseHHMMInput(val) {
    if (!val || !val.includes(":")) return null;
    const [h, m] = val.split(":").map((x) => parseInt(x, 10) || 0);
    return { hour: h, minute: m };
  }

  function parseDurationToMs(s, fallbackMs) {
    s = String(s || "").trim().toLowerCase();
    if (!s) return fallbackMs;
    if (/^\d+(?:\.\d+)?$/.test(s)) return Math.round(parseFloat(s) * 1000);
    let totalSec = 0;
    const re = /(\d+(?:\.\d+)?)\s*([hms])/g;
    let match;
    let saw = false;
    while ((match = re.exec(s)) !== null) {
      saw = true;
      const n = parseFloat(match[1]);
      const u = match[2];
      if (u === "h") totalSec += n * 3600;
      else if (u === "m") totalSec += n * 60;
      else totalSec += n;
    }
    return saw ? Math.round(totalSec * 1000) : fallbackMs;
  }

  function formatDurationShort(ms) {
    const rawSec = Math.max(0, (ms || 0) / 1000);
    if (rawSec < 60) {
      return Number.isInteger(rawSec) ? `${rawSec}s` : `${rawSec.toFixed(1).replace(/\.0$/, "")}s`;
    }
    const sec = Math.round(rawSec);
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    const s = sec % 60;
    let out = [];
    if (h > 0) out.push(h + "h");
    if (m > 0) out.push(m + "m");
    if (s > 0) out.push(s + "s");
    return out.join(" ");
  }

  function escapeHtml(s) {
    return String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
  }

  function escapeAttr(s) {
    return escapeHtml(s).replace(/"/g, "&quot;");
  }

  window.addEventListener("DOMContentLoaded", async () => {
    initEvents();
    if (typeof window.apiGetState === "function") {
      const snap = await window.apiGetState();
      if (snap && snap.settings && snap.settings.defaultCountdown) {
        $("#inpCountdown").value = snap.settings.defaultCountdown;
      }
      window.__onClickState(snap);
    }
  });
})();
