// Built-in vector SVG icon map for Apple SF Symbols used in Scriptable widgets.
// All icons use a 24x24 viewBox and inherit currentColor for crisp tintColor rendering.
(function (global) {
  const ICONS = {
    // --- RackNerd MOTD Suite & Infrastructure ---
    "server.rack":
      '<rect x="2" y="3" width="20" height="5.5" rx="1.5" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="6" cy="5.75" r="1" fill="currentColor"/><line x1="10" y1="5.75" x2="18.5" y2="5.75" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>' +
      '<rect x="2" y="9.25" width="20" height="5.5" rx="1.5" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="6" cy="12" r="1" fill="currentColor"/><line x1="10" y1="12" x2="18.5" y2="12" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>' +
      '<rect x="2" y="15.5" width="20" height="5.5" rx="1.5" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="6" cy="18.25" r="1" fill="currentColor"/><line x1="10" y1="18.25" x2="18.5" y2="18.25" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>',

    "cpu":
      '<rect x="6" y="6" width="12" height="12" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><rect x="9.5" y="9.5" width="5" height="5" rx="0.8" fill="currentColor"/>' +
      '<path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "bolt.fill":
      '<path d="M13.5 2L4.5 13.5h6.2L9.8 22l9.7-12h-6.3L13.5 2z" fill="currentColor"/>',

    "bolt":
      '<path d="M13.5 2.5L5 13.5h6l-1 8 9-11.5h-6l.5-7.5z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/>',

    "shield.checkered":
      '<path d="M12 2.2L4 5.5v6.2c0 5.1 3.4 9.5 8 10.8 4.6-1.3 8-5.7 8-10.8V5.5L12 2.2z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/>' +
      '<path d="M12 3v9H4.6V6L12 3zM12 12h7.4c-.3 4.1-3.1 7.8-7.4 9.2V12z" fill="currentColor" opacity="0.85"/>',

    "shield.lefthalf.filled":
      '<path d="M12 2.2L4 5.5v6.2c0 5.1 3.4 9.5 8 10.8 4.6-1.3 8-5.7 8-10.8V5.5L12 2.2z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/>' +
      '<path d="M12 2.5L4.5 5.6v6.1c0 4.8 3.2 9 7.5 10.2V2.5z" fill="currentColor"/>',

    "shield.fill":
      '<path d="M12 2L4 5.3v6.4c0 5.2 3.4 9.7 8 11 4.6-1.3 8-5.8 8-11V5.3L12 2z" fill="currentColor"/>',

    "dice.fill":
      '<rect x="3" y="3" width="18" height="18" rx="4" fill="currentColor"/>' +
      '<circle cx="8" cy="8" r="1.5" fill="#0b1120"/><circle cx="16" cy="8" r="1.5" fill="#0b1120"/><circle cx="12" cy="12" r="1.5" fill="#0b1120"/><circle cx="8" cy="16" r="1.5" fill="#0b1120"/><circle cx="16" cy="16" r="1.5" fill="#0b1120"/>',

    "books.vertical.fill":
      '<rect x="3" y="4" width="4.5" height="16" rx="1.1" fill="currentColor"/><rect x="9.5" y="3" width="4.5" height="17" rx="1.1" fill="currentColor"/><path d="M16 4.8l4.2-.8 2.4 15.2-4.2.8L16 4.8z" fill="currentColor"/>',

    "network":
      '<circle cx="12" cy="12" r="9.5" fill="none" stroke="currentColor" stroke-width="2"/><ellipse cx="12" cy="12" rx="4.2" ry="9.5" fill="none" stroke="currentColor" stroke-width="1.8"/><line x1="2.8" y1="9" x2="21.2" y2="9" stroke="currentColor" stroke-width="1.8"/><line x1="2.8" y1="15" x2="21.2" y2="15" stroke="currentColor" stroke-width="1.8"/>',

    "checklist":
      '<path d="M3.5 6.5l1.6 1.6L8.2 5M3.5 12l1.6 1.6L8.2 10.5M3.5 17.5l1.6 1.6L8.2 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>' +
      '<path d="M11 6.5h9.5M11 12h9.5M11 17.5h9.5" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "paperplane.fill":
      '<path d="M21.4 3.1a.9.9 0 0 0-1-.2L2.8 10.1a.9.9 0 0 0 .1 1.7l6.9 2.3 2.3 6.9a.9.9 0 0 0 1.7.1l7.8-17a.9.9 0 0 0-.2-1z" fill="currentColor"/>',

    "exclamationmark.triangle.fill":
      '<path d="M10.7 3.3L2.3 18.2A1.5 1.5 0 0 0 3.6 20.5h16.8a1.5 1.5 0 0 0 1.3-2.3L13.3 3.3a1.5 1.5 0 0 0-2.6 0z" fill="currentColor"/>' +
      '<path d="M12 8.5v5" stroke="#0b1120" stroke-width="2.2" stroke-linecap="round"/><circle cx="12" cy="16.7" r="1.25" fill="#0b1120"/>',

    "sparkles":
      '<path d="M12 2l2.2 6.2L20.5 10l-6.3 2.2L12 18.5l-2.2-6.3L3.5 10l6.3-1.8L12 2z" fill="currentColor"/>' +
      '<path d="M19 15l1 2.7 2.7 1-2.7 1-1 2.7-1-2.7-2.7-1 2.7-1 1-2.7z" fill="currentColor" opacity="0.85"/>',

    // --- Common System, UI & Status Symbols ---
    "globe":
      '<circle cx="12" cy="12" r="9.5" fill="none" stroke="currentColor" stroke-width="2"/><ellipse cx="12" cy="12" rx="4.2" ry="9.5" fill="none" stroke="currentColor" stroke-width="1.8"/><line x1="2.5" y1="12" x2="21.5" y2="12" stroke="currentColor" stroke-width="1.8"/>',

    "desktopcomputer":
      '<rect x="2.5" y="3.5" width="19" height="13" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><line x1="8" y1="20.5" x2="16" y2="20.5" stroke="currentColor" stroke-width="2" stroke-linecap="round"/><line x1="12" y1="16.5" x2="12" y2="20.5" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "wifi":
      '<path d="M2.5 8.8a13.5 13.5 0 0 1 19 0M5.8 12.2a9 9 0 0 1 12.4 0M9.2 15.6a4.5 4.5 0 0 1 5.6 0" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round"/><circle cx="12" cy="19.2" r="1.5" fill="currentColor"/>',

    "memorychip":
      '<rect x="5" y="5" width="14" height="14" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><rect x="8.5" y="8.5" width="7" height="7" rx="1" fill="currentColor"/>' +
      '<path d="M8 2v3M12 2v3M16 2v3M8 19v3M12 19v3M16 19v3M2 8h3M2 12h3M2 16h3M19 8h3M19 12h3M19 16h3" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>',

    "internaldrive":
      '<rect x="3" y="5" width="18" height="14" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><line x1="3" y1="14" x2="21" y2="14" stroke="currentColor" stroke-width="1.8"/><circle cx="17" cy="16.5" r="1.1" fill="currentColor"/>',

    "externaldrive.fill":
      '<rect x="3" y="5" width="18" height="14" rx="3" fill="currentColor"/><circle cx="17" cy="15.5" r="1.3" fill="#0b1120"/>',

    "terminal.fill":
      '<rect x="2.5" y="4" width="19" height="16" rx="3" fill="currentColor"/><path d="M7 9l3.5 3L7 15M12.5 15H17" fill="none" stroke="#0b1120" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',

    "terminal":
      '<rect x="2.5" y="4" width="19" height="16" rx="3" fill="none" stroke="currentColor" stroke-width="2"/><path d="M7 9l3.5 3L7 15M12.5 15H17" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',

    "clock.fill":
      '<circle cx="12" cy="12" r="9.5" fill="currentColor"/><path d="M12 7v5.2l3.6 2.1" fill="none" stroke="#0b1120" stroke-width="2.1" stroke-linecap="round"/>',

    "clock":
      '<circle cx="12" cy="12" r="9.5" fill="none" stroke="currentColor" stroke-width="2"/><path d="M12 7v5.2l3.6 2.1" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "calendar":
      '<rect x="3" y="4.5" width="18" height="16.5" rx="2.5" fill="none" stroke="currentColor" stroke-width="2"/><line x1="3" y1="9.5" x2="21" y2="9.5" stroke="currentColor" stroke-width="2"/><path d="M8 2.5v3.5M16 2.5v3.5" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "bell.fill":
      '<path d="M18 15.5V10a6 6 0 1 0-12 0v5.5L4 18h16l-2-2.5zM9.8 19.5a2.3 2.3 0 0 0 4.4 0" fill="currentColor"/>',

    "gear":
      '<circle cx="12" cy="12" r="3.5" fill="none" stroke="currentColor" stroke-width="2"/><path d="M12 2.5v2.3M12 19.2v2.3M2.5 12h2.3M19.2 12h2.3M5.3 5.3l1.6 1.6M17.1 17.1l1.6 1.6M18.7 5.3l-1.6 1.6M6.9 17.1l-1.6 1.6" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/>',

    "gearshape.fill":
      '<circle cx="12" cy="12" r="3.5" fill="none" stroke="currentColor" stroke-width="2.4"/><path d="M12 2.5v2.5M12 19v2.5M2.5 12H5M19 12h2.5M5.3 5.3l1.8 1.8M16.9 16.9l1.8 1.8M18.7 5.3l-1.8 1.8M7.1 16.9l-1.8 1.8" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"/>',

    "lock.fill":
      '<rect x="5" y="10.5" width="14" height="10.5" rx="2.5" fill="currentColor"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3" fill="none" stroke="currentColor" stroke-width="2.2"/>',

    "lock.open.fill":
      '<rect x="5" y="10.5" width="14" height="10.5" rx="2.5" fill="currentColor"/><path d="M8 10.5V7.5a4 4 0 0 1 7.6-1.6" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/>',

    "checkmark.circle.fill":
      '<circle cx="12" cy="12" r="9.5" fill="currentColor"/><path d="M8 12.3l2.7 2.7 5.5-5.8" fill="none" stroke="#0b1120" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',

    "xmark.circle.fill":
      '<circle cx="12" cy="12" r="9.5" fill="currentColor"/><path d="M8.8 8.8l6.4 6.4M15.2 8.8l-6.4 6.4" stroke="#0b1120" stroke-width="2.2" stroke-linecap="round"/>',

    "info.circle.fill":
      '<circle cx="12" cy="12" r="9.5" fill="currentColor"/><circle cx="12" cy="8.2" r="1.2" fill="#0b1120"/><path d="M12 11.2v5.3" stroke="#0b1120" stroke-width="2.2" stroke-linecap="round"/>',

    "chart.bar.fill":
      '<rect x="3.5" y="12" width="4" height="9" rx="1" fill="currentColor"/><rect x="10" y="7" width="4" height="14" rx="1" fill="currentColor"/><rect x="16.5" y="3" width="4" height="18" rx="1" fill="currentColor"/>',

    "chart.line.uptrend.xyaxis":
      '<path d="M3 19.5h18M4.5 16l4.8-5 4 3.2L19.5 6" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/><path d="M15.5 6h4v4" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/>',

    "arrow.up":
      '<path d="M12 19V5M6 11l6-6 6 6" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',

    "arrow.down":
      '<path d="M12 5v14M6 13l6 6 6-6" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',

    "arrow.clockwise":
      '<path d="M20 12a8 8 0 1 1-2.3-5.7L20 8.5M20 3.5v5h-5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',

    "house.fill":
      '<path d="M3.5 11.2L12 4l8.5 7.2V20a1 1 0 0 1-1 1H14.5v-5.5h-5V21H4.5a1 1 0 0 1-1-1v-8.8z" fill="currentColor"/>',

    "star.fill":
      '<path d="M12 2.5l2.9 6 6.6.9-4.8 4.6 1.2 6.5L12 17.3 6.1 20.5l1.2-6.5-4.8-4.6 6.6-.9L12 2.5z" fill="currentColor"/>',

    "heart.fill":
      '<path d="M12 20.5s-8-4.9-8-10.8A4.7 4.7 0 0 1 12 6.4a4.7 4.7 0 0 1 8 3.3c0 5.9-8 10.8-8 10.8z" fill="currentColor"/>',

    "flame.fill":
      '<path d="M12.5 2.5c1.5 3.4 6 6 6 11.2a6.5 6.5 0 0 1-13 0c0-3 1.8-5.4 3.5-7-.1 1.7.7 2.8 1.8 3.1-.5-2.6.4-5.2 1.7-7.3z" fill="currentColor"/>',

    "envelope.fill":
      '<rect x="2.5" y="5" width="19" height="14" rx="2.5" fill="currentColor"/><path d="M3.5 7l8.5 6 8.5-6" fill="none" stroke="#0b1120" stroke-width="2" stroke-linejoin="round"/>',

    "person.fill":
      '<circle cx="12" cy="7.5" r="4" fill="currentColor"/><path d="M4.5 20c0-3.9 3.4-6.5 7.5-6.5s7.5 2.6 7.5 6.5" fill="currentColor"/>',

    "folder.fill":
      '<path d="M3 6.5A2 2 0 0 1 5 4.5h4.4l2 2H19a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11z" fill="currentColor"/>',

    "doc.text.fill":
      '<path d="M6 2.5h8l5 5v14a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 5 21.5v-17.5A1.5 1.5 0 0 1 6.5 2.5z" fill="currentColor"/><path d="M8.5 11.5h7M8.5 15h7M8.5 18.5h4.5" stroke="#0b1120" stroke-width="1.8" stroke-linecap="round"/>',

    "play.fill":
      '<path d="M6.5 4.2l13 7.8-13 7.8V4.2z" fill="currentColor"/>',

    "pause.fill":
      '<rect x="6" y="4.5" width="4.2" height="15" rx="1" fill="currentColor"/><rect x="13.8" y="4.5" width="4.2" height="15" rx="1" fill="currentColor"/>',

    "music.note":
      '<path d="M9.5 17.5V6l10-2v11.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/><circle cx="7" cy="17.5" r="2.6" fill="currentColor"/><circle cx="17" cy="15.5" r="2.6" fill="currentColor"/>',

    "battery.100":
      '<rect x="2.5" y="7" width="16.5" height="10" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><rect x="4.8" y="9.2" width="11.9" height="5.6" rx="0.8" fill="currentColor"/><rect x="20.5" y="10" width="1.8" height="4" rx="0.8" fill="currentColor"/>',

    "bitcoinsign.circle.fill":
      '<circle cx="12" cy="12" r="9.5" fill="currentColor"/><path d="M9.5 7.5h3.5a2 2 0 0 1 0 4H9.5m0-4v9m0-5h4a2.2 2.2 0 0 1 0 4.5H9.5M11 6v1.5M13.2 6v1.5M11 16.5V18M13.2 16.5V18" fill="none" stroke="#0b1120" stroke-width="1.8" stroke-linecap="round"/>',

    "dollarsign.circle.fill":
      '<circle cx="12" cy="12" r="9.5" fill="currentColor"/><path d="M12 6.5v11M14.8 9.2c0-1.1-1.2-1.9-2.8-1.9s-2.7.8-2.7 1.9c0 2.4 5.5 1.5 5.5 4.2 0 1.2-1.2 2.1-2.8 2.1s-2.8-.9-2.8-2.1" fill="none" stroke="#0b1120" stroke-width="1.9" stroke-linecap="round"/>',

    // --- Weather Symbols ---
    "sun.max.fill":
      '<circle cx="12" cy="12" r="4.8" fill="currentColor"/><path d="M12 2.5v2.4M12 19.1v2.4M2.5 12h2.4M19.1 12h2.4M5.3 5.3l1.7 1.7M17 17l1.7 1.7M18.7 5.3L17 7M7 17l-1.7 1.7" stroke="currentColor" stroke-width="2.1" stroke-linecap="round"/>',

    "moon.stars.fill":
      '<path d="M14.5 3.5a8.5 8.5 0 1 0 6.8 13.6 7 7 0 0 1-6.8-13.6z" fill="currentColor"/><path d="M18.5 4l.7 1.8 1.8.7-1.8.7-.7 1.8-.7-1.8-1.8-.7 1.8-.7.7-1.8z" fill="currentColor"/>',

    "cloud.fill":
      '<path d="M7 19h10.5a4.5 4.5 0 0 0 .8-8.9A5.8 5.8 0 0 0 7 8.4 4.3 4.3 0 0 0 7 19z" fill="currentColor"/>',

    "cloud.rain.fill":
      '<path d="M6.8 15h10.4a4 4 0 0 0 .7-7.9A5.4 5.4 0 0 0 7.2 5.6 3.9 3.9 0 0 0 6.8 15z" fill="currentColor"/>' +
      '<path d="M8.5 18l-1 3M12.5 18l-1 3M16.5 18l-1 3" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "cloud.sun.fill":
      '<circle cx="15.8" cy="7.2" r="3" fill="currentColor" opacity="0.85"/><path d="M6.8 18.5h10.4a4 4 0 0 0 .7-7.9A5.3 5.3 0 0 0 7.2 9.1a3.9 3.9 0 0 0-.4 9.4z" fill="currentColor"/>',

    "thermometer":
      '<path d="M14 14.3V5a2 2 0 0 0-4 0v9.3a3.8 3.8 0 1 0 4 0z" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="12" cy="17.2" r="1.8" fill="currentColor"/>',

    "wind":
      '<path d="M3 9h11.5a2.5 2.5 0 1 0-2.5-2.5M3 13h15a2.5 2.5 0 1 1-2.5 2.5M3 17h7.5a2 2 0 1 1-2 2" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "drop.fill":
      '<path d="M12 2.8C12 2.8 5.5 10.1 5.5 14.5a6.5 6.5 0 0 0 13 0C18.5 10.1 12 2.8 12 2.8z" fill="currentColor"/>',

    "location.fill":
      '<path d="M20.5 3.5L3.5 10.8l7.4 2.3 2.3 7.4L20.5 3.5z" fill="currentColor"/>',

    "magnifyingglass":
      '<circle cx="10.5" cy="10.5" r="6.5" fill="none" stroke="currentColor" stroke-width="2.2"/><path d="M15.5 15.5L20.5 20.5" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/>',

    "link":
      '<path d="M10 14a4.5 4.5 0 0 1 0-6.4l2.2-2.2a4.5 4.5 0 1 1 6.4 6.4l-1.5 1.5M14 10a4.5 4.5 0 0 1 0 6.4l-2.2 2.2a4.5 4.5 0 1 1-6.4-6.4l1.5-1.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',

    "antenna.radiowaves.left.and.right":
      '<circle cx="12" cy="12" r="1.8" fill="currentColor"/><path d="M8.5 8.5a5 5 0 0 0 0 7M15.5 8.5a5 5 0 0 1 0 7M5.5 5.5a9.2 9.2 0 0 0 0 13M18.5 5.5a9.2 9.2 0 0 1 0 13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',
  };

  // Alias map for common variations
  const ALIASES = {
    "cpu.fill": "cpu",
    "shield": "shield.lefthalf.filled",
    "shield.slash": "shield.lefthalf.filled",
    "dice": "dice.fill",
    "book.fill": "books.vertical.fill",
    "book.closed.fill": "books.vertical.fill",
    "paperplane": "paperplane.fill",
    "exclamationmark.triangle": "exclamationmark.triangle.fill",
    "exclamationmark.circle.fill": "exclamationmark.triangle.fill",
    "checkmark": "checkmark.circle.fill",
    "checkmark.shield.fill": "shield.fill",
    "xmark": "xmark.circle.fill",
    "thermometer.medium": "thermometer",
    "thermometer.sun.fill": "thermometer",
    "sun.min.fill": "sun.max.fill",
    "moon.fill": "moon.stars.fill",
    "person.circle.fill": "person.fill",
    "desktopcomputer": "server.rack",
    "macmini.fill": "server.rack",
    "externaldrive": "internaldrive",
    "chart.xyaxis.line": "chart.line.uptrend.xyaxis",
    "arrow.triangle.2.circlepath": "arrow.clockwise",
    "gearshape": "gear",
  };

  function resolveSymbolSVG(name) {
    if (!name || typeof name !== "string") return null;
    const key = name.trim();
    if (ICONS[key]) return wrapSVG(ICONS[key]);
    if (ALIASES[key] && ICONS[ALIASES[key]]) return wrapSVG(ICONS[ALIASES[key]]);

    // Try stripping common suffixes (.fill, .circle, .square)
    const stripped = key.replace(/\.(fill|circle|square)/g, "");
    if (ICONS[stripped]) return wrapSVG(ICONS[stripped]);
    if (ICONS[stripped + ".fill"]) return wrapSVG(ICONS[stripped + ".fill"]);
    if (ALIASES[stripped] && ICONS[ALIASES[stripped]]) return wrapSVG(ICONS[ALIASES[stripped]]);

    // Prefix fallback
    const first = key.split(".")[0];
    for (const k of Object.keys(ICONS)) {
      if (k === first || k.startsWith(first + ".")) {
        return wrapSVG(ICONS[k]);
      }
    }

    // Clean geometric fallback so layout never breaks
    return wrapSVG('<rect x="5" y="5" width="14" height="14" rx="3.5" fill="none" stroke="currentColor" stroke-width="2"/><circle cx="12" cy="12" r="2.2" fill="currentColor"/>');
  }

  function wrapSVG(inner) {
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="100%" height="100%" style="display:block;overflow:visible;">${inner}</svg>`;
  }

  global.ScriptedSFSymbols = { resolveSymbolSVG };
})(window);
