// Scripted — High-Fidelity Scriptable.app JavaScript Runtime
// Implements Scriptable's widget, graphics, networking, storage, and utility APIs
// backed by Go's localhost proxy (/api/proxy, /api/fs, /api/keychain).
(function (global) {
  const SYS_FONT = '"Segoe UI Variable Text", "Segoe UI", -apple-system, BlinkMacSystemFont, system-ui, sans-serif';
  const MONO_FONT = '"Cascadia Mono", "Consolas", "SF Mono", ui-monospace, monospace';
  const ROUNDED_FONT = '"Segoe UI Variable Display", "Segoe UI", ui-rounded, system-ui, sans-serif';
  const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
  const MAX_COMPILED_CACHE = 8;
  const compiledRunnerCache = new Map();

  function hashSourceKey(keysLen, src) {
    let h1 = 0x811c9dc5;
    let h2 = 0x9e3779b9;
    const n = src.length;
    for (let i = 0; i < n; i++) {
      const c = src.charCodeAt(i);
      h1 = Math.imul(h1 ^ c, 0x01000193);
      h2 = Math.imul(h2 + c, 0x85ebca6b) ^ (h2 >>> 13);
    }
    return `${keysLen}:${n}:${h1 >>> 0}:${h2 >>> 0}`;
  }

  function getCompiledRunner(keys, source) {
    const cacheKey = hashSourceKey(keys.length, source);
    let fn = compiledRunnerCache.get(cacheKey);
    if (!fn) {
      fn = new AsyncFunction(...keys, source);
      if (compiledRunnerCache.size >= MAX_COMPILED_CACHE) {
        const oldestKey = compiledRunnerCache.keys().next().value;
        compiledRunnerCache.delete(oldestKey);
      }
      compiledRunnerCache.set(cacheKey, fn);
    }
    return fn;
  }

  // --- Geometry ---
  class Point {
    constructor(x = 0, y = 0) {
      this.x = Number(x) || 0;
      this.y = Number(y) || 0;
    }
  }

  class Size {
    constructor(width = 0, height = 0) {
      this.width = Number(width) || 0;
      this.height = Number(height) || 0;
    }
  }

  class Rect {
    constructor(x = 0, y = 0, width = 0, height = 0) {
      this.x = Number(x) || 0;
      this.y = Number(y) || 0;
      this.width = Number(width) || 0;
      this.height = Number(height) || 0;
    }
    get minX() { return this.x; }
    get minY() { return this.y; }
    get maxX() { return this.x + this.width; }
    get maxY() { return this.y + this.height; }
    get origin() { return new Point(this.x, this.y); }
    get size() { return new Size(this.width, this.height); }
  }

  // --- Color ---
  function parseHex(hexStr) {
    let s = String(hexStr || "#000000").trim().replace(/^#/, "");
    if (s.length === 3) {
      s = s[0] + s[0] + s[1] + s[1] + s[2] + s[2];
    } else if (s.length === 4) {
      s = s[0] + s[0] + s[1] + s[1] + s[2] + s[2] + s[3] + s[3];
    }
    const r = parseInt(s.slice(0, 2), 16) || 0;
    const g = parseInt(s.slice(2, 4), 16) || 0;
    const b = parseInt(s.slice(4, 6), 16) || 0;
    let a = 1;
    if (s.length >= 8) {
      a = (parseInt(s.slice(6, 8), 16) || 0) / 255;
    }
    return { r, g, b, a };
  }

  function colorToCSS(c) {
    if (!c) return null;
    if (typeof c.toCSS === "function") return c.toCSS();
    if (typeof c === "string") return c;
    return null;
  }

  // --- LinearGradient ---
  class LinearGradient {
    constructor() {
      this.colors = [];
      this.locations = [];
      this.startPoint = new Point(0, 0);
      this.endPoint = new Point(0, 1);
    }
    toCSS() {
      if (!Array.isArray(this.colors) || this.colors.length === 0) return "";
      const sp = this.startPoint || new Point(0, 0);
      const ep = this.endPoint || new Point(0, 1);
      const dx = ep.x - sp.x;
      const dy = ep.y - sp.y;
      const angle = (Math.atan2(dy, dx) * 180) / Math.PI + 90;
      const stops = this.colors.map((col, idx) => {
        const css = colorToCSS(col) || "#000000";
        if (Array.isArray(this.locations) && this.locations[idx] !== undefined) {
          return `${css} ${(Number(this.locations[idx]) * 100).toFixed(1)}%`;
        }
        return css;
      });
      return `linear-gradient(${angle.toFixed(1)}deg, ${stops.join(", ")})`;
    }
  }

  // --- Font ---
  class Font {
    constructor(name, size) {
      this.name = name || "";
      this.size = Number(size) || 14;
      this.weight = 400;
      this.style = "normal";
      this.family = name ? `"${name}", ${SYS_FONT}` : SYS_FONT;
      this.monospaced = false;
    }
    toCanvasFont() {
      return `${this.style} ${this.weight} ${this.size}px ${this.family}`;
    }
    static _make(size, weight, family, style = "normal", mono = false) {
      const f = new Font("", size);
      f.weight = weight;
      f.family = family;
      f.style = style;
      f.monospaced = mono;
      return f;
    }
    static systemFont(s) { return Font._make(s, 400, SYS_FONT); }
    static ultraLightSystemFont(s) { return Font._make(s, 100, SYS_FONT); }
    static thinSystemFont(s) { return Font._make(s, 200, SYS_FONT); }
    static lightSystemFont(s) { return Font._make(s, 300, SYS_FONT); }
    static regularSystemFont(s) { return Font._make(s, 400, SYS_FONT); }
    static mediumSystemFont(s) { return Font._make(s, 500, SYS_FONT); }
    static semiboldSystemFont(s) { return Font._make(s, 600, SYS_FONT); }
    static boldSystemFont(s) { return Font._make(s, 700, SYS_FONT); }
    static heavySystemFont(s) { return Font._make(s, 800, SYS_FONT); }
    static blackSystemFont(s) { return Font._make(s, 900, SYS_FONT); }
    static italicSystemFont(s) { return Font._make(s, 400, SYS_FONT, "italic"); }

    static ultraLightMonospacedSystemFont(s) { return Font._make(s, 100, MONO_FONT, "normal", true); }
    static thinMonospacedSystemFont(s) { return Font._make(s, 200, MONO_FONT, "normal", true); }
    static lightMonospacedSystemFont(s) { return Font._make(s, 300, MONO_FONT, "normal", true); }
    static regularMonospacedSystemFont(s) { return Font._make(s, 400, MONO_FONT, "normal", true); }
    static mediumMonospacedSystemFont(s) { return Font._make(s, 500, MONO_FONT, "normal", true); }
    static semiboldMonospacedSystemFont(s) { return Font._make(s, 600, MONO_FONT, "normal", true); }
    static boldMonospacedSystemFont(s) { return Font._make(s, 700, MONO_FONT, "normal", true); }
    static heavyMonospacedSystemFont(s) { return Font._make(s, 800, MONO_FONT, "normal", true); }
    static blackMonospacedSystemFont(s) { return Font._make(s, 900, MONO_FONT, "normal", true); }

    static ultraLightRoundedSystemFont(s) { return Font._make(s, 100, ROUNDED_FONT); }
    static thinRoundedSystemFont(s) { return Font._make(s, 200, ROUNDED_FONT); }
    static lightRoundedSystemFont(s) { return Font._make(s, 300, ROUNDED_FONT); }
    static regularRoundedSystemFont(s) { return Font._make(s, 400, ROUNDED_FONT); }
    static mediumRoundedSystemFont(s) { return Font._make(s, 500, ROUNDED_FONT); }
    static semiboldRoundedSystemFont(s) { return Font._make(s, 600, ROUNDED_FONT); }
    static boldRoundedSystemFont(s) { return Font._make(s, 700, ROUNDED_FONT); }
    static heavyRoundedSystemFont(s) { return Font._make(s, 800, ROUNDED_FONT); }
    static blackRoundedSystemFont(s) { return Font._make(s, 900, ROUNDED_FONT); }

    static largeTitle() { return Font.regularSystemFont(34); }
    static title1() { return Font.regularSystemFont(28); }
    static title2() { return Font.regularSystemFont(22); }
    static title3() { return Font.regularSystemFont(20); }
    static headline() { return Font.semiboldSystemFont(17); }
    static subheadline() { return Font.regularSystemFont(15); }
    static body() { return Font.regularSystemFont(17); }
    static callout() { return Font.regularSystemFont(16); }
    static footnote() { return Font.regularSystemFont(13); }
    static caption1() { return Font.regularSystemFont(12); }
    static caption2() { return Font.regularSystemFont(11); }
  }

  // --- Path ---
  class Path {
    constructor() {
      this._ops = [];
    }
    move(pt) { this._ops.push({ t: "move", x: pt.x, y: pt.y }); }
    addLine(pt) { this._ops.push({ t: "line", x: pt.x, y: pt.y }); }
    addLines(pts) {
      if (!Array.isArray(pts) || pts.length === 0) return;
      this.move(pts[0]);
      for (let i = 1; i < pts.length; i++) this.addLine(pts[i]);
    }
    addRect(rect) { this._ops.push({ t: "rect", r: rect }); }
    addRects(rects) { (rects || []).forEach((r) => this.addRect(r)); }
    addEllipse(rect) { this._ops.push({ t: "ellipse", r: rect }); }
    addRoundedRect(rect, cornerWidth, cornerHeight) {
      this._ops.push({ t: "rrect", r: rect, rx: Number(cornerWidth) || 0, ry: Number(cornerHeight ?? cornerWidth) || 0 });
    }
    addCurve(point, control1, control2) {
      this._ops.push({ t: "bezier", p: point, c1: control1, c2: control2 });
    }
    addQuadCurve(point, control) {
      this._ops.push({ t: "quad", p: point, c: control });
    }
    closeSubpath() { this._ops.push({ t: "close" }); }

    _replay(ctx) {
      for (const op of this._ops) {
        switch (op.t) {
          case "move": ctx.moveTo(op.x, op.y); break;
          case "line": ctx.lineTo(op.x, op.y); break;
          case "rect": ctx.rect(op.r.x, op.r.y, op.r.width, op.r.height); break;
          case "ellipse":
            ctx.ellipse(
              op.r.x + op.r.width / 2,
              op.r.y + op.r.height / 2,
              Math.abs(op.r.width / 2),
              Math.abs(op.r.height / 2),
              0, 0, Math.PI * 2
            );
            break;
          case "rrect": {
            const { x, y, width: w, height: h } = op.r;
            const rx = Math.min(Math.max(0, op.rx), w / 2);
            const ry = Math.min(Math.max(0, op.ry), h / 2);
            ctx.moveTo(x + rx, y);
            ctx.lineTo(x + w - rx, y);
            ctx.quadraticCurveTo(x + w, y, x + w, y + ry);
            ctx.lineTo(x + w, y + h - ry);
            ctx.quadraticCurveTo(x + w, y + h, x + w - rx, y + h);
            ctx.lineTo(x + rx, y + h);
            ctx.quadraticCurveTo(x, y + h, x, y + h - ry);
            ctx.lineTo(x, y + ry);
            ctx.quadraticCurveTo(x, y, x + rx, y);
            ctx.closePath();
            break;
          }
          case "bezier":
            ctx.bezierCurveTo(op.c1.x, op.c1.y, op.c2.x, op.c2.y, op.p.x, op.p.y);
            break;
          case "quad":
            ctx.quadraticCurveTo(op.c.x, op.c.y, op.p.x, op.p.y);
            break;
          case "close":
            ctx.closePath();
            break;
        }
      }
    }
  }

  // --- Widget Elements ---
  class WidgetSpacer {
    constructor(length = null) {
      this._type = "spacer";
      this.length = length !== undefined && length !== null ? Number(length) : null;
    }
  }

  class WidgetText {
    constructor(text) {
      this._type = "text";
      this.text = String(text ?? "");
      this.textColor = null;
      this.font = null;
      this.textOpacity = 1;
      this.lineLimit = 0;
      this.minimumScaleFactor = 1;
      this.shadowColor = null;
      this.shadowRadius = 0;
      this.shadowOffset = new Point(0, 0);
      this.url = null;
      this._align = "left";
    }
    leftAlignText() { this._align = "left"; }
    centerAlignText() { this._align = "center"; }
    rightAlignText() { this._align = "right"; }
  }

  class WidgetDate {
    constructor(date) {
      this._type = "date";
      this.date = date instanceof Date ? date : new Date(date || Date.now());
      this.textColor = null;
      this.font = null;
      this.textOpacity = 1;
      this.lineLimit = 0;
      this.minimumScaleFactor = 1;
      this.shadowColor = null;
      this.shadowRadius = 0;
      this.shadowOffset = new Point(0, 0);
      this.url = null;
      this._align = "left";
      this._dateStyle = "date";
    }
    leftAlignText() { this._align = "left"; }
    centerAlignText() { this._align = "center"; }
    rightAlignText() { this._align = "right"; }
    applyTimeStyle() { this._dateStyle = "time"; }
    applyDateStyle() { this._dateStyle = "date"; }
    applyRelativeStyle() { this._dateStyle = "relative"; }
    applyOffsetStyle() { this._dateStyle = "offset"; }
    applyTimerStyle() { this._dateStyle = "timer"; }
  }

  class WidgetImage {
    constructor(image) {
      this._type = "image";
      this.image = image;
      this.resizable = true;
      this.imageSize = null;
      this.imageOpacity = 1;
      this.cornerRadius = 0;
      this.borderWidth = 0;
      this.borderColor = null;
      this.containerRelativeShape = false;
      this.tintColor = null;
      this.url = null;
      this._align = "left";
      this._contentMode = "fit";
    }
    leftAlignImage() { this._align = "left"; }
    centerAlignImage() { this._align = "center"; }
    rightAlignImage() { this._align = "right"; }
    applyFittingContentMode() { this._contentMode = "fit"; }
    applyFillingContentMode() { this._contentMode = "fill"; }
  }

  class WidgetStack {
    constructor() {
      this._type = "stack";
      this._children = [];
      this._direction = "row"; // Scriptable stacks default to horizontal!
      this._alignContent = "flex-start";
      this._padding = null;
      this.backgroundColor = null;
      this.backgroundImage = null;
      this.backgroundGradient = null;
      this.spacing = 0;
      this.size = null;
      this.cornerRadius = 0;
      this.borderWidth = 0;
      this.borderColor = null;
      this.url = null;
    }
    addText(text) { const el = new WidgetText(text); this._children.push(el); return el; }
    addDate(date) { const el = new WidgetDate(date); this._children.push(el); return el; }
    addImage(img) { const el = new WidgetImage(img); this._children.push(el); return el; }
    addStack() { const el = new WidgetStack(); this._children.push(el); return el; }
    addSpacer(len) { const el = new WidgetSpacer(len); this._children.push(el); return el; }
    setPadding(top, leading, bottom, trailing) {
      this._padding = [Number(top) || 0, Number(trailing) || 0, Number(bottom) || 0, Number(leading) || 0];
    }
    useDefaultPadding() { this._padding = [8, 8, 8, 8]; }
    topAlignContent() { this._alignContent = "flex-start"; }
    centerAlignContent() { this._alignContent = "center"; }
    bottomAlignContent() { this._alignContent = "flex-end"; }
    layoutHorizontally() { this._direction = "row"; }
    layoutVertically() { this._direction = "column"; }
  }

  class DateFormatter {
    constructor() {
      this.dateFormat = "";
      this.locale = navigator.language || "en-US";
      this._dateStyle = undefined;
      this._timeStyle = undefined;
    }
    useNoDateStyle() { this._dateStyle = undefined; }
    useShortDateStyle() { this._dateStyle = "short"; }
    useMediumDateStyle() { this._dateStyle = "medium"; }
    useLongDateStyle() { this._dateStyle = "long"; }
    useFullDateStyle() { this._dateStyle = "full"; }
    useNoTimeStyle() { this._timeStyle = undefined; }
    useShortTimeStyle() { this._timeStyle = "short"; }
    useMediumTimeStyle() { this._timeStyle = "medium"; }
    useLongTimeStyle() { this._timeStyle = "long"; }
    useFullTimeStyle() { this._timeStyle = "full"; }
    string(date) {
      const d = date instanceof Date ? date : new Date(date);
      if (this.dateFormat) {
        const pad = (n, l = 2) => String(n).padStart(l, "0");
        const h24 = d.getHours();
        const h12 = h24 % 12 || 12;
        const tokens = {
          yyyy: () => String(d.getFullYear()),
          yy: () => String(d.getFullYear()).slice(-2),
          MMMM: () => d.toLocaleString(this.locale, { month: "long" }),
          MMM: () => d.toLocaleString(this.locale, { month: "short" }),
          MM: () => pad(d.getMonth() + 1),
          M: () => String(d.getMonth() + 1),
          dd: () => pad(d.getDate()),
          d: () => String(d.getDate()),
          EEEE: () => d.toLocaleString(this.locale, { weekday: "long" }),
          EEE: () => d.toLocaleString(this.locale, { weekday: "short" }),
          HH: () => pad(h24),
          H: () => String(h24),
          hh: () => pad(h12),
          h: () => String(h12),
          mm: () => pad(d.getMinutes()),
          m: () => String(d.getMinutes()),
          ss: () => pad(d.getSeconds()),
          s: () => String(d.getSeconds()),
          a: () => (h24 >= 12 ? "PM" : "AM"),
        };
        return this.dateFormat.replace(
          /'([^']*)'|yyyy|yy|MMMM|MMM|MM|M|dd|d|EEEE|EEE|HH|H|hh|h|mm|m|ss|s|a/g,
          (match, literal) => {
            if (literal !== undefined) return literal === "" ? "'" : literal;
            return tokens[match] ? tokens[match]() : match;
          }
        );
      }
      const opts = {};
      if (this._dateStyle) opts.dateStyle = this._dateStyle;
      if (this._timeStyle) opts.timeStyle = this._timeStyle;
      if (!opts.dateStyle && !opts.timeStyle) {
        opts.dateStyle = "short";
        opts.timeStyle = "short";
      }
      return new Intl.DateTimeFormat(this.locale, opts).format(d);
    }
    date(str) { return new Date(str); }
  }

  class RelativeDateTimeFormatter {
    constructor() {
      this.locale = navigator.language || "en-US";
      this._numeric = "auto";
    }
    useNamedDateTimeStyle() { this._numeric = "auto"; }
    useNumericDateTimeStyle() { this._numeric = "always"; }
    string(date, referenceDate = new Date()) {
      const diffSec = Math.round((new Date(date).getTime() - new Date(referenceDate).getTime()) / 1000);
      const rtf = new Intl.RelativeTimeFormat(this.locale, { numeric: this._numeric });
      const abs = Math.abs(diffSec);
      if (abs < 60) return rtf.format(diffSec, "second");
      if (abs < 3600) return rtf.format(Math.round(diffSec / 60), "minute");
      if (abs < 86400) return rtf.format(Math.round(diffSec / 3600), "hour");
      return rtf.format(Math.round(diffSec / 86400), "day");
    }
  }

  function formatLogArgs(items) {
    return items.map((v) => {
      if (typeof v === "string") return v;
      try { return JSON.stringify(v); } catch (_) { return String(v); }
    }).join(" ");
  }

  function createScriptableEnv(options) {
    const token = options.token || "";
    const widgetId = options.widgetId || "";
    const widgetFamily = options.widgetFamily || "medium";
    const widgetParameter = options.widgetParameter ?? null;
    const actionParameter = options.actionParameter ?? null;
    const actionQuery = options.actionQuery && typeof options.actionQuery === "object" ? options.actionQuery : {};
    const isPad = Boolean(options.isPad);
    const isDark = options.isDark !== undefined ? Boolean(options.isDark) : true;
    const screenW = options.screenWidth || 1920;
    const screenH = options.screenHeight || 1080;
    const screenScale = options.screenScale || window.devicePixelRatio || 1;
    const scriptName = options.scriptName || "Script";
    const onLog = options.onLog || (() => {});

    let submittedWidget = null;
    let completed = false;
    let shortcutOutput = null;
    let explicitRelevance = null;
    const activeTimers = [];
    const createdCanvases = [];
    const abortController = typeof AbortController === "function" ? new AbortController() : null;
    const externalSignal = options.signal || null;
    const onExternalAbort = () => {
      if (abortController && !abortController.signal.aborted) abortController.abort();
    };
    if (externalSignal) {
      if (externalSignal.aborted) onExternalAbort();
      else externalSignal.addEventListener("abort", onExternalAbort, { once: true });
    }

    function clearScheduledTimers() {
      for (let i = 0; i < activeTimers.length; i++) {
        const t = activeTimers[i];
        if (t.repeats) clearInterval(t.id);
        else clearTimeout(t.id);
      }
      activeTimers.length = 0;
    }

    function syncPostJSON(url, body) {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", url, false);
      xhr.setRequestHeader("Content-Type", "application/json");
      xhr.setRequestHeader("X-Scripted-Token", token);
      xhr.send(JSON.stringify(body));
      if (xhr.status < 200 || xhr.status >= 300) {
        throw new Error(`HTTP ${xhr.status}: ${xhr.responseText}`);
      }
      return JSON.parse(xhr.responseText);
    }

    function syncGetJSON(url) {
      const xhr = new XMLHttpRequest();
      xhr.open("GET", url, false);
      xhr.setRequestHeader("X-Scripted-Token", token);
      xhr.send(null);
      if (xhr.status < 200 || xhr.status >= 300) {
        throw new Error(`HTTP ${xhr.status}: ${xhr.responseText}`);
      }
      return JSON.parse(xhr.responseText);
    }

    // --- Color ---
    class Color {
      constructor(hex, alpha) {
        const parsed = parseHex(hex);
        this._r = parsed.r;
        this._g = parsed.g;
        this._b = parsed.b;
        this._a = alpha !== undefined && alpha !== null ? Math.max(0, Math.min(1, Number(alpha))) : parsed.a;
        this.hex = ((1 << 24) + (this._r << 16) + (this._g << 8) + this._b).toString(16).slice(1);
      }
      get red() { return this._r / 255; }
      get green() { return this._g / 255; }
      get blue() { return this._b / 255; }
      get alpha() { return this._a; }
      toCSS() {
        return `rgba(${this._r}, ${this._g}, ${this._b}, ${this._a})`;
      }
      static dynamic(lightColor, darkColor) {
        return isDark ? (darkColor || lightColor) : (lightColor || darkColor);
      }
      static black() { return new Color("#000000"); }
      static darkGray() { return new Color("#555555"); }
      static lightGray() { return new Color("#aaaaaa"); }
      static white() { return new Color("#ffffff"); }
      static gray() { return new Color("#808080"); }
      static red() { return new Color("#ff3b30"); }
      static green() { return new Color("#34c759"); }
      static blue() { return new Color("#007aff"); }
      static cyan() { return new Color("#32ade6"); }
      static yellow() { return new Color("#ffcc00"); }
      static magenta() { return new Color("#ff2d55"); }
      static orange() { return new Color("#ff9500"); }
      static purple() { return new Color("#af52de"); }
      static brown() { return new Color("#a2845e"); }
      static clear() { return new Color("#000000", 0); }
    }

    // --- Data ---
    class Data {
      constructor(bytes) {
        this._bytes = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes || []);
      }
      toRawString() {
        return new TextDecoder("utf-8").decode(this._bytes);
      }
      toBase64String() {
        let bin = "";
        const chunk = 0x8000;
        for (let i = 0; i < this._bytes.length; i += chunk) {
          bin += String.fromCharCode.apply(null, this._bytes.subarray(i, i + chunk));
        }
        return btoa(bin);
      }
      getBytes() {
        return Array.from(this._bytes);
      }
      static fromString(str) {
        return new Data(new TextEncoder().encode(String(str ?? "")));
      }
      static fromBase64String(b64) {
        const bin = atob(String(b64 || ""));
        const arr = new Uint8Array(bin.length);
        for (let i = 0; i < bin.length; i++) arr[i] = bin.charCodeAt(i);
        return new Data(arr);
      }
      static fromBytes(arr) {
        return new Data(new Uint8Array(arr || []));
      }
      static fromFile(filePath) {
        return FileManager.local().read(filePath);
      }
      static fromPNG(img) {
        if (img && img._canvas) {
          const b64 = img._canvas.toDataURL("image/png").split(",")[1] || "";
          return Data.fromBase64String(b64);
        }
        if (!img || !img._dataURL) return new Data([]);
        const b64 = img._dataURL.split(",")[1] || "";
        return Data.fromBase64String(b64);
      }
      static fromJPEG(img, quality = 0.85) {
        if (img && img._canvas) {
          const q = Math.max(0.05, Math.min(1, Number(quality) || 0.85));
          const b64 = img._canvas.toDataURL("image/jpeg", q).split(",")[1] || "";
          return Data.fromBase64String(b64);
        }
        return Data.fromPNG(img);
      }
    }

    function detectImageMime(bytes) {
      if (bytes && bytes.length >= 4) {
        if (bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4E && bytes[3] === 0x47) return "image/png";
        if (bytes[0] === 0xFF && bytes[1] === 0xD8 && bytes[2] === 0xFF) return "image/jpeg";
        if (bytes[0] === 0x47 && bytes[1] === 0x49 && bytes[2] === 0x46) return "image/gif";
        if (bytes.length >= 12 && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46 && bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) return "image/webp";
      }
      return "image/png";
    }

    // --- Image & SFSymbol ---
    class ScriptImage {
      constructor(opts = {}) {
        this._rawDataURL = opts.dataURL || null;
        this._svg = opts.svg || null;
        this._isSymbol = Boolean(opts.isSymbol);
        this._canvas = opts.canvas || null;
        this._imgEl = opts.imgEl || null;
        this.size = opts.size instanceof Size ? opts.size : new Size(opts.width || 0, opts.height || 0);
        // Only eagerly decode into an off-DOM Image for raw raster images without a backing canvas.
        if (!this._imgEl && !this._canvas && !this._isSymbol && this._rawDataURL && typeof window !== "undefined" && window.Image) {
          const el = new window.Image();
          el.src = this._rawDataURL;
          this._imgEl = el;
        }
      }
      get _dataURL() {
        if (this._rawDataURL) return this._rawDataURL;
        if (this._canvas && this._canvas.width > 0 && this._canvas.height > 0) {
          this._rawDataURL = this._canvas.toDataURL("image/png");
          return this._rawDataURL;
        }
        if (this._isSymbol && this._svg) {
          const colored = this._svg.replace(/currentColor/g, "#ffffff");
          this._rawDataURL = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(colored);
          return this._rawDataURL;
        }
        return null;
      }
      set _dataURL(v) {
        this._rawDataURL = v;
      }
      _getDrawable() {
        if (this._canvas) return this._canvas;
        if (!this._imgEl && this._dataURL && typeof window !== "undefined" && window.Image) {
          const el = new window.Image();
          el.src = this._dataURL;
          this._imgEl = el;
        }
        if (this._imgEl && this._imgEl.complete && this._imgEl.naturalWidth > 0) return this._imgEl;
        return null;
      }
      static fromData(data) {
        if (!(data instanceof Data)) return null;
        const mime = detectImageMime(data._bytes);
        const b64 = data.toBase64String();
        return new ScriptImage({ dataURL: `data:${mime};base64,${b64}` });
      }
      static fromFile(path) {
        return FileManager.local().readImage(path);
      }
    }

    class SFSymbol {
      constructor(name, svg) {
        this._name = name;
        this._svg = svg;
        this._fontSize = 16;
        this._weight = 400;
      }
      static named(name) {
        const svg = global.ScriptedSFSymbols ? global.ScriptedSFSymbols.resolveSymbolSVG(name) : null;
        if (!svg) return null;
        return new SFSymbol(name, svg);
      }
      applyFont(font) {
        if (font && font.size) this._fontSize = font.size;
        if (font && font.weight) this._weight = font.weight;
      }
      applyUltraLightWeight() { this._weight = 100; }
      applyThinWeight() { this._weight = 200; }
      applyLightWeight() { this._weight = 300; }
      applyRegularWeight() { this._weight = 400; }
      applyMediumWeight() { this._weight = 500; }
      applySemiboldWeight() { this._weight = 600; }
      applyBoldWeight() { this._weight = 700; }
      applyHeavyWeight() { this._weight = 800; }
      applyBlackWeight() { this._weight = 900; }
      get image() {
        return new ScriptImage({
          svg: this._svg,
          isSymbol: true,
          width: this._fontSize,
          height: this._fontSize,
        });
      }
    }

    // --- DrawContext ---
    class DrawContext {
      constructor() {
        this._size = new Size(100, 100);
        this._opaque = true;
        this._respectScreenScale = false;
        this._canvas = null;
        this._ctx = null;
        this._fillColor = new Color("#000000");
        this._strokeColor = new Color("#000000");
        this._textColor = new Color("#000000");
        this._font = Font.systemFont(12);
        this._textAlign = "left";
        this._lineWidth = 1;
        this._pathOpen = false;
      }
      get size() { return this._size; }
      set size(s) {
        this._size = s instanceof Size ? s : new Size(s?.width || 100, s?.height || 100);
        this._canvas = null;
        this._ctx = null;
      }
      get opaque() { return this._opaque; }
      set opaque(v) { this._opaque = Boolean(v); }
      get respectScreenScale() { return this._respectScreenScale; }
      set respectScreenScale(v) { this._respectScreenScale = Boolean(v); }

      _ensureCtx() {
        if (this._ctx) return this._ctx;
        const scale = this._respectScreenScale ? Math.max(2, window.devicePixelRatio || 2) : 2;
        const w = Math.max(1, Math.round(this._size.width));
        const h = Math.max(1, Math.round(this._size.height));
        const canvas = document.createElement("canvas");
        canvas.width = Math.round(w * scale);
        canvas.height = Math.round(h * scale);
        createdCanvases.push(canvas);
        const ctx = canvas.getContext("2d");
        ctx.scale(scale, scale);
        if (this._opaque) {
          ctx.fillStyle = "#ffffff";
          ctx.fillRect(0, 0, w, h);
        }
        this._canvas = canvas;
        this._ctx = ctx;
        return ctx;
      }

      setFillColor(c) { this._fillColor = c; }
      setStrokeColor(c) { this._strokeColor = c; }
      setLineWidth(w) { this._lineWidth = Number(w) || 1; }
      setFont(f) { this._font = f || Font.systemFont(12); }
      setTextColor(c) { this._textColor = c; }
      setTextAlignedLeft() { this._textAlign = "left"; }
      setTextAlignedCenter() { this._textAlign = "center"; }
      setTextAlignedRight() { this._textAlign = "right"; }

      addPath(path) {
        const ctx = this._ensureCtx();
        if (!this._pathOpen) {
          ctx.beginPath();
          this._pathOpen = true;
        }
        if (path && typeof path._replay === "function") {
          path._replay(ctx);
        }
      }
      fillPath() {
        const ctx = this._ensureCtx();
        ctx.fillStyle = colorToCSS(this._fillColor) || "#000000";
        ctx.fill();
        ctx.beginPath();
        this._pathOpen = false;
      }
      strokePath() {
        const ctx = this._ensureCtx();
        ctx.strokeStyle = colorToCSS(this._strokeColor) || "#000000";
        ctx.lineWidth = this._lineWidth;
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        ctx.stroke();
        ctx.beginPath();
        this._pathOpen = false;
      }
      fill(rect) { this.fillRect(rect); }
      fillRect(rect) {
        const ctx = this._ensureCtx();
        ctx.fillStyle = colorToCSS(this._fillColor) || "#000000";
        ctx.fillRect(rect.x, rect.y, rect.width, rect.height);
      }
      fillEllipse(rect) {
        const ctx = this._ensureCtx();
        ctx.fillStyle = colorToCSS(this._fillColor) || "#000000";
        ctx.beginPath();
        ctx.ellipse(rect.x + rect.width / 2, rect.y + rect.height / 2, Math.abs(rect.width / 2), Math.abs(rect.height / 2), 0, 0, Math.PI * 2);
        ctx.fill();
      }
      stroke(rect) { this.strokeRect(rect); }
      strokeRect(rect) {
        const ctx = this._ensureCtx();
        ctx.strokeStyle = colorToCSS(this._strokeColor) || "#000000";
        ctx.lineWidth = this._lineWidth;
        ctx.strokeRect(rect.x, rect.y, rect.width, rect.height);
      }
      strokeEllipse(rect) {
        const ctx = this._ensureCtx();
        ctx.strokeStyle = colorToCSS(this._strokeColor) || "#000000";
        ctx.lineWidth = this._lineWidth;
        ctx.beginPath();
        ctx.ellipse(rect.x + rect.width / 2, rect.y + rect.height / 2, Math.abs(rect.width / 2), Math.abs(rect.height / 2), 0, 0, Math.PI * 2);
        ctx.stroke();
      }
      drawText(text, pos) {
        const ctx = this._ensureCtx();
        ctx.font = this._font.toCanvasFont();
        ctx.fillStyle = colorToCSS(this._textColor) || "#000000";
        ctx.textAlign = "left";
        ctx.textBaseline = "top";
        ctx.fillText(String(text ?? ""), pos.x, pos.y);
      }
      drawTextInRect(text, rect) {
        const ctx = this._ensureCtx();
        ctx.font = this._font.toCanvasFont();
        ctx.fillStyle = colorToCSS(this._textColor) || "#000000";
        ctx.textBaseline = "top";
        let x = rect.x;
        if (this._textAlign === "center") {
          ctx.textAlign = "center";
          x = rect.x + rect.width / 2;
        } else if (this._textAlign === "right") {
          ctx.textAlign = "right";
          x = rect.x + rect.width;
        } else {
          ctx.textAlign = "left";
        }
        ctx.fillText(String(text ?? ""), x, rect.y + 0.5, rect.width > 0 ? rect.width : undefined);
      }
      drawImageInRect(img, rect) {
        const ctx = this._ensureCtx();
        const drawable = img && typeof img._getDrawable === "function" ? img._getDrawable() : (img && img._canvas);
        if (drawable) {
          ctx.drawImage(drawable, rect.x, rect.y, rect.width, rect.height);
        }
      }
      drawImageAtPoint(img, pt) {
        const ctx = this._ensureCtx();
        const drawable = img && typeof img._getDrawable === "function" ? img._getDrawable() : (img && img._canvas);
        if (drawable) {
          const w = (img.size && img.size.width) || drawable.naturalWidth || drawable.width || 0;
          const h = (img.size && img.size.height) || drawable.naturalHeight || drawable.height || 0;
          if (w > 0 && h > 0) {
            ctx.drawImage(drawable, pt.x, pt.y, w, h);
          }
        }
      }
      getImage() {
        this._ensureCtx();
        return new ScriptImage({
          canvas: this._canvas,
          width: this._size.width,
          height: this._size.height,
        });
      }
    }

    class ListWidget {
      constructor() {
        this._type = "widget";
        this._children = [];
        this._padding = [12, 14, 12, 14];
        this.backgroundColor = null;
        this.backgroundImage = null;
        this.backgroundGradient = null;
        this.spacing = 0;
        this.url = null;
        this.refreshAfterDate = null;
        this.relevance = null;
      }
      addText(text) { const el = new WidgetText(text); this._children.push(el); return el; }
      addDate(date) { const el = new WidgetDate(date); this._children.push(el); return el; }
      addImage(img) { const el = new WidgetImage(img); this._children.push(el); return el; }
      addStack() { const el = new WidgetStack(); this._children.push(el); return el; }
      addSpacer(len) { const el = new WidgetSpacer(len); this._children.push(el); return el; }
      setPadding(top, leading, bottom, trailing) {
        this._padding = [Number(top) || 0, Number(trailing) || 0, Number(bottom) || 0, Number(leading) || 0];
      }
      useDefaultPadding() { this._padding = [12, 14, 12, 14]; }

      async presentSmall() { submittedWidget = this; }
      async presentMedium() { submittedWidget = this; }
      async presentLarge() { submittedWidget = this; }
      async presentExtraLarge() { submittedWidget = this; }
      async presentExtraLargePortrait() { submittedWidget = this; }
      async presentAccessoryCircular() { submittedWidget = this; }
      async presentAccessoryRectangular() { submittedWidget = this; }
      async presentAccessoryInline() { submittedWidget = this; }
    }

    // --- Networking (Go CORS-Free Proxy) ---
    class Request {
      constructor(url) {
        this.url = String(url || "");
        this.method = "GET";
        this.headers = {};
        this.body = null;
        this.timeoutInterval = 30;
        this.allowInsecureRequest = false;
        this.onRedirect = null;
        this.response = null;
        this._multipart = [];
      }
      addParameterToMultipart(name, value) {
        this._multipart.push({ name: String(name ?? ""), value: String(value ?? "") });
      }
      addFileDataToMultipart(data, name, filename, contentType = "") {
        const b64 = data instanceof Data ? data.toBase64String() : Data.fromString(String(data ?? "")).toBase64String();
        this._multipart.push({
          name: String(name ?? "file"),
          filename: filename || "file",
          dataBase64: b64,
          contentType: String(contentType || ""),
        });
      }
      addImageToMultipart(img, name, filename = "image.png") {
        this.addFileDataToMultipart(Data.fromPNG(img), name, filename, "image/png");
      }
      addFileToMultipart(filePath, name, filename = "") {
        const data = FileManager.local().read(filePath);
        const fn = filename || FileManager.local().fileName(filePath, true) || "file";
        this.addFileDataToMultipart(data, name, fn);
      }
      async _send() {
        const headers = Object.assign({}, this.headers || {});
        let bodyStr = "";
        let bodyBase64 = "";
        if (this._multipart.length === 0) {
          if (this.body instanceof Data) {
            bodyBase64 = this.body.toBase64String();
          } else if (typeof this.body === "string") {
            bodyStr = this.body;
          } else if (this.body && typeof this.body === "object") {
            bodyStr = JSON.stringify(this.body);
            if (!headers["Content-Type"] && !headers["content-type"]) {
              headers["Content-Type"] = "application/json";
            }
          }
        }
        const followRedirects = typeof this.onRedirect === "function" ? false : undefined;
        const fetchOpts = {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-Scripted-Token": token,
          },
          body: JSON.stringify({
            url: this.url,
            method: this.method || "GET",
            headers,
            body: bodyStr,
            bodyBase64,
            multipart: this._multipart.length > 0 ? this._multipart : undefined,
            timeoutSec: Number(this.timeoutInterval) || 30,
            allowInsecure: Boolean(this.allowInsecureRequest),
            followRedirects,
          }),
        };
        if (abortController) fetchOpts.signal = abortController.signal;

        const resp = await fetch("/api/proxy", fetchOpts);
        const res = await resp.json();
        if (!res.ok) {
          throw new Error(res.error || "Network request failed");
        }
        this.response = {
          url: res.url,
          statusCode: res.statusCode,
          mimeType: res.mimeType,
          headers: res.headers || {},
          cookies: [],
        };
        if (typeof this.onRedirect === "function" && res.statusCode >= 300 && res.statusCode < 400) {
          const nextReq = this.onRedirect(this);
          if (nextReq && typeof nextReq._send === "function") {
            return await nextReq._send();
          }
        }
        return res;
      }
      async load() {
        const res = await this._send();
        return Data.fromBase64String(res.bodyBase64 || "");
      }
      async loadString() {
        const data = await this.load();
        return data.toRawString();
      }
      async loadJSON() {
        const txt = await this.loadString();
        return JSON.parse(txt);
      }
      async loadImage() {
        const res = await this._send();
        const mime = res.mimeType && res.mimeType.startsWith("image/") ? res.mimeType : "image/png";
        const dataURL = `data:${mime};base64,${res.bodyBase64 || ""}`;
        const loaded = await new Promise((resolve) => {
          const el = new window.Image();
          el.onload = () => resolve({ el, w: el.naturalWidth, h: el.naturalHeight });
          el.onerror = () => resolve({ el: null, w: 0, h: 0 });
          el.src = dataURL;
        });
        return new ScriptImage({ dataURL, imgEl: loaded.el, width: loaded.w, height: loaded.h });
      }
    }

    // --- FileManager (Sandboxed Synchronous Go FS) ---
    class FileManager {
      static local() { return new FileManager(); }
      static iCloud() { return new FileManager(); }

      documentsDirectory() { return "/documents"; }
      libraryDirectory() { return "/library"; }
      cacheDirectory() { return "/cache"; }
      temporaryDirectory() { return "/temp"; }

      joinPath(lhs, rhs) {
        const a = String(lhs || "").replace(/\/+$/, "");
        const b = String(rhs || "").replace(/^\/+/, "");
        return `${a}/${b}`;
      }
      fileName(p, includeExt = false) {
        const parts = String(p || "").replace(/\\/g, "/").split("/");
        const base = parts[parts.length - 1] || "";
        if (includeExt) return base;
        const dot = base.lastIndexOf(".");
        return dot > 0 ? base.slice(0, dot) : base;
      }
      fileExtension(p) {
        const base = this.fileName(p, true);
        const dot = base.lastIndexOf(".");
        return dot > 0 ? base.slice(dot + 1) : "";
      }
      fileExists(p) {
        const r = syncPostJSON("/api/fs", { op: "fileExists", path: String(p) });
        return Boolean(r.ok && r.exists);
      }
      isDirectory(p) {
        const r = syncPostJSON("/api/fs", { op: "isDirectory", path: String(p) });
        return Boolean(r.ok && r.isDir);
      }
      readString(p) {
        const r = syncPostJSON("/api/fs", { op: "readString", path: String(p) });
        if (!r.ok) throw new Error(r.error || "readString failed");
        return r.content || "";
      }
      writeString(p, content) {
        const r = syncPostJSON("/api/fs", { op: "writeString", path: String(p), content: String(content ?? "") });
        if (!r.ok) throw new Error(r.error || "writeString failed");
      }
      read(p) {
        const r = syncPostJSON("/api/fs", { op: "readBase64", path: String(p) });
        if (!r.ok) throw new Error(r.error || "read failed");
        return Data.fromBase64String(r.content || "");
      }
      write(p, data) {
        const b64 = data instanceof Data ? data.toBase64String() : Data.fromString(String(data ?? "")).toBase64String();
        const r = syncPostJSON("/api/fs", { op: "writeBase64", path: String(p), content: b64 });
        if (!r.ok) throw new Error(r.error || "write failed");
      }
      readImage(p) {
        const data = this.read(p);
        return ScriptImage.fromData(data);
      }
      writeImage(p, img) {
        this.write(p, Data.fromPNG(img));
      }
      listContents(p) {
        const r = syncPostJSON("/api/fs", { op: "listContents", path: String(p) });
        return r.ok && Array.isArray(r.entries) ? r.entries : [];
      }
      createDirectory(p, interm = false) {
        const r = syncPostJSON("/api/fs", { op: "createDirectory", path: String(p), interm: Boolean(interm) });
        if (!r.ok) throw new Error(r.error || "createDirectory failed");
      }
      remove(p) {
        syncPostJSON("/api/fs", { op: "remove", path: String(p) });
      }
      copy(src, dst) {
        const r = syncPostJSON("/api/fs", { op: "copy", path: String(src), dstPath: String(dst) });
        if (!r.ok) throw new Error(r.error || "copy failed");
      }
      move(src, dst) {
        const r = syncPostJSON("/api/fs", { op: "move", path: String(src), dstPath: String(dst) });
        if (!r.ok) throw new Error(r.error || "move failed");
      }
      modificationDate(p) {
        const r = syncPostJSON("/api/fs", { op: "stat", path: String(p) });
        return r.ok && r.modTimeUnix ? new Date(r.modTimeUnix * 1000) : null;
      }
      creationDate(p) { return this.modificationDate(p); }
      fileSize(p) {
        const r = syncPostJSON("/api/fs", { op: "stat", path: String(p) });
        return r.ok ? Math.round((r.size || 0) / 1024) : 0;
      }
      isFileDownloaded() { return true; }
      async downloadFileFromiCloud() { return; }
      bookmarkedPath() { return "/documents"; }
      bookmarkExists() { return false; }
      allFileBookmarks() { return []; }
    }

    // --- Keychain (DPAPI-backed on Windows) ---
    const Keychain = {
      contains(key) {
        const r = syncPostJSON("/api/keychain", { op: "contains", key: String(key) });
        return Boolean(r.ok && r.exists);
      },
      get(key) {
        const r = syncPostJSON("/api/keychain", { op: "get", key: String(key) });
        if (!r.ok) throw new Error(`Keychain key not found: ${key}`);
        return r.value;
      },
      set(key, value) {
        const r = syncPostJSON("/api/keychain", { op: "set", key: String(key), value: String(value ?? "") });
        if (!r.ok) throw new Error(r.error || "Keychain.set failed");
      },
      remove(key) {
        syncPostJSON("/api/keychain", { op: "remove", key: String(key) });
      },
    };

    // --- Local Host System Metrics (Scripted Windows Extension) ---
    let cachedSysInfo = options.sysinfo || null;
    let usedInitialSysInfo = false;
    function readSystemMetrics(fresh = true) {
      if (cachedSysInfo && (!fresh || !usedInitialSysInfo)) {
        usedInitialSysInfo = true;
        return cachedSysInfo;
      }
      try {
        cachedSysInfo = syncGetJSON("/api/sysinfo");
        usedInitialSysInfo = true;
        return cachedSysInfo;
      } catch (_) {
        return cachedSysInfo || { ok: false };
      }
    }

    const System = {
      metrics: () => readSystemMetrics(true),
    };

    // --- Device, config, args, Script, Safari, Pasteboard, importModule ---
    const Device = {
      name: () => {
        const m = readSystemMetrics(false);
        return (m && m.hostname) || "Windows Desktop";
      },
      systemName: () => "Windows",
      systemVersion: () => "11.0",
      model: () => (isPad ? "iPad" : "iPhone"),
      localizedModel: () => (isPad ? "iPad" : "iPhone"),
      isPhone: () => !isPad,
      isPad: () => isPad,
      isUsingDarkAppearance: () => isDark,
      screenSize: () => new Size(screenW, screenH),
      screenResolution: () => new Size(Math.round(screenW * screenScale), Math.round(screenH * screenScale)),
      screenScale: () => screenScale,
      screenBrightness: () => 1,
      batteryLevel: () => {
        const m = readSystemMetrics(false);
        return m && m.hasBattery ? Math.max(0, Math.min(1, Number(m.batteryPct || 0) / 100)) : 1;
      },
      isCharging: () => {
        const m = readSystemMetrics(false);
        return m && m.hasBattery ? Boolean(m.isCharging) : true;
      },
      isFullyCharged: () => {
        const m = readSystemMetrics(false);
        return m && m.hasBattery ? (Boolean(m.isCharging) && Number(m.batteryPct || 0) >= 100) : true;
      },
      locale: () => navigator.language || "en_US",
      language: () => (navigator.language || "en").split("-")[0],
      preferredLanguages: () => navigator.languages || ["en-US"],
      systemMetrics: () => readSystemMetrics(true),
    };

    const config = {
      runsInApp: false,
      runsInWidget: true,
      runsInActionExtension: false,
      runsInNotification: false,
      runsWithSiri: false,
      runsFromHomeScreen: false,
      widgetFamily: widgetFamily,
    };

    const args = {
      widgetParameter: widgetParameter,
      actionParameter: actionParameter,
      actionQuery: actionQuery,
      queryParameters: actionQuery,
      plainTexts: [],
      urls: [],
      fileURLs: [],
      images: [],
      shortcutParameter: null,
    };

    const Script = {
      name: () => scriptName,
      setWidget: (w) => { submittedWidget = w; },
      complete: () => { completed = true; },
      setShortcutOutput: (val) => { shortcutOutput = val; },
      setRelevance: (score) => {
        if (score === null || score === undefined || score === "") {
          explicitRelevance = null;
          return;
        }
        const raw = typeof score === "object" && score !== null ? score.score : score;
        const n = Number(raw);
        if (isFinite(n)) {
          explicitRelevance = Math.max(0, Math.min(100, n));
        }
      },
      actionURL: (action, params) => {
        const clean = String(action || "").trim();
        const isBuiltin = /^(refresh|refresh-all|stack\/next|stack\/prev|stack\/goto|stack\/toggle-pause|manager|peek\/dismiss)$/i.test(clean);
        let url;
        if (/^(scripted|scriptable):\/\//i.test(clean)) {
          url = clean;
        } else if (isBuiltin) {
          url = "scripted://" + clean.replace(/^\/+/, "");
        } else {
          const baseName = String(scriptName || "Script").replace(/\.js$/i, "");
          url = "scriptable:///run/" + encodeURIComponent(baseName) + (clean ? "?action=" + encodeURIComponent(clean) : "");
        }
        if (params && typeof params === "object") {
          const qs = [];
          for (const [k, v] of Object.entries(params)) {
            if (v !== undefined && v !== null) {
              qs.push(encodeURIComponent(k) + "=" + encodeURIComponent(String(v)));
            }
          }
          if (qs.length > 0) {
            url += (url.includes("?") ? "&" : "?") + qs.join("&");
          }
        }
        return url;
      },
    };

    const Safari = {
      open: (url) => {
        fetch("/api/open-url", {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-Scripted-Token": token },
          body: JSON.stringify({ url: String(url) }),
        }).then((r) => (r ? r.text() : null)).catch(() => {});
      },
      openInApp: (url) => Safari.open(url),
    };

    const Pasteboard = {
      copy: (str) => {
        const text = String(str ?? "");
        try {
          syncPostJSON("/api/clipboard", { op: "set", text });
        } catch (_) {
          try { navigator.clipboard.writeText(text); } catch (__) {}
        }
      },
      copyString: (str) => Pasteboard.copy(str),
      paste: () => {
        try {
          const r = syncPostJSON("/api/clipboard", { op: "get" });
          return r && r.ok ? String(r.text || "") : "";
        } catch (_) {
          return "";
        }
      },
      pasteString: () => Pasteboard.paste(),
    };

    class Notification {
      constructor() {
        this.identifier = "";
        this.title = "";
        this.subtitle = "";
        this.body = "";
        this.openURL = "";
        this.threadIdentifier = "";
        this.sound = null;
        this.badge = null;
        this.userInfo = {};
        this.nextTriggerDate = null;
        this._triggerAt = null;
      }
      setTriggerDate(date) {
        if (date instanceof Date && !isNaN(date.getTime())) {
          this._triggerAt = date.toISOString();
          this.nextTriggerDate = date;
        } else {
          this._triggerAt = null;
          this.nextTriggerDate = null;
        }
      }
      async schedule() {
        const res = syncPostJSON("/api/notification", {
          op: "schedule",
          id: this.identifier || "",
          widgetId,
          title: String(this.title || ""),
          subtitle: String(this.subtitle || ""),
          body: String(this.body || ""),
          openUrl: String(this.openURL || ""),
          triggerAt: this._triggerAt || "",
        });
        if (res && res.notification && res.notification.id) {
          this.identifier = res.notification.id;
        }
      }
      async remove() {
        if (!this.identifier) return;
        syncPostJSON("/api/notification", { op: "remove", id: this.identifier });
      }
      static async allPending() {
        const res = syncPostJSON("/api/notification", { op: "allPending" });
        const list = (res && res.notifications) || [];
        return list.map((item) => {
          const n = new Notification();
          n.identifier = item.id || "";
          n.title = item.title || "";
          n.subtitle = item.subtitle || "";
          n.body = item.body || "";
          n.openURL = item.openUrl || "";
          if (item.triggerAt) n.setTriggerDate(new Date(item.triggerAt));
          return n;
        });
      }
      static async removeAllPending() {
        syncPostJSON("/api/notification", { op: "removeAllPending" });
      }
      static async allDelivered() { return []; }
      static async removeAllDelivered() {}
    }

    const Timer = {
      schedule: (intervalMs, repeats, fn) => {
        const id = repeats ? setInterval(fn, intervalMs) : setTimeout(fn, intervalMs);
        activeTimers.push({ id, repeats: Boolean(repeats) });
        return id;
      },
    };

    const log = (...items) => onLog("info", formatLogArgs(items));
    const logWarning = (...items) => onLog("warn", formatLogArgs(items));
    const logError = (...items) => onLog("error", formatLogArgs(items));

    const sandboxConsole = {
      log: (...items) => onLog("info", formatLogArgs(items)),
      info: (...items) => onLog("info", formatLogArgs(items)),
      warn: (...items) => onLog("warn", formatLogArgs(items)),
      error: (...items) => onLog("error", formatLogArgs(items)),
    };

    const moduleCache = {};
    function importModule(modName) {
      const clean = String(modName || "").endsWith(".js") ? String(modName) : `${modName}.js`;
      if (moduleCache[clean]) return moduleCache[clean].exports;
      const res = syncGetJSON(`/api/script?name=${encodeURIComponent(clean)}`);
      const mod = { exports: {} };
      moduleCache[clean] = mod;
      const env = buildGlobals(mod);
      const keys = Object.keys(env);
      const vals = keys.map((k) => env[k]);
      const fn = new Function(...keys, res.content || "");
      fn(...vals);
      return mod.exports;
    }

    function buildGlobals(modObj) {
      return {
        ListWidget,
        WidgetStack,
        WidgetText,
        WidgetDate,
        WidgetImage,
        WidgetSpacer,
        Color,
        LinearGradient,
        Font,
        Point,
        Size,
        Rect,
        Image: ScriptImage,
        SFSymbol,
        Path,
        DrawContext,
        Request,
        FileManager,
        Data,
        Keychain,
        DateFormatter,
        RelativeDateTimeFormatter,
        System,
        Device,
        config,
        args,
        Script,
        Safari,
        Pasteboard,
        Notification,
        Timer,
        importModule,
        log,
        logWarning,
        logError,
        console: sandboxConsole,
        module: modObj || { exports: {} },
      };
    }

    async function execute(source) {
      clearScheduledTimers();
      submittedWidget = null;
      completed = false;
      explicitRelevance = null;
      const globals = buildGlobals({ exports: {} });
      const keys = Object.keys(globals);
      const vals = keys.map((k) => globals[k]);
      const runner = getCompiledRunner(keys, source);
      await runner(...vals);

      let rel = explicitRelevance;
      if (rel === null && submittedWidget && submittedWidget.relevance !== null && submittedWidget.relevance !== undefined) {
        const raw = typeof submittedWidget.relevance === "object"
          ? submittedWidget.relevance.score
          : submittedWidget.relevance;
        const n = Number(raw);
        if (isFinite(n)) {
          rel = Math.max(0, Math.min(100, n));
        }
      }

      return {
        widget: submittedWidget,
        completed,
        shortcutOutput,
        relevance: rel,
      };
    }

    function dispose() {
      clearScheduledTimers();
      if (externalSignal) {
        externalSignal.removeEventListener("abort", onExternalAbort);
      }
      if (abortController && !abortController.signal.aborted) {
        abortController.abort();
      }
      for (let i = 0; i < createdCanvases.length; i++) {
        const c = createdCanvases[i];
        if (c && !c._mounted) {
          c.width = 0;
          c.height = 0;
        }
      }
      createdCanvases.length = 0;
      cachedSysInfo = null;
      submittedWidget = null;
      shortcutOutput = null;
    }

    return { execute, dispose, colorToCSS };
  }

  global.ScriptedRuntime = { createScriptableEnv };
})(window);
