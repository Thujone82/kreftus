package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type cachedScriptDesc struct {
	size    int64
	modNano int64
	desc    string
}

// Store manages portable JSON persistence for widgets, settings, profiles, scripts, and sandboxed FileManager files.
type Store struct {
	mu        sync.Mutex
	dir       string
	widgets   []WidgetConfig
	profiles  []LayoutProfile
	settings  Settings
	descCache map[string]cachedScriptDesc
}

// NewStore resolves the storage directory (portable next to executable, falling back
// to %APPDATA%\Scripted if not writable) and loads persisted state.
func NewStore(customDir string) (*Store, error) {
	dir := strings.TrimSpace(customDir)
	if dir == "" {
		dir = resolvePortableOrAppDataDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	st := &Store{
		dir:      dir,
		settings: DefaultSettings(),
	}
	for _, sub := range []string{st.ScriptsDir(), st.FSRootDir(), st.FSDocsDir(), st.FSLibDir(), st.FSCacheDir(), st.FSTempDir()} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return nil, fmt.Errorf("create storage subdirectory %s: %w", sub, err)
		}
	}
	st.loadAll()
	st.ensureStarterScript()
	return st, nil
}

func resolvePortableOrAppDataDir() string {
	exe, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exe)
		if isDirWritable(exeDir) {
			return exeDir
		}
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "Scripted")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".scripted")
	}
	return "."
}

func isDirWritable(dir string) bool {
	probe := filepath.Join(dir, fmt.Sprintf(".scripted-write-test-%d", time.Now().UnixNano()))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

func (s *Store) Dir() string           { return s.dir }
func (s *Store) ScriptsDir() string    { return filepath.Join(s.dir, "scripts") }
func (s *Store) FSRootDir() string     { return filepath.Join(s.dir, "fs") }
func (s *Store) FSDocsDir() string     { return filepath.Join(s.dir, "fs", "documents") }
func (s *Store) FSLibDir() string      { return filepath.Join(s.dir, "fs", "library") }
func (s *Store) FSCacheDir() string    { return filepath.Join(s.dir, "fs", "cache") }
func (s *Store) FSTempDir() string     { return filepath.Join(s.dir, "fs", "temp") }
func (s *Store) widgetsPath() string   { return filepath.Join(s.dir, "widgets.json") }
func (s *Store) settingsPath() string  { return filepath.Join(s.dir, "settings.json") }
func (s *Store) KeychainPath() string  { return filepath.Join(s.dir, "keychain.json") }

func (s *Store) loadAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.widgets = nil
	s.profiles = nil
	s.settings = DefaultSettings()

	_ = readJSONWithBackup(s.widgetsPath(), &s.widgets)
	for i := range s.widgets {
		s.widgets[i] = NormalizeWidget(s.widgets[i])
	}
	_ = readJSONWithBackup(s.settingsPath(), &s.settings)
	if s.settings.Theme == "" {
		s.settings = DefaultSettings()
	} else if !s.settings.PeekHotkeySet {
		s.settings.PeekHotkey = "Ctrl+Alt+W"
		s.settings.MagneticSnap = true
		s.settings.PeekHotkeySet = true
	}
	if !s.settings.AutoCheckUpdatesSet {
		s.settings.AutoCheckUpdates = true
		s.settings.AutoCheckUpdatesSet = true
	}
	if s.settings.ScriptTimeoutSeconds <= 0 {
		s.settings.ScriptTimeoutSeconds = 45
	}
	if s.settings.DefaultRefreshSeconds <= 0 {
		s.settings.DefaultRefreshSeconds = 600
	}
	_ = readJSONWithBackup(s.profilesPath(), &s.profiles)
	for i := range s.profiles {
		for j := range s.profiles[i].Widgets {
			s.profiles[i].Widgets[j] = NormalizeWidget(s.profiles[i].Widgets[j])
		}
	}
}

func (s *Store) ensureStarterScript() {
	entries, err := os.ReadDir(s.ScriptsDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".js") {
			return
		}
	}
	sample := starterClockScript
	_ = os.WriteFile(filepath.Join(s.ScriptsDir(), "hello-scripted.js"), []byte(sample), 0o644)
}

const starterClockScript = `// Starter Scripted Widget: Local Windows System Monitor & Clock
// Displays live Clock, CPU, RAM, and Network Bandwidth radial gauges using Scripted's System.metrics() API.
// Adapts automatically to Small, Medium, Large, Extra Large, and Extra Large Portrait widget sizes.

const THEME = {
  bgTop: new Color("#0b1120"),
  bgMid: new Color("#0f172a"),
  bgBottom: new Color("#162033"),
  track: new Color("#334155", 0.72),
  text: new Color("#f8fafc"),
  muted: new Color("#94a3b8"),
  dim: new Color("#64748b"),
  cyan: new Color("#38bdf8"),
  blue: new Color("#60a5fa"),
  green: new Color("#4ade80"),
  yellow: new Color("#facc15"),
  red: new Color("#f87171"),
  purple: new Color("#c084fc"),
};

function pctColor(pct, lowColor) {
  if (pct >= 88) return THEME.red;
  if (pct >= 70) return THEME.yellow;
  return lowColor || THEME.green;
}

function fmtBytes(bytes) {
  let v = Number(bytes) || 0;
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return i === 0 ? Math.round(v) + " B" : v.toFixed(v >= 100 ? 0 : 1) + " " + units[i];
}

function fmtBytesCompact(bytes) {
  let v = Number(bytes) || 0;
  const units = ["B", "K", "M", "G", "T"];
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return i === 0 ? Math.round(v) + "B" : v.toFixed(v >= 10 ? 0 : 1) + units[i];
}

function fmtRate(bps) {
  let v = Number(bps) || 0;
  if (v < 1024) return Math.round(v) + " B/s";
  if (v < 1024 * 1024) return (v / 1024).toFixed(v >= 100 * 1024 ? 0 : 1) + " KB/s";
  if (v < 1024 * 1024 * 1024) return (v / (1024 * 1024)).toFixed(v >= 100 * 1024 * 1024 ? 0 : 1) + " MB/s";
  return (v / (1024 * 1024 * 1024)).toFixed(2) + " GB/s";
}

function fmtRateGauge(bps) {
  let v = Number(bps) || 0;
  if (v < 1024) return { val: String(Math.round(v)), unit: "B/s" };
  if (v < 1024 * 1024) return { val: (v / 1024).toFixed(v >= 100 * 1024 ? 0 : 1), unit: "KB/s" };
  if (v < 1024 * 1024 * 1024) return { val: (v / (1024 * 1024)).toFixed(v >= 10 * 1024 * 1024 ? 0 : 1), unit: "MB/s" };
  return { val: (v / (1024 * 1024 * 1024)).toFixed(1), unit: "GB/s" };
}

function fmtUptime(sec) {
  const s = Math.max(0, Math.floor(Number(sec) || 0));
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d > 0) return d + "d " + h + "h";
  if (h > 0) return h + "h " + m + "m";
  return m + "m";
}

// Smooth logarithmic percentage (1 KB/s -> ~15%, 100 KB/s -> ~40%, 1 MB/s -> ~60%, 10 MB/s -> ~80%, 100+ MB/s -> 100%)
function netGaugePct(bps) {
  const v = Math.max(0, Number(bps) || 0);
  if (v < 64) return 0;
  const pct = (Math.log10(v / 128) / Math.log10((125 * 1024 * 1024) / 128)) * 100;
  return Math.max(4, Math.min(100, pct));
}

function makeArcPath(cx, cy, r, startDeg, endDeg, steps) {
  const p = new Path();
  const n = Math.max(8, steps || 44);
  for (let i = 0; i <= n; i++) {
    const rad = ((startDeg + ((endDeg - startDeg) * i) / n) * Math.PI) / 180;
    const x = cx + Math.cos(rad) * r;
    const y = cy + Math.sin(rad) * r;
    if (i === 0) p.move(new Point(x, y));
    else p.addLine(new Point(x, y));
  }
  return p;
}

function drawRadialGauge(opts) {
  const size = opts.size || 78;
  const stroke = opts.stroke || 7;
  const pct = Math.max(0, Math.min(100, Number(opts.pct) || 0));
  const accent = opts.color || THEME.cyan;
  const startDeg = 140;
  const sweepDeg = 260;

  const ctx = new DrawContext();
  ctx.size = new Size(size, size);
  ctx.opaque = false;
  ctx.respectScreenScale = true;

  const cx = size / 2;
  const cy = size / 2 + size * 0.03;
  const r = (size - stroke * 2 - 4) / 2;

  // Background track arc
  ctx.addPath(makeArcPath(cx, cy, r, startDeg, startDeg + sweepDeg, 48));
  ctx.setStrokeColor(THEME.track);
  ctx.setLineWidth(stroke);
  ctx.strokePath();

  // Active value arc + subtle glow halo
  if (pct > 0.5) {
    const endDeg = startDeg + (sweepDeg * pct) / 100;
    const arc = makeArcPath(cx, cy, r, startDeg, endDeg, Math.max(10, Math.round((pct / 100) * 48)));
    ctx.addPath(arc);
    ctx.setStrokeColor(new Color("#" + accent.hex, 0.24));
    ctx.setLineWidth(stroke + 4);
    ctx.strokePath();

    ctx.addPath(arc);
    ctx.setStrokeColor(accent);
    ctx.setLineWidth(stroke);
    ctx.strokePath();
  }

  // Center primary value
  const valFontSize = opts.valFont || Math.round(size * 0.22);
  const valY = opts.unitText ? (cy - valFontSize * 0.92) : (cy - valFontSize * 0.68);
  ctx.setFont(Font.boldMonospacedSystemFont(valFontSize));
  ctx.setTextColor(THEME.text);
  ctx.setTextAlignedCenter();
  ctx.drawTextInRect(String(opts.valueText || "0%"), new Rect(4, valY, size - 8, valFontSize + 4));

  // Optional unit line under value
  if (opts.unitText) {
    const uSize = Math.max(6.5, Math.round(size * 0.105));
    ctx.setFont(Font.mediumMonospacedSystemFont(uSize));
    ctx.setTextColor(accent);
    ctx.setTextAlignedCenter();
    ctx.drawTextInRect(String(opts.unitText), new Rect(4, valY + valFontSize + 1, size - 8, uSize + 3));
  }

  // Bottom title nestled inside open arc gap
  const lblSize = Math.max(8, Math.round(size * 0.125));
  ctx.setFont(Font.boldSystemFont(lblSize));
  ctx.setTextColor(THEME.muted);
  ctx.setTextAlignedCenter();
  ctx.drawTextInRect(String(opts.title || ""), new Rect(4, size - lblSize - 2, size - 8, lblSize + 2));

  return ctx.getImage();
}

function drawBar(pct, width, height, fillColor) {
  const clamped = Math.max(0, Math.min(100, Number(pct) || 0));
  const ctx = new DrawContext();
  ctx.size = new Size(width, height);
  ctx.opaque = false;
  ctx.respectScreenScale = true;

  const r = height / 2;
  const tr = new Path();
  tr.addRoundedRect(new Rect(0, 0, width, height), r, r);
  ctx.addPath(tr);
  ctx.setFillColor(THEME.track);
  ctx.fillPath();

  if (clamped > 0) {
    const fw = Math.min(width, Math.max(height, (clamped / 100) * width));
    const fb = new Path();
    fb.addRoundedRect(new Rect(0, 0, fw, height), r, r);
    ctx.addPath(fb);
    ctx.setFillColor(fillColor || pctColor(clamped));
    ctx.fillPath();
  }
  return ctx.getImage();
}

function drawHistoryBars(values, maxCap, width, height, colorFn) {
  const items = Array.isArray(values) && values.length > 0 ? values.slice(-24) : [];
  const ctx = new DrawContext();
  ctx.size = new Size(width, height);
  ctx.opaque = false;
  ctx.respectScreenScale = true;

  const base = new Path();
  base.addRoundedRect(new Rect(0, height - 1.5, width, 1.5), 0.75, 0.75);
  ctx.addPath(base);
  ctx.setFillColor(THEME.track);
  ctx.fillPath();

  if (items.length === 0) return ctx.getImage();
  const mx = maxCap > 0 ? maxCap : Math.max(1024, ...items);
  const n = items.length;
  const gap = 2;
  const barW = Math.max(2, (width - gap * (n - 1)) / n);
  const r = Math.min(2, barW / 2);
  const maxH = height - 3;

  for (let i = 0; i < n; i++) {
    const v = Math.max(0, Number(items[i]) || 0);
    const h = Math.max(2, Math.min(1, v / mx) * maxH);
    const p = new Path();
    p.addRoundedRect(new Rect(i * (barW + gap), height - 2 - h, barW, h), r, r);
    ctx.addPath(p);
    ctx.setFillColor(colorFn(v));
    ctx.fillPath();
  }
  return ctx.getImage();
}

function addSymbol(stack, name, size, color) {
  const sym = SFSymbol.named(name);
  if (!sym) return null;
  sym.applyFont(Font.semiboldSystemFont(size));
  const img = stack.addImage(sym.image);
  img.imageSize = new Size(size, size);
  img.tintColor = color || THEME.cyan;
  return img;
}

function addGaugeTile(parent, gaugeOpts, subText, subColor) {
  const col = parent.addStack();
  col.layoutVertically();
  col.centerAlignContent();
  const img = col.addImage(drawRadialGauge(gaugeOpts));
  img.imageSize = new Size(gaugeOpts.size, gaugeOpts.size);
  if (subText) {
    col.addSpacer(1.5);
    const s = col.addText(subText);
    s.font = Font.mediumMonospacedSystemFont(gaugeOpts.subFont || 8.5);
    s.textColor = subColor || THEME.muted;
    s.lineLimit = 1;
    s.minimumScaleFactor = 0.75;
    s.centerAlignText();
  }
  return col;
}

function getMetrics() {
  if (typeof System !== "undefined" && typeof System.metrics === "function") {
    try {
      const m = System.metrics();
      if (m && m.ok) return m;
    } catch (_) {}
  }
  return {
    ok: false,
    hostname: Device.name(),
    os: Device.systemName(),
    arch: "",
    cpuCores: 0,
    cpuPct: 0,
    memUsedBytes: 0,
    memTotalBytes: 0,
    memPct: 0,
    diskDrive: "C:",
    diskUsedBytes: 0,
    diskTotalBytes: 0,
    diskFreeBytes: 0,
    diskPct: 0,
    netInterface: "Network",
    netRxBps: 0,
    netTxBps: 0,
    netTotalBps: 0,
    netLinkBps: 0,
    netRxTotalBytes: 0,
    netTxTotalBytes: 0,
    uptimeSec: 0,
    history: [],
  };
}

function formatClock(now) {
  const tf = new DateFormatter();
  tf.dateFormat = "h:mm a";
  const df = new DateFormatter();
  df.dateFormat = "EEE, MMM d";
  return { time: tf.string(now), date: df.string(now) };
}

function createBaseWidget(pad) {
  const w = new ListWidget();
  const grad = new LinearGradient();
  grad.colors = [THEME.bgTop, THEME.bgMid, THEME.bgBottom];
  grad.locations = [0, 0.55, 1];
  grad.startPoint = new Point(0, 0);
  grad.endPoint = new Point(1, 1);
  w.backgroundGradient = grad;
  w.setPadding(pad[0], pad[1], pad[2], pad[3]);
  w.refreshAfterDate = new Date(Date.now() + 30 * 1000);
  return w;
}

function buildSmall(m, clk) {
  const w = createBaseWidget([10, 10, 10, 10]);
  const net = fmtRateGauge(m.netTotalBps);

  // Header: Host + Clock
  const hdr = w.addStack();
  hdr.layoutHorizontally();
  hdr.centerAlignContent();
  addSymbol(hdr, "desktopcomputer", 12, THEME.cyan);
  hdr.addSpacer(4);
  const host = hdr.addText((m.hostname || "WINDOWS").toUpperCase());
  host.font = Font.boldSystemFont(10);
  host.textColor = THEME.cyan;
  host.lineLimit = 1;
  hdr.addSpacer();
  const tm = hdr.addText(clk.time);
  tm.font = Font.boldMonospacedSystemFont(10.5);
  tm.textColor = THEME.text;
  tm.lineLimit = 1;

  w.addSpacer(6);

  // 3 Mini Gauges
  const row = w.addStack();
  row.layoutHorizontally();
  row.centerAlignContent();
  addGaugeTile(row, {
    size: 46, stroke: 4.5, pct: m.cpuPct, color: pctColor(m.cpuPct, THEME.green),
    valueText: Math.round(m.cpuPct) + "%", title: "CPU", valFont: 10.5, subFont: 7.5,
  });
  row.addSpacer();
  addGaugeTile(row, {
    size: 46, stroke: 4.5, pct: m.memPct, color: pctColor(m.memPct, THEME.purple),
    valueText: Math.round(m.memPct) + "%", title: "RAM", valFont: 10.5, subFont: 7.5,
  });
  row.addSpacer();
  addGaugeTile(row, {
    size: 46, stroke: 4.5, pct: netGaugePct(m.netTotalBps), color: THEME.cyan,
    valueText: net.val, unitText: net.unit, title: "NET", valFont: 9.5, subFont: 7.5,
  });

  w.addSpacer(7);

  // Compact Disk bar
  const dTop = w.addStack();
  dTop.layoutHorizontally();
  const dl = dTop.addText("DISK " + (m.diskDrive || "C:"));
  dl.font = Font.mediumSystemFont(8.5);
  dl.textColor = THEME.muted;
  dTop.addSpacer();
  const dv = dTop.addText(Math.round(m.diskPct) + "% · " + fmtBytesCompact(m.diskFreeBytes) + " free");
  dv.font = Font.boldMonospacedSystemFont(8.5);
  dv.textColor = THEME.text;
  w.addSpacer(2);
  const dBar = w.addImage(drawBar(m.diskPct, 146, 4.5, pctColor(m.diskPct, THEME.blue)));
  dBar.imageSize = new Size(146, 4.5);

  w.addSpacer();
  const foot = w.addText(clk.date + " · Up " + fmtUptime(m.uptimeSec));
  foot.font = Font.regularMonospacedSystemFont(8.5);
  foot.textColor = THEME.dim;
  foot.lineLimit = 1;
  return w;
}

function buildMedium(m, clk) {
  const w = createBaseWidget([10, 14, 10, 14]);
  const net = fmtRateGauge(m.netTotalBps);

  // Top bar: Host + Uptime on left, Clock + Date on right
  const hdr = w.addStack();
  hdr.layoutHorizontally();
  hdr.centerAlignContent();

  const hLeft = hdr.addStack();
  hLeft.layoutVertically();
  const titleRow = hLeft.addStack();
  titleRow.layoutHorizontally();
  titleRow.centerAlignContent();
  addSymbol(titleRow, "desktopcomputer", 13, THEME.cyan);
  titleRow.addSpacer(5);
  const host = titleRow.addText((m.hostname || "WINDOWS").toUpperCase());
  host.font = Font.boldSystemFont(11.5);
  host.textColor = THEME.cyan;
  host.lineLimit = 1;

  const sub = hLeft.addText((m.cpuCores || 0) + " cores · Up " + fmtUptime(m.uptimeSec) + (m.netInterface ? " · " + m.netInterface : ""));
  sub.font = Font.regularMonospacedSystemFont(8.5);
  sub.textColor = THEME.muted;
  sub.lineLimit = 1;

  hdr.addSpacer();

  const hRight = hdr.addStack();
  hRight.layoutVertically();
  const tm = hRight.addText(clk.time);
  tm.font = Font.boldMonospacedSystemFont(16);
  tm.textColor = THEME.text;
  tm.rightAlignText();
  tm.lineLimit = 1;
  const dt = hRight.addText(clk.date);
  dt.font = Font.mediumSystemFont(8.5);
  dt.textColor = THEME.muted;
  dt.rightAlignText();
  dt.lineLimit = 1;

  w.addSpacer(6);

  // 3 Radial Gauges
  const gRow = w.addStack();
  gRow.layoutHorizontally();
  gRow.centerAlignContent();

  addGaugeTile(
    gRow,
    {
      size: 76, stroke: 6.5, pct: m.cpuPct, color: pctColor(m.cpuPct, THEME.green),
      valueText: Math.round(m.cpuPct) + "%", title: "CPU", valFont: 16, subFont: 8.2,
    },
    (m.cpuCores || 0) + " threads",
    THEME.muted
  );
  gRow.addSpacer();
  addGaugeTile(
    gRow,
    {
      size: 76, stroke: 6.5, pct: m.memPct, color: pctColor(m.memPct, THEME.purple),
      valueText: Math.round(m.memPct) + "%", title: "RAM", valFont: 16, subFont: 8.2,
    },
    fmtBytesCompact(m.memUsedBytes) + " / " + fmtBytesCompact(m.memTotalBytes),
    THEME.muted
  );
  gRow.addSpacer();
  addGaugeTile(
    gRow,
    {
      size: 76, stroke: 6.5, pct: netGaugePct(m.netTotalBps), color: THEME.cyan,
      valueText: net.val, unitText: net.unit, title: "NET", valFont: 14, subFont: 8.2,
    },
    "↓" + fmtBytesCompact(m.netRxBps) + " ↑" + fmtBytesCompact(m.netTxBps),
    THEME.cyan
  );

  w.addSpacer();

  // Bottom Disk + Bandwidth summary bar
  const bot = w.addStack();
  bot.layoutHorizontally();
  bot.centerAlignContent();
  const dLbl = bot.addText((m.diskDrive || "C:") + " " + Math.round(m.diskPct) + "%");
  dLbl.font = Font.boldMonospacedSystemFont(8.5);
  dLbl.textColor = THEME.blue;
  bot.addSpacer(6);
  const dImg = bot.addImage(drawBar(m.diskPct, 110, 4.5, pctColor(m.diskPct, THEME.blue)));
  dImg.imageSize = new Size(110, 4.5);
  bot.addSpacer();
  const freeTxt = bot.addText(fmtBytes(m.diskFreeBytes) + " free");
  freeTxt.font = Font.regularMonospacedSystemFont(8.5);
  freeTxt.textColor = THEME.muted;
  freeTxt.lineLimit = 1;

  return w;
}

function buildExpanded(m, clk, family) {
  const isXL = family === "extraLarge";
  const isXLP = family === "extraLargePortrait";
  const fullW = isXL ? 620 : (isXLP ? 336 : 316);
  const colW = Math.floor((fullW - 14) / 2);
  const gaugeSz = isXL ? 104 : (isXLP ? 94 : 88);
  const pad = isXL ? [14, 18, 12, 18] : [12, 15, 12, 15];

  const w = createBaseWidget(pad);
  const net = fmtRateGauge(m.netTotalBps);

  // Hero Header: Clock + Date on left, Host + OS + Uptime on right
  const hdr = w.addStack();
  hdr.layoutHorizontally();
  hdr.centerAlignContent();

  const hLeft = hdr.addStack();
  hLeft.layoutVertically();
  const tm = hLeft.addText(clk.time);
  tm.font = Font.boldMonospacedSystemFont(isXL ? 30 : 26);
  tm.textColor = THEME.text;
  tm.lineLimit = 1;
  const dt = hLeft.addText(clk.date);
  dt.font = Font.mediumSystemFont(10.5);
  dt.textColor = THEME.muted;

  hdr.addSpacer();

  const hRight = hdr.addStack();
  hRight.layoutVertically();
  const pcRow = hRight.addStack();
  pcRow.layoutHorizontally();
  pcRow.centerAlignContent();
  addSymbol(pcRow, "desktopcomputer", 13, THEME.cyan);
  pcRow.addSpacer(5);
  const hn = pcRow.addText((m.hostname || "WINDOWS").toUpperCase());
  hn.font = Font.boldSystemFont(12);
  hn.textColor = THEME.cyan;
  const osTxt = hRight.addText((m.os || "Windows") + " · " + (m.arch || "x64") + " · " + (m.cpuCores || 0) + "c");
  osTxt.font = Font.regularMonospacedSystemFont(9);
  osTxt.textColor = THEME.muted;
  const upTxt = hRight.addText("Up " + fmtUptime(m.uptimeSec) + (m.hasBattery ? " · Bat " + m.batteryPct + "%" : ""));
  upTxt.font = Font.regularMonospacedSystemFont(9);
  upTxt.textColor = THEME.green;

  w.addSpacer(10);

  // 3 Oversized Radial Gauges
  const gRow = w.addStack();
  gRow.layoutHorizontally();
  gRow.centerAlignContent();

  addGaugeTile(
    gRow,
    {
      size: gaugeSz, stroke: 7.5, pct: m.cpuPct, color: pctColor(m.cpuPct, THEME.green),
      valueText: m.cpuPct.toFixed(0) + "%", title: "CPU", valFont: isXL ? 20 : 18, subFont: 9,
    },
    (m.cpuCores || 0) + " logical cores",
    THEME.muted
  );
  gRow.addSpacer();
  addGaugeTile(
    gRow,
    {
      size: gaugeSz, stroke: 7.5, pct: m.memPct, color: pctColor(m.memPct, THEME.purple),
      valueText: m.memPct.toFixed(0) + "%", title: "RAM", valFont: isXL ? 20 : 18, subFont: 9,
    },
    fmtBytes(m.memUsedBytes) + " / " + fmtBytes(m.memTotalBytes),
    THEME.muted
  );
  gRow.addSpacer();
  addGaugeTile(
    gRow,
    {
      size: gaugeSz, stroke: 7.5, pct: netGaugePct(m.netTotalBps), color: THEME.cyan,
      valueText: net.val, unitText: net.unit, title: "NET", valFont: isXL ? 18 : 16, subFont: 9,
    },
    "↓" + fmtBytesCompact(m.netRxBps) + "/s  ↑" + fmtBytesCompact(m.netTxBps) + "/s",
    THEME.cyan
  );

  w.addSpacer(12);

  // Activity Sparklines (CPU + Network History)
  const hist = Array.isArray(m.history) ? m.history : [];
  const cpuHist = hist.map((p) => p.cpu);
  const netHist = hist.map((p) => p.netBps);

  const charts = w.addStack();
  charts.layoutHorizontally();

  const cLeft = charts.addStack();
  cLeft.layoutVertically();
  cLeft.size = new Size(colW, 0);
  const clHdr = cLeft.addText("CPU ACTIVITY");
  clHdr.font = Font.boldSystemFont(9);
  clHdr.textColor = THEME.green;
  cLeft.addSpacer(3);
  const cImg = cLeft.addImage(drawHistoryBars(cpuHist, 100, colW, isXLP ? 38 : 28, (v) => pctColor(v, THEME.green)));
  cImg.imageSize = new Size(colW, isXLP ? 38 : 28);

  charts.addSpacer(14);

  const cRight = charts.addStack();
  cRight.layoutVertically();
  cRight.size = new Size(colW, 0);
  const crHdr = cRight.addText("NETWORK ACTIVITY");
  crHdr.font = Font.boldSystemFont(9);
  crHdr.textColor = THEME.cyan;
  cRight.addSpacer(3);
  const nImg = cRight.addImage(drawHistoryBars(netHist, 0, colW, isXLP ? 38 : 28, () => THEME.cyan));
  nImg.imageSize = new Size(colW, isXLP ? 38 : 28);

  w.addSpacer(10);

  // Disk & Network Detail Bars
  const dHdr = w.addStack();
  dHdr.layoutHorizontally();
  const dl = dHdr.addText("SYSTEM DRIVE (" + (m.diskDrive || "C:") + ")");
  dl.font = Font.boldSystemFont(9);
  dl.textColor = THEME.blue;
  dHdr.addSpacer();
  const dv = dHdr.addText(fmtBytes(m.diskUsedBytes) + " / " + fmtBytes(m.diskTotalBytes) + " (" + m.diskPct.toFixed(1) + "%)");
  dv.font = Font.boldMonospacedSystemFont(9);
  dv.textColor = THEME.text;
  w.addSpacer(3);
  const dBar = w.addImage(drawBar(m.diskPct, fullW, 6, pctColor(m.diskPct, THEME.blue)));
  dBar.imageSize = new Size(fullW, 6);

  w.addSpacer(8);
  const netRow = w.addStack();
  netRow.layoutHorizontally();
  const nl = netRow.addText("INTERFACE: " + (m.netInterface || "Active"));
  nl.font = Font.boldSystemFont(9);
  nl.textColor = THEME.cyan;
  netRow.addSpacer();
  const linkStr = m.netLinkBps > 0 ? "Link " + Math.round((m.netLinkBps * 8) / 1000000) + " Mbps" : "";
  const nr = netRow.addText(linkStr);
  nr.font = Font.regularMonospacedSystemFont(8.5);
  nr.textColor = THEME.muted;

  w.addSpacer(3);
  const rates = w.addText("Down: " + fmtRate(m.netRxBps) + " (" + fmtBytes(m.netRxTotalBytes) + ")  ·  Up: " + fmtRate(m.netTxBps) + " (" + fmtBytes(m.netTxTotalBytes) + ")");
  rates.font = Font.regularMonospacedSystemFont(8.5);
  rates.textColor = THEME.text;
  rates.lineLimit = 1;
  rates.minimumScaleFactor = 0.8;

  w.addSpacer();
  const foot = w.addText(args.widgetParameter ? ("Param: " + args.widgetParameter) : "Local Windows telemetry via System.metrics() · Right-click to customize");
  foot.font = Font.regularSystemFont(8.5);
  foot.textColor = THEME.dim;
  foot.lineLimit = 1;
  return w;
}

function buildAccessoryInline(m, clk) {
  const w = new ListWidget();
  w.addText(clk.time + " · CPU " + Math.round(m.cpuPct) + "% · RAM " + Math.round(m.memPct) + "%");
  return w;
}

function buildAccessoryCircular(m) {
  const w = new ListWidget();
  const t1 = w.addText("CPU");
  t1.font = Font.boldSystemFont(8.5);
  t1.centerAlignText();
  const t2 = w.addText(Math.round(m.cpuPct) + "%");
  t2.font = Font.boldMonospacedSystemFont(13);
  t2.centerAlignText();
  const t3 = w.addText("R" + Math.round(m.memPct) + "%");
  t3.font = Font.regularMonospacedSystemFont(8.5);
  t3.centerAlignText();
  return w;
}

function buildAccessoryRectangular(m, clk) {
  const w = new ListWidget();
  const r1 = w.addText((m.hostname || "Windows") + " · " + clk.time);
  r1.font = Font.boldSystemFont(11);
  r1.lineLimit = 1;
  const r2 = w.addText("CPU " + Math.round(m.cpuPct) + "% · RAM " + Math.round(m.memPct) + "%");
  r2.font = Font.regularMonospacedSystemFont(9.5);
  r2.lineLimit = 1;
  const r3 = w.addText("Net " + fmtRate(m.netTotalBps) + " · " + (m.diskDrive || "C:") + " " + Math.round(m.diskPct) + "%");
  r3.font = Font.regularMonospacedSystemFont(9.5);
  r3.lineLimit = 1;
  return w;
}

const m = getMetrics();
const clk = formatClock(new Date());
const fam = config.widgetFamily || "medium";

let w;
if (fam === "accessoryInline") w = buildAccessoryInline(m, clk);
else if (fam === "accessoryCircular") w = buildAccessoryCircular(m);
else if (fam === "accessoryRectangular") w = buildAccessoryRectangular(m, clk);
else if (fam === "small") w = buildSmall(m, clk);
else if (fam === "medium") w = buildMedium(m, clk);
else w = buildExpanded(m, clk, fam);

Script.setWidget(w);
Script.complete();
`

func readJSONWithBackup(path string, dst interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		_ = os.WriteFile(path+".bak", data, 0o644)
		return err
	}
	return nil
}

func writeJSONAtomic(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		if err2 := os.Rename(tmp, path); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

func deepCopyWidget(w WidgetConfig) WidgetConfig {
	if w.Stack != nil {
		sc := *w.Stack
		if sc.Items != nil {
			items := make([]StackItem, len(sc.Items))
			copy(items, sc.Items)
			sc.Items = items
		}
		w.Stack = &sc
	}
	return w
}

// Widgets returns a deep copy of all saved widgets.
func (s *Store) Widgets() []WidgetConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]WidgetConfig, len(s.widgets))
	for i, w := range s.widgets {
		out[i] = deepCopyWidget(w)
	}
	return out
}

// GetWidget returns a deep copy of a widget by ID.
func (s *Store) GetWidget(id string) (WidgetConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.widgets {
		if w.ID == id {
			return deepCopyWidget(w), true
		}
	}
	return WidgetConfig{}, false
}

// UpsertWidget creates or updates a widget and persists widgets.json.
func (s *Store) UpsertWidget(w WidgetConfig) (WidgetConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w = deepCopyWidget(w)
	now := time.Now()
	if w.ID == "" {
		w.ID = newID()
		w.Created = now
		w.Visible = true
		w.LockAspectRatio = true
	}
	if strings.TrimSpace(w.Name) == "" {
		refScript := w.ScriptName
		if refScript == "" && w.Stack != nil && len(w.Stack.Items) > 0 {
			refScript = w.Stack.Items[0].ScriptName
		}
		base := strings.TrimSuffix(filepath.Base(refScript), filepath.Ext(refScript))
		if base == "" || base == "." {
			base = "Widget"
		}
		w.Name = base
	}
	w = NormalizeWidget(w)
	w.Modified = now

	replaced := false
	for i := range s.widgets {
		if s.widgets[i].ID == w.ID {
			if w.Created.IsZero() {
				w.Created = s.widgets[i].Created
			}
			s.widgets[i] = w
			replaced = true
			break
		}
	}
	if !replaced {
		s.widgets = append(s.widgets, w)
	}
	return deepCopyWidget(w), writeJSONAtomic(s.widgetsPath(), s.widgets)
}

// UpdateWidgetGeometry updates a widget's position and/or dimensions without clobbering other fields.
func (s *Store) UpdateWidgetGeometry(id string, x, y, width, height int) (WidgetConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.widgets {
		if s.widgets[i].ID == id {
			s.widgets[i].X = x
			s.widgets[i].Y = y
			s.widgets[i].HasPosition = true
			if width > 0 {
				s.widgets[i].Width = width
			}
			if height > 0 {
				s.widgets[i].Height = height
			}
			s.widgets[i].Modified = time.Now()
			w := s.widgets[i]
			return w, writeJSONAtomic(s.widgetsPath(), s.widgets)
		}
	}
	return WidgetConfig{}, fmt.Errorf("widget %q not found", id)
}

// UpdateWidgetDesktopID persists the Windows Virtual Desktop GUID assigned to a widget.
func (s *Store) UpdateWidgetDesktopID(id, desktopID string) error {
	if desktopID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.widgets {
		if s.widgets[i].ID == id {
			if s.widgets[i].DesktopID == desktopID {
				return nil
			}
			s.widgets[i].DesktopID = desktopID
			return writeJSONAtomic(s.widgetsPath(), s.widgets)
		}
	}
	return nil
}

// UpdateWidgetStackIndex persists the active card index for a Smart Stack widget.
func (s *Store) UpdateWidgetStackIndex(id string, activeIndex int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.widgets {
		if s.widgets[i].ID == id {
			if !s.widgets[i].IsStack() {
				return nil
			}
			enabledCount := len(s.widgets[i].Stack.EnabledItems())
			if enabledCount <= 0 {
				activeIndex = 0
			} else {
				if activeIndex < 0 {
					activeIndex = 0
				} else if activeIndex >= enabledCount {
					activeIndex = enabledCount - 1
				}
			}
			if s.widgets[i].Stack.ActiveIndex == activeIndex {
				return nil
			}
			s.widgets[i].Stack.ActiveIndex = activeIndex
			return writeJSONAtomic(s.widgetsPath(), s.widgets)
		}
	}
	return nil
}

// UpdateWidgetStackPaused toggles or sets the paused state for a Smart Stack widget.
func (s *Store) UpdateWidgetStackPaused(id string, paused bool) (WidgetConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.widgets {
		if s.widgets[i].ID == id {
			if !s.widgets[i].IsStack() {
				return deepCopyWidget(s.widgets[i]), nil
			}
			s.widgets[i].Stack.Paused = paused
			s.widgets[i].Modified = time.Now()
			return deepCopyWidget(s.widgets[i]), writeJSONAtomic(s.widgetsPath(), s.widgets)
		}
	}
	return WidgetConfig{}, fmt.Errorf("widget %q not found", id)
}

// DeleteWidget removes a widget by ID.
func (s *Store) DeleteWidget(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.widgets[:0]
	for _, w := range s.widgets {
		if w.ID != id {
			out = append(out, w)
		}
	}
	s.widgets = out
	return writeJSONAtomic(s.widgetsPath(), s.widgets)
}

// GetSettings returns the current global Settings.
func (s *Store) GetSettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SaveSettings persists Settings to settings.json.
func (s *Store) SaveSettings(cfg Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.Theme == "" {
		cfg.Theme = "dark"
	}
	if cfg.DefaultRefreshSeconds <= 0 {
		cfg.DefaultRefreshSeconds = 600
	}
	cfg.AutoCheckUpdatesSet = true
	if cfg.ScriptTimeoutSeconds <= 0 {
		cfg.ScriptTimeoutSeconds = 45
	} else if cfg.ScriptTimeoutSeconds < 5 {
		cfg.ScriptTimeoutSeconds = 5
	} else if cfg.ScriptTimeoutSeconds > 300 {
		cfg.ScriptTimeoutSeconds = 300
	}
	cfg.PeekHotkeySet = true
	if _, _, norm, ok := parseHotkeySpec(cfg.PeekHotkey); ok {
		cfg.PeekHotkey = norm
	} else {
		cfg.PeekHotkey = ""
	}
	s.settings = cfg
	return writeJSONAtomic(s.settingsPath(), s.settings)
}

// ListScripts returns metadata for all .js scripts in ScriptsDir().
func (s *Store) ListScripts() ([]ScriptInfo, error) {
	entries, err := os.ReadDir(s.ScriptsDir())
	if err != nil {
		return nil, err
	}
	out := make([]ScriptInfo, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".js") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		name := e.Name()
		seen[name] = struct{}{}
		modNano := info.ModTime().UnixNano()
		sz := info.Size()

		s.mu.Lock()
		cached, ok := s.descCache[name]
		s.mu.Unlock()
		var desc string
		if ok && cached.size == sz && cached.modNano == modNano {
			desc = cached.desc
		} else {
			desc = readScriptDescription(filepath.Join(s.ScriptsDir(), name))
			s.mu.Lock()
			if s.descCache == nil {
				s.descCache = make(map[string]cachedScriptDesc, len(entries))
			}
			s.descCache[name] = cachedScriptDesc{size: sz, modNano: modNano, desc: desc}
			s.mu.Unlock()
		}
		out = append(out, ScriptInfo{
			Name:        name,
			Size:        sz,
			Modified:    info.ModTime(),
			Description: desc,
		})
	}
	s.mu.Lock()
	for k := range s.descCache {
		if _, ok := seen[k]; !ok {
			delete(s.descCache, k)
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func readScriptDescription(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 0; i < 4 && sc.Scan(); i++ {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "//") {
			comment := strings.TrimSpace(strings.TrimPrefix(line, "//"))
			if comment != "" && !strings.HasPrefix(comment, "Variables used by Scriptable") && !strings.HasPrefix(comment, "icon-color:") {
				return comment
			}
		} else if line != "" {
			break
		}
	}
	return ""
}

// SanitizeScriptName validates a library script filename and ensures a .js extension.
func SanitizeScriptName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("script name cannot be empty")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) || name == "." || name == ".." {
		return "", fmt.Errorf("invalid script name %q", name)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".js") {
		name += ".js"
	}
	return name, nil
}

// ReadScript returns the source code of a library script (or an absolute path if provided).
func (s *Store) ReadScript(name string) (string, error) {
	if filepath.IsAbs(name) {
		b, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	clean, err := SanitizeScriptName(name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(s.ScriptsDir(), clean))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// SaveScript writes a script into ScriptsDir().
func (s *Store) SaveScript(name, content string) (string, error) {
	clean, err := SanitizeScriptName(name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(s.ScriptsDir(), clean), []byte(content), 0o644); err != nil {
		return "", err
	}
	return clean, nil
}

// ImportScriptFile copies an external .js file into ScriptsDir() and returns its stored name.
func (s *Store) ImportScriptFile(srcPath string) (string, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", fmt.Errorf("read script %s: %w", srcPath, err)
	}
	base := filepath.Base(srcPath)
	return s.SaveScript(base, string(data))
}

// DeleteScript removes a script from ScriptsDir().
func (s *Store) DeleteScript(name string) error {
	clean, err := SanitizeScriptName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(s.ScriptsDir(), clean))
}
