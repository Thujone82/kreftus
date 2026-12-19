# gf — Get Forecast (NWS Edition)

**Author:** Kreft&Cursor

## Description
`gf.ps1` is a PowerShell script that retrieves and displays detailed weather information for a specified location using the National Weather Service API. It can accept a US zip code or a "City, State" string as input.

The script first uses OpenStreetMap Nominatim to geocode the location, then fetches current weather, forecasts, alerts, and optional AirNow AQI from the National Weather Service and related APIs.

## Features
- **Flexible Location Input:** Accepts 5-digit zip codes, city/state names (e.g., "Portland, OR"), or "here" for automatic location detection.
- **Automatic Location Detection:** Use "here" to automatically detect your location based on your IP address with provider fallback (`ip-api.com` -> `ipwho.is` -> `ipapi.co`).
- **Interactive Prompt:** If no location is provided, the script displays a welcome screen and prompts for input.
- **Advanced Mode:** Enable with `-eadv` (optional Forecast backup JSON, or bare `-eadv` to create an empty profile and open config). Stores `%LOCALAPPDATA%\gf\gf.json` for favorites, colorized location-bar hotkeys (`L`, `Tab`/`Shift+Tab`, `1`–`0`, `Shift+1`–`0`), last-location restore, persisted defaults (Magic, Irradiance, wildfire, AQI, 24h, mode), and a shared **weatherCache** plus **sessions** map for multi-window API coordination. Edit anytime with `-config`. Disable with `-dadv`.
- **Shared weather cache (Advanced):** Per-location snapshots in `gf.json` (forecast/hourly/alerts, current conditions, AQI/wildfire when present). Freshness matches auto-refresh (**300s**). Favorite switches hydrate from cache in-process (restart only as hard fallback).
- **Multi-session API leadership (Advanced):** Each GF window signs in with a session UID and heartbeat (~15s; stale after ~45s or dead PID). For a given cache key, only the **longest-running session currently viewing that location** calls NWS/AirNow/wildfire; others read `weatherCache`. Tabbing the leader away rewrites `activeCacheKey` so the next-oldest remaining viewer becomes leader on the next heartbeat/re-elect (leadership is never sticky).
- **Comprehensive Weather Data:** Displays a wide range of information, including:
  - Current temperature and conditions.
  - Wind chill and heat index calculations (NWS formulas), or estimated outdoor WBGT with `-wbgt` (aligned with the forecast web app).
  - Temperature trend indicators (↗️ rising, ↘️ falling, → steady) when observation data supports them.
  - Detailed daily and tomorrow forecasts.
  - Wind speed and direction.
  - **Sun tracker:** Single-line 12-segment day/night progress meter calculated astronomically (daytime: sunrise → sunset in gold; nighttime: sunset → next sunrise in blue; polar day/night fallback: sunrise / sunset dates). With `-m` / Magic Hours enabled, text tints gold during active Golden Hour and blue during active Blue Hour.
  - **Precipitation (Current Conditions):** 12-hour segmented outlook using the same cell style and Rain-page color bands (`0%` unfilled cell, `1–10%` White, `11–33%` Cyan, `34–44%` Green, `45–80%` Yellow, `81–100%` Red) with trailing peak percentage (without the word `chance`); omitted when peak is `0%`.
  - Solar irradiance (clear-sky GHI in W/m² at current time plus peak at solar noon with time), displayed in white when available (full and terse views).
  - Live 1-minute interactive redraws keep `Sun:`, `Precipitation:`, `Irradiance:`, and Magic Hours updated against live wall-clock time.
  - Optional Magic Hours lines (`-m` / `-Magic`) in Current Conditions immediately before `Updated:`:
    - `Golden Hour:` / `Next Golden Hour:`
    - `Blue Hour:` / `Next Blue Hour:`
    - Active windows display `Active Until HH:mm`; inactive windows display `HH:mm-HH:mm`.
    - With Advanced **Nerd Font glyphs** on: sun prefix is yellow on Golden lines and blue on Blue lines.
  - Moon phase information with emoji (or a 28-step Nerd Font moon cycle when setting **2** is on) and next full moon date.
  - **All times displayed in location's timezone:** Hourly forecasts, sunrise, sunset, and update times are shown in the destination location's local timezone, not your system's timezone.
  - Weather alerts and warnings.
  - **Wild Fire Info** (NIFC WFIGS + IRWIN): when wildfires are within the search radius (default **50 mi**), lists size, discovered time, estimated cost to date, containment, behavior, distance/direction (same mi + cardinal notation as NOAA tide stations), and InciWeb / state map links. Stats segments (`Size` · `Discovered` · …) start on a new line when they would otherwise wrap mid-section. Terse / Current Conditions one-liner for the largest nearby fire: `Fire:` label, acres, ✅ when 100% contained (else `%`), rounded miles + cardinal, `(N)` when multiple; behavior only in the full section. Use **`-wf` / `-wildfire N`** to set radius in miles; **`-wf 0`** disables wildfire API and UI for that run. Use **`-nosmallfire` / `-nsf`** to hide fires **≤ 1 acre** or with **no reported acres** (InciWeb probes skipped for those). See **Smart Color-Coding** below for wildfire color rules.
  - AQI line (AirNow) after Wind when configured: requires your own **AirNow API key** in the persisted Windows **User** environment variable **`AirNowAPI`** (not stored in the script). Use **`.\gf.ps1 -aqi`** to set or validate the key (see [Parameters](#parameters)). When the variable is unset, AQI is omitted.
  - Rain likelihood forecast with visual sparklines.
  - Wind outlook forecast with direction glyphs.
- **Smart Color-Coding:** Important metrics are color-coded for quick assessment:
  - **Temperature:** Turns blue if below 33°F and red if above 89°F.
  - **Wind Chill:** Displayed in blue when temperature <= 50°F and difference > 1°F.
  - **Heat Index / WBGT:** Heat index in alert color when temp ≥ 80°F and difference > 1°F; with `-wbgt`, estimated outdoor WBGT bracket uses the same temperature color bands as dry-bulb (including warm band from 75°F).
  - **Wind (current conditions):** Wind speed and direction glyph colored by intensity — White (≤5 mph), Yellow (6–9), Red (10–14), Magenta (15+). Gust parenthetical uses the same bands from the gust mph value (independent of sustained wind color).
  - **Alert header:** When active alerts apply, the current-conditions title is prefixed with ⚠️ (and 🌡 for heat-related alerts), matching the forecast web app.
  - **Hour Labels:** Hour labels in the hourly forecast (e.g., "08:00", "09:00") are colored yellow when the majority of that hour is during daytime, otherwise displayed in white. This helps quickly identify daytime vs nighttime hours at a glance.
  - **Precipitation (Current Conditions):** 12-hour segmented outlook using Rain-page color bands — unfilled dim cell (`0%`), White (`1–10%`), Cyan (`11–33%`), Green (`34–44%`), Yellow (`45–80%`), Red (`81–100%`); trailing peak percentage colored by the same scale (no `chance` text); omitted when peak is `0%`.
  - **Sun tracker:** Gold filled blocks during daytime (brighter lead block) and blue filled blocks at night (brighter lead block); text uses default color unless Magic Hours (`-m`) is enabled, in which case text turns gold during active Golden Hour and blue during active Blue Hour.
  - **Rain Likelihood:** Color-coded sparklines — White (0–10%), Cyan (11–33%), Green (34–44%), Yellow (45–80%), Red (81%+).
  - **Wind Outlook:** Color-coded directional glyphs — White (≤5 mph), Yellow (6–9), Red (10–14), Magenta (15+); peak wind hours highlighted with inverted colors.
  - **Humidity:** Color-coded based on comfort levels:
    - Cyan: Very dry (<30%)
    - White: Comfortable (30-60%)
    - Yellow: Getting humid (61-70%)
    - Red: Very humid (>70%)
  - **Dew Point:** Color-coded based on comfort levels:
    - Cyan: Very dry, crisp air (<40°F)
    - White: Comfortable, pleasant (40-54°F)
    - Yellow: Getting sticky/muggy (55-64°F)
    - Red: Oppressive, very uncomfortable (≥65°F)
  - **Pressure (Observations only):** Barometric pressure in inHg: Cyan (<29.50), White (29.50–30.20), Yellow (>30.20), Red (extreme: <29.0 or >30.5)
  - **Clouds (Observations only):** When data is available, "Clouds:" is shown on the same line as Conditions (white label, gray data). Codes: SKC (clear), FEW (few), SCT (scattered), BKN (broken), OVC (overcast), VV (vertical visibility). Omitted when not available
  - **Wildfire acres:** Default (<100 ac), Yellow (100–999), Red (1,000–99,999), Magenta (≥100,000) — applied to the acres value in terse and full Wild Fire Info displays
  - **Wildfire Fire: label (terse):** Red
  - **Wildfire fire name (full Wild Fire Info):** Yellow; distance and cardinal use the default color
  - **Wildfire Discovered (full Wild Fire Info):** `FireDiscoveryDateTime` as `Discovered: MM/dd HH:mm` in the default color; omitted when null
  - **Wildfire Cost (full Wild Fire Info):** `EstimatedFinalCost` and/or `EstimatedCostToDate` as compact `$346k` / `$2M` / `$1B` / `$3T`. When both and formats differ: `Cost: $final ($toDate)`; when they match or only one is set: a single value. Color by primary (final when present): Yellow (≥$1M), Red (≥$1B), Magenta (≥$1T), default below $1M; omitted when both null or `$0`
  - **Wildfire Cause (full Wild Fire Info):** prefer `FireCauseGeneral` when populated; if `FireCause` is `Undetermined`, show that instead
  - **Wildfire containment (full Wild Fire Info):** Yellow when Contained is 0%; Green when 100%; otherwise default (omitted when null)
  - **Wildfire behavior (full Wild Fire Info):** Magenta when Extreme; Red when Critical; Yellow when Active (case-insensitive); otherwise default
  - **AQI (Current conditions):**
    - `AQI:` label is always White.
    - `CategoryName` color uses highest category number from O3/PM2.5:
      - 1 Good = Green
      - 2 Moderate = Cyan
      - 3 Unhealthy for Sensitive Groups = Yellow
      - 4 Unhealthy = Yellow
      - 5 Very Unhealthy = Red
      - 6 Hazardous = Magenta
      - 7 Unavailable = suppress AQI line
    - `O3[...]` and `PM2.5[...]` are each colored from their own category numbers.
    - In terse mode, AQI is shown only when highest category is 2-6; otherwise suppressed.
- **Robust Error Handling:** Implements exponential backoff retry logic for service unavailability, automatically retrying up to 10 times with increasing delays (1s to 512s) before gracefully exiting with a clear error message.
- **Weather Alerts:** Automatically displays any active weather alerts (e.g., warnings, watches) for the location. Test/monitoring-only alerts are filtered out (v2.2).
- **NWS Resources:** Provides clickable links to official NWS resources:
  - **Forecast:** Direct link to weather.gov forecast map for the location
  - **Graph:** Direct link to NWS graphical forecast with detailed charts
  - **Radar:** Direct link to NWS radar imagery for the local radar station
- **NOAA Resources:** Conditionally displays NOAA tide station information when a station is found within 100 miles:
  - **NOAA Station:** Shows station name, clickable station ID link, distance in miles, and cardinal direction from weather location
  - **Tide Prediction:** Direct link to NOAA tide predictions for the station
  - **Datums:** Direct link to station datums information
  - **Water Levels:** Direct link to water level data (only if station supports it)
  - **API-Based Discovery:** Uses official NOAA CO-OPS Metadata API to search all available stations dynamically
  - **Tide Predictions Display:** Shows "Tides: Last[↑/↓]: {Height}ft@{Time} Next[↑/↓]: {Height}ft@{Time}" with last and next high/low tide predictions
  - **Adjacent Day Fetching:** Automatically fetches tomorrow's predictions if no "next" tide found for today, and yesterday's predictions if no "last" tide found for today, ensuring complete tide information is always available
- **Enhanced Daily Mode:** Comprehensive 7-day forecast with detailed information:
  - Sunrise, sunset, and day length for each day (calculated astronomically)
  - Wind speed and direction with color-coded intensity (same bands as wind outlook)
  - Windchill, heat index, or estimated WBGT (with `-wbgt`) when applicable
  - Precipitation probability with "Precip" label for clarity
  - Word-wrapped detailed forecasts for both day and night periods
  - Smart day/night period detection for single-period days
  - Consistent gray color for all detailed forecast text
- **Interactive control bar:** On-screen hotkey hints (toggle with **B** or start hidden with `-b`). Use `-x` for one-shot output without the control bar loop.
- **CLI tolerance:** Unrecognized switches (e.g. accidental `-c`) produce a yellow warning and the script continues (v2.2).
- **Moon Phase Information:** Displays current moon phase with emoji (or Nerd Font 28-step glyphs when Advanced setting **2** is on) and next full moon date:
  - Shows 8 named moon phases: New Moon, Waxing Crescent, First Quarter, Waxing Gibbous, Full Moon, Waning Gibbous, Last Quarter, Waning Crescent
  - Uses astronomical calculation based on known new moon reference (January 6, 2000)
  - Default display uses emoji for each phase: 🌑🌒🌓🌔🌕🌖🌗🌘; NF mode uses weather-moon PUA cycle
  - Shows "Next Full Moon: MM/DD/YYYY" only when not currently a full moon
  - Appears in gray color after sunset information
- **Interactive mode:** When run interactively, keyboard shortcuts switch display modes:
  - **H** — Hourly forecast (12-hour page; **↑**/**↓** scroll through up to 48 hours)
  - **D** — 7-day forecast only
  - **T** — Terse mode (current conditions + today's forecast)
  - **Shift+T** — TerseAlert mode (alternate with full alerts every 20s when alerts are active; not on the control bar)
  - **A** — Alerts-only view; in TerseAlert mode, toggle between terse and alerts and reset the 20s timer (not on the control bar)
  - **Tab** — Advanced: next favorite (wraps; highlight updates immediately, load after 800ms settle; not on the control bar)
  - **Shift+Tab** — Advanced: previous favorite (wraps; same 800ms settle before load; not on the control bar)
  - **R** — Rain forecast mode (sparklines)
  - **W** — Wind forecast mode (direction glyphs)
  - **O** — History mode (`histOry` on the control bar; historical weather data)
  - **G** — Refresh weather data (auto-refreshes every 5 minutes). Within 5 minutes of the last full fetch, **G** updates only the latest station observation; otherwise it refetches forecast and hourly data too.
  - **U** — Toggle automatic updates on/off
  - **B** — Toggle control bar on/off
  - **L** — Advanced: toggle location bar (favorites) on/off
  - **1**–**0** / **Shift+1**–**Shift+0** — Advanced: load favorite slots 1–10 / 11–20
  - **F** — Return to full display
  - **Enter** or **Esc** — Exit the script (**Ctrl+C** also exits)

## Requirements
- PowerShell
- An active internet connection.
- **NWS / geocoding:** No API key required for weather (National Weather Service and OpenStreetMap Nominatim).
- **AQI (optional):** If you want the AirNow AQI line, set the **User** environment variable **`AirNowAPI`** to your key from https://docs.airnowapi.org/account/request/ or run **`.\gf.ps1 -aqi`**.

## How to Run
1. Open a PowerShell terminal.
2. Navigate to the directory where `gf.ps1` is located.
3. Run the script using one of the formats below.

> **Note:** To run PowerShell scripts, you may need to adjust your execution policy (e.g. `Set-ExecutionPolicy Bypass` from an administrator PowerShell prompt).

## Configuration
The script uses a user agent string "GetForecast/1.0 (081625PDX)" for API requests. This is hardcoded in the script and does not require a configuration file.

### Essential Configuration Tips
To ensure proper emoji and Nerd Font glyph display, use UTF-8 encoding and a terminal font that includes the symbols you need.

#### 1. Use a Unicode-Compliant Font
The default console font may not contain emoji or Nerd Font Private Use Area (PUA) glyphs. Prefer a terminal face with broad Unicode coverage.

**Cascadia Code NF / Cascadia Mono NF:** Required for Advanced **Nerd Font glyphs** (config setting **2**). These Microsoft fonts are patched with Nerd Font weather icons, Font Awesome / Octicons symbols, and Powerline separators. Install the font **and** set it as the Windows Terminal / host **Font face**, or PUA glyphs may show as tofu. Setting **2** is **off** by default; enabling it warns if no Cascadia/Caskaydia NF family is detected on the system.

**Cascadia Code PL / Cascadia Mono PL:** Powerline-only variants — fine for general Unicode and location-bar wedges, but lack the full weather icon set used when setting **2** is on.

**Other Nerd Fonts:** CaskaydiaCove / CaskaydiaMono Nerd Font (upstream rename) are also detected for the enable warning.

To change the font in Windows Terminal:

1. Open Windows Terminal settings (Ctrl+,).
2. Select the PowerShell profile on the left.
3. Go to the Appearance section.
4. In the Font face dropdown, select **Cascadia Code NF** (or Cascadia Mono NF) for full Nerd Font glyph support, or Cascadia Code PL for Powerline-only.

#### Nerd Font glyphs mode (Advanced setting 2)

Opt-in via **`.\gf.ps1 -config`** → setting **2** (`settings.useNerdFontGlyphs` in `%LOCALAPPDATA%\gf\gf.json`). When **on**, all of the following switch together (emoji / ASCII fallbacks when **off**):

| Area | NF behavior |
|------|-------------|
| **Conditions / icons** | Weather icons (clear, clouds, rain, snow, fog, smoke, wind, thunder, etc.) |
| **Moon** | 28-step weather-moon cycle (`E38D`–`E3A8`) instead of 8 emoji phases |
| **Alerts / wildfire / precip / trends** | Warning, heat, flame, checkmark, precip drop, temp thermometer, trend arrows |
| **Wind compass** | `weather-wind_*` direction glyphs (`E354`–`E35B`) |
| **Line prefixes** | Magic Hours sun, Irradiance tachometer (``), Updated clock (``); `Sun:` endpoints use NF sun/moon glyphs (`sun.day` / `sun.night`) |
| **Temperature units** | Compact `°F` / `°C` weather glyphs (`` / ``) in place of `°F` / `°C` text |
| **Section titles** | Selectable wrappers (setting **2** submenu): **Pill** `…`, **Fire** `█…█`, **Lean** `█…█`, **Digital** `█…█` (filled secondary background on the title), **Bars** `=== … ===`, **Simple** `──┤…├──`, or **Standard** `*** … ***`; title body in **primary**; titles are **bold** |
| **Location bar** | Powerline half-circle chips (`E0B6` / `E0B4`) when framing favorites |
| **`-config` UI** | Setting icons in **secondary** color; labels/values in Default Text; toggle on/off (`` / ``); 24h clock icon; chrome uses Default Colors (primary / secondary / text); NF/title-style saves are lock-merged into `gf.json` |
| **Display width** | BMP PUA code points counted as **1** cell for wrap/align |

**Title wrapper styles:** With setting **2**, choose **Off** or a style (**Pill** / **Fire** / **Lean** / **Digital** / **Bars** / **Simple** / **Standard**). Pill, Fire, Lean, and Digital paint the title text’s background to match the cap glyphs so the bar reads as a continuous pill; Fire, Lean, and Digital also insert solid `█` pads beside the text. Bars uses `=== Title ===`. Simple keeps the light box-drawing wrappers without a fill. Standard uses the classic `*** Title ***` framing (same as non-NF / non-Advanced titles). Stored as `settings.nerdFontTitleStyle` (`pill` \| `fire` \| `lean` \| `digital` \| `bars` \| `simple` \| `standard`; default `simple`).

**Magic Hours (NF):** the shared sun glyph is **Yellow** on Golden Hour lines and **Blue** on Blue Hour lines; labels and times keep the default text color.

**Default Colors (setting 1)** still drive weather titles and field text whether NF is on or off; `-config` banners, section headers, and setting lines use those same primary / secondary / text hex values as truecolor. Setting-line glyphs alone use secondary.

#### 2. Change console encoding to UTF-8

Emojis and NF glyphs require UTF-8 encoding. The script attempts to set this automatically; you can also add the following to your PowerShell profile:

```powershell
# Set console output encoding to UTF-8
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

# Set PowerShell output encoding for cmdlets
$OutputEncoding = [System.Text.Encoding]::UTF8
```

## Parameters

| Parameter | Alias | Description |
|-----------|-------|-------------|
| `Location` | — | US zip or `City, State`. Prompted if omitted. |
| `-Help` | — | Show detailed help and exit. |
| `-Verbose` | — | Debug output for API calls, AQI diagnostics, suppression reasons. |
| `-AqiSetup` | `-aqi` | AQI setup screen only; stores key in User env `AirNowAPI`. [Request a key](https://docs.airnowapi.org/account/request/) |
| `-Terse` | `-t` | Current conditions + today's forecast (+ alerts). |
| `-TerseAlert` | `-ta` | Like terse; when alerts are active, alternate with full alerts every 20s. With `-x`, print terse then alerts. |
| `-Alerts` | `-a` | Active weather alerts only (green empty message if none). |
| `-Hourly` | `-h` | 12-hour hourly forecast (scroll up to 48h in interactive mode). |
| `-Daily` | `-d` | Enhanced 7-day forecast with wind, indices, and wrapped text. |
| `-Rain` | `-r` | Rain likelihood sparklines (96 hours). |
| `-Wind` | `-w` | Wind outlook glyphs (96 hours). |
| `-Observations` | `-o` | Historical observations (7 days). |
| `-NoAutoUpdate` | `-u` | Start with auto-update disabled (5-minute default). |
| `-Magic` | `-m` | Golden/Blue hour lines before `Updated:`. In Advanced mode, toggles the imported Magic default. |
| `-Irradiance` | `-i` | Advanced mode: toggles the imported Irradiance default (normally always shown). |
| `-EnableAdvanced` | `-eadv` | Enable Advanced mode: import a Forecast backup JSON, or omit the file to create an empty `gf.json` and open the config modal. |
| `-DisableAdvanced` | `-dadv` | Confirm, delete Advanced profile, print confirmation, exit. |
| `-Load` | `-l` | Advanced: start on favorite slot N (1-based location-bar order) instead of last active. |
| `-Config` | — | Advanced only: open the GetForecast config modal (settings + favorites), then exit. |
| `-NoInteractive` | `-x` | Display once and exit (scripting). |
| `-NoBar` | `-b` | Start with the interactive control bar hidden. |
| `-UseWbgt` | `-wbgt` | Use estimated outdoor WBGT instead of heat index (warm band from 75°F). |
| `-Wildfire` | `-wf` | Wildfire search radius in miles (default 50); `0` disables wildfire API/UI for the run. |
| `-NoSmallFire` | `-nosmallfire`, `-nsf` | Hide wildfires ≤1 acre or with no reported acres; skips InciWeb probes for those fires. |
| `-Noaa` | — | Override NOAA tide station ID (ignores 100-mile limit). |

### Advanced mode (Forecast import)

Import a Forecast web-app backup to unlock favorites, colors, and persisted defaults:

```powershell
.\gf.ps1 -eadv "$env:USERPROFILE\Downloads\forecast-settings.json"
.\gf.ps1 -eadv        # create empty Advanced profile and open config (no Forecast export needed)
.\gf.ps1              # restores last active favorite when no location arg
.\gf.ps1 -l 2         # load favorite slot 2
.\gf.ps1 -config      # Advanced: edit settings + favorites, then exit
.\gf.ps1 -dadv        # disable Advanced mode (confirm + delete gf.json)
```

**Profile path:** `%LOCALAPPDATA%\gf\gf.json`

**Imported settings (used):** Magic Hours, Irradiance, Wildfire enable/radius/filter-small, AQI enable + AirNow key (written to User env `AirNowAPI`), 24h times, locations drawer open/closed, current mode, per-location colors, Default Colors (primary/secondary/text), Nerd Font glyphs (`useNerdFontGlyphs`) + title style (`nerdFontTitleStyle`), last viewed location (seeds last-active favorite).

**Ignored from Forecast backup:** `forecastUpdateAll`, `forecastShowRadar`, `forecastAutoUpdate`.

**Favorites kept:** `key`, `name`, `location`, `customName`, `primaryColor`, `secondaryColor`.

**Runtime behavior:**
- Bare `-eadv` (no file) creates a default Advanced profile if missing, then opens the same config modal as `-config` so you can set options and add locations without a Forecast export. With a file, an import report lists colored favorite chips, settings, and waits for Enter before continuing.
- CLI flags still override Advanced defaults for that run. Mode-only launches (`gf -ta`, `gf -w`, `gf -r`, etc.) use the last active favorite instead of showing usage.
- If Magic default is on, `-m` disables Magic for the run; if Irradiance default is off, `-i` enables it.
- Location bar above the control bar: active favorite is fully highlighted (inverted primary/secondary); inactive favorites show a colored `▀` glyph with a default-colored label. Toggle with **L** (persisted; `Loc` appears on the control bar only in Advanced mode with at least one favorite).
- Control bar open/closed is persisted in Advanced mode (toggle with **B**; `-b` still forces hidden for that run).
- **Tab** / **Shift+Tab** move to the next / previous favorite (wraps). The location-bar highlight updates immediately; the favorite loads **in-process** after **800ms** with no further input (hydrates from `weatherCache` when fresh; leader refreshes if stale). Queued Tab bursts are drained into one update. After a load is accepted, queued keys are flushed and input is ignored until the new location finishes loading. Hotkeys only — not on the control bar. While pending, the location bar is shown even if **L** has it closed (including wrap-back to the starting favorite). If the bar was off when Tabbing started, it is hidden again as soon as settle fires. Weather titles keep the **currently loaded** favorite’s colors until settle commits (highlight can move without recoloring Lincoln content as BMK, etc.).
- **Shared cache / multi-window:** `gf.json` holds `weatherCache` (per favorite uid or `lat,lon`) and `sessions`. Multiple GF windows on the same location share one API owner — the longest-running viewer of that key. Followers hydrate from cache; **G** and auto-refresh only hit APIs on the leader. Leaving a location (Tab, other favorite, exit) drops you from that key’s candidate set so the next-oldest viewer takes over within one heartbeat (~15s). Dirty exits are pruned by heartbeat timeout (~45s) or dead PID. Deleting favorites prunes orphaned favorite cache keys. The **Updated:** line (and `[NWS: …]` observation age) tracks the shared cache fetch/observation stamps so every client shows the same age as it re-ages in place.
- Hotkeys `1`–`0` load slots 1–10; `Shift+1`–`Shift+0` load 11–20 (immediate load).
- Section titles (`Current Conditions`, `Today`, `Tonight`, Hourly, etc.) use the **loaded** favorite’s colors when per-location colors are enabled (not a Tab-preview highlight); otherwise **Default Colors** (setting **1**): wrappers in secondary, title body in primary. With Nerd Font glyphs on, wrappers follow `nerdFontTitleStyle` (**Pill** / **Fire** / **Lean** / **Digital** / **Bars** / **Simple** / **Standard**).
- **`-config`** (Advanced only) opens a GetForecast config modal, then exits: toggle/edit profile settings (setting **1** Default Colors for primary/secondary/text — also used for `-config` chrome; setting **2** Nerd Font glyphs + title wrapper style submenu, default off / Simple — see [Nerd Font glyphs mode](#nerd-font-glyphs-mode-advanced-setting-2); current mode includes `tersealert`; setting **14** updates/deletes the User env `AirNowAPI` key); reorder favorites (`U`/`D` + slot); edit a location (`L` + slot) for name, primary/secondary hex (with `▀` color sample), lat/lon, or delete (confirm); create a location (`N`) with name, colors when per-location colors are on, and coordinates. Location list rows show `▀` + name using that favorite’s colors when per-location colors are enabled (missing favorite colors fall back to Default Colors).
### Parameter details

- `Location` [string] (Positional: 0)
  - The location for which to retrieve weather. Can be a 5-digit US zip code or a "City, State" string.
  - If omitted, the script will prompt you for it.

- `-Help` [switch]
  - Displays a detailed help and usage message in the console.

- `-Verbose` [switch]
  - A built-in PowerShell parameter that displays debugging details for API calls and processing.
  - Includes AQI diagnostics:
    - AirNow request line (`GET:` with API key redacted)
    - Number of AQI rows returned
    - Parsed AQI summary (category, O3, PM2.5)
    - Suppression reasons (empty/null payload, unavailable category 7, terse-mode suppression)

- `-aqi` (alias) or `-AqiSetup` [switch]
  - Opens the **AQI Setup** screen only, then exits (no weather fetch).
  - Stores your key in the **User** environment variable **`AirNowAPI`** using `[Environment]::SetEnvironmentVariable(..., 'User')` so **new PowerShell sessions** keep the key (not session-only).
  - Validates the key with a test request to AirNow at fixed coordinates (Portland, OR area: 45.5202471, -122.674194). AirNow limits each key to **500 requests per hour**.
  - Request an AirNow key: https://docs.airnowapi.org/account/request/

- `-Config` [switch]
  - **Advanced mode only.** Opens the GetForecast config modal for `%LOCALAPPDATA%\gf\gf.json`, then exits (no weather fetch).
  - Toggle/edit imported settings (including Default Colors via setting **1**, Nerd Font glyphs via setting **2** — see [Nerd Font glyphs mode](#nerd-font-glyphs-mode-advanced-setting-2), and AirNow API key via setting **14**); reorder favorites; edit name/colors/coordinates or delete a location (with confirm); create a new location.
  - Without an Advanced profile, prints guidance to run `-eadv` first and exits with an error.

- `-Terse` or `-t` [switch]
  - Shows only current conditions and today's forecast (plus alerts if they exist).
  - Uses the same compact single-line `Sun:` tracker and 12-hour `Precipitation:` meter as full mode, and omits the Dew Point line for a tighter layout, while still showing irradiance when available.
  - Provides a streamlined, focused view for quick weather checks.

- `-TerseAlert` or `-ta` [switch]
  - Alternative terse mode: behaves like `-t` when there are no active alerts.
  - When alerts are active, interactive mode alternates every 20 seconds between the terse view and a full alerts list (`*** {location} Active Weather Alerts ***`). Press **A** to toggle immediately and reset the 20s timer.
  - With `-x`, prints terse output then the full alerts block in sequence (alerts only when present).

- `-Alerts` or `-a` [switch]
  - Shows only active weather alerts for the location (full detail formatting).
  - If none: `*** {location} No Active Weather Alerts ***` in green.
  - Enters interactive mode after display (use `-x` to exit immediately).

- `-Hourly` or `-h` [switch]
  - Shows only the 12-hour hourly forecast on first display.
  - In interactive mode, **↑** and **↓** scroll through up to 48 hours in 12-hour pages.
  - Enters interactive mode after display (use `-x` to exit immediately).
  - Perfect for planning activities throughout the day.

- `-Daily` or `-d` [switch]
  - Shows enhanced 7-day forecast with detailed wind information, windchill/heat index/WBGT (with `-wbgt`), and word-wrapped detailed forecasts.
  - Displays 3 lines per day: summary line with wind info, day detailed forecast, and night detailed forecast.
  - Includes color-coded wind speeds, precipitation percentages, and temperature indices.
  - Enters interactive mode after display (use -x to exit immediately).
  - Perfect for comprehensive weekly planning with detailed weather information.

- `-Rain` or `-r` [switch]
  - Shows rain likelihood forecast with sparklines for the next 96 hours (4 days).
  - Displays up to 5 days of hourly rain probability data in a visual sparkline format.
  - Uses color-coded sparklines: White (very low), Cyan (low), Green (light), Yellow (medium), Red (high) rain likelihood.
  - Enters interactive mode after display (use -x to exit immediately).
  - Perfect for quick rain planning and outdoor activity scheduling.

- `-Wind` or `-w` [switch]
  - Shows wind outlook forecast with direction glyphs for the next 96 hours (4 days).
  - Displays up to 5 days of hourly wind direction and speed data in a visual glyph format.
  - Uses color-coded directional glyphs: White (calm), Yellow (light), Red (moderate), Magenta (strong).
  - Peak wind hours are highlighted with inverted colors (black text on colored background) for easy identification.
  - Enters interactive mode after display (use -x to exit immediately).
  - Perfect for wind assessment and outdoor activity planning.

- `-Observations` or `-o` [switch]
  - Shows historical weather observations for the last 7 days.
  - Displays daily aggregates including high/low temperatures, average and maximum wind speeds, wind direction, barometric pressure (inHg) with color coding, humidity, total precipitation, general conditions, and cloud summary (Clouds:) on the same line as Conditions when the station provides cloud data (white label, gray data; omitted when not). Cloud codes: SKC, FEW, SCT, BKN, OVC, VV.
  - Includes moon phase information and windchill/heat index/WBGT (with `-wbgt`) when applicable.
  - Only shows days that have actual observation data available.
  - Enters interactive mode after display (use -x to exit immediately).
  - Perfect for reviewing recent weather patterns and historical conditions.

- `-NoAutoUpdate` or `-u` [switch]
  - Starts with automatic updates disabled.
  - Auto-updates are enabled by default (every 5 minutes).
  - Can be toggled on/off during interactive mode with the 'U' key.

- `-Magic` or `-m` [switch]
  - Enables Golden/Blue hour timing in Current Conditions.
  - Displays the lines immediately before `Updated:`.
  - Labels are `Golden Hour` / `Blue Hour` while active, otherwise `Next Golden Hour` / `Next Blue Hour`.
  - When enabled, the `Sun:` line text tints gold during active Golden Hour and blue during active Blue Hour.
  - With Advanced Nerd Font glyphs on, the sun prefix is yellow (Golden) / blue (Blue Hour).

- `-NoInteractive` or `-x` [switch]
  - Exits immediately after displaying weather data (no interactive mode or control bar).
  - Perfect for scripting and automation scenarios.
  - Can be combined with other display flags (e.g., `-h -x` for hourly view then exit).

- `-NoBar` or `-b` [switch]
  - Starts with the interactive control bar hidden.
  - Toggle visibility anytime in interactive mode with the **B** key.

- `-UseWbgt` or `-wbgt` [switch]
  - Uses estimated outdoor WBGT instead of heat index for the feels-like bracket when temp > 50°F.
  - Bracket color follows the same temperature bands as dry-bulb (Blue <33°F / default / alert >89°F), with web-app rules including a warm band from 75°F.
  - Applies in current conditions, hourly, daily, and observations displays.

- `-Wildfire` or `-wf` [integer]
  - Sets the wildfire search radius in statute miles for this run (default **50**).
  - **`0`** disables all wildfire API calls and UI for the run.
  - Example: `-wf 75` for a 75-mile radius; `-wf 0` to turn wildfire off.

- `-NoSmallFire`, `-nosmallfire`, or `-nsf` [switch]
  - Hides wildfires with a known size **≤ 1 acre**, and fires with **no reported acres** (Size —), from the terse `Fire:` line, **Wild Fire Info** section, and `(N)` multi-fire counts.
  - Filter runs in `Finalize-WildFireIncidentList` before InciWeb link validation, so small/unknown-size fires are not probed on the web when `-nsf` is set.
  - Example: `.\gf.ps1 "Reno, NV" -nsf -wf 70`

- `-Noaa` [string]
  - Overrides automatic NOAA station selection with a specific station ID.
  - When specified, uses the given station ID regardless of distance (ignores 100-mile limit).
  - Still calculates and displays distance from location to the specified station.
  - Useful for accessing specific tide stations or stations beyond the normal 100-mile radius.
  - Example: `-Noaa 9440083` for Vancouver, WA station.
  - **Tip — finding a station ID:** Open the [NOAA Tides & Currents map](https://tidesandcurrents.noaa.gov/map/), pan/zoom to your area, and click a station marker. The popup shows the numeric **Station ID** (e.g. `9440083`); use that value with `-Noaa`. You can also open the station’s detail page from the map — the ID appears in the page URL as `id=9440083`.

## Examples

### Example 1: Get weather by zip code
```powershell
.\gf.ps1 97219
```

### Example 2: Get weather using automatic location detection
```powershell
.\gf.ps1 here
```

### Example 3: Get terse weather by city and state
```powershell
.\gf.ps1 -t "Portland, OR"
```

### Example 4: Get terse weather using automatic location detection
```powershell
.\gf.ps1 here -t
```

### Example 4a: TerseAlert (alternate with full alerts when active)
```powershell
.\gf.ps1 -ta 97219
.\gf.ps1 -ta -x 97219
```

### Example 4b: Alerts only
```powershell
.\gf.ps1 -a "Portland, OR"
.\gf.ps1 -a -x 97219
```

### Example 5: Get hourly forecast only
```powershell
.\gf.ps1 -h "Portland, OR"
```

### Example 6: Get enhanced 7-day forecast (daily mode)
```powershell
.\gf.ps1 -d "Portland, OR"
```

### Example 7: Get hourly forecast and exit immediately (for scripting)
```powershell
.\gf.ps1 -h -x "Portland, OR"
```

### Example 8: Get terse forecast and exit immediately
```powershell
.\gf.ps1 -t -x 97219
```

### Example 9: Get rain likelihood forecast with sparklines
```powershell
.\gf.ps1 -r 97219
```

### Example 10: Get rain forecast for city and state
```powershell
.\gf.ps1 -rain "Portland, OR"
```

### Example 11: Get wind outlook forecast with direction glyphs
```powershell
.\gf.ps1 -w 97219
```

### Example 12: Get wind forecast for city and state
```powershell
.\gf.ps1 -wind "Portland, OR"
```

### Example 13: Get historical observations
```powershell
.\gf.ps1 -o 97219
```

### Example 14: Get observations for city and state
```powershell
.\gf.ps1 -observations "Portland, OR"
```

### Example 15: View help information
```powershell
.\gf.ps1 -Help
```

### Example 15a: AirNow API key setup (AQI optional)
```powershell
.\gf.ps1 -aqi
```

### Example 16: Start with control bar hidden
```powershell
.\gf.ps1 -b "Portland, OR"
```

### Example 17: Use specific NOAA station by ID
```powershell
.\gf.ps1 "Vancouver, WA" -Noaa 9440083
```

> **Tip:** Locate station IDs on the [NOAA Tides & Currents map](https://tidesandcurrents.noaa.gov/map/) — click a marker to see the ID in the popup, or in the station page URL (`id=…`).

### Example 18: Enable Magic Hours in Current Conditions
```powershell
.\gf.ps1 "Portland, OR" -m
```

### Example 19: Use WBGT instead of heat index
```powershell
.\gf.ps1 "Portland, OR" -wbgt
```

### Example 20: Hide small wildfires (≤1 acre)
```powershell
.\gf.ps1 "Reno, NV" -nsf
.\gf.ps1 here -nosmallfire -wf 70
```

## Full Display Mode

When no display-mode flag is set (`-t`, `-h`, `-d`, `-r`, `-w`, or `-o`), the script shows the **full report**:

- Current conditions (with optional Magic Hours, moon phase, irradiance, AQI)
- Today's and tomorrow's detailed forecast text
- 12-hour hourly forecast table
- 7-day forecast summary (compact; use **D** or `-d` for the enhanced daily view)
- Active weather alerts (with details)
- Location metadata (timezone, coordinates, elevation, radar station)
- Clickable NWS forecast/graph/radar links and NOAA tide resources when available

Unless `-x` is passed, the script then enters interactive mode with the control bar so you can switch views with hotkeys.

## Observed current conditions

Current Conditions (temperature, wind, humidity, dew point, and conditions text) use the **nearest NWS observation station** when a fresh latest observation is available. Otherwise they fall back to the **hourly forecast grid** (`periods[0]`).

### Data source

- **Station observation:** `GET /stations/{stationId}/observations/latest`.
- **Fallback:** Hourly forecast when observation is missing, has no temperature, or is older than ~2 hours.
- **Hourly table:** Always forecast-based; it may differ from Current Conditions when station and grid disagree.

### Two-tier refresh

Forecast data is considered fresh for **5 minutes** after a full load.

| Situation | **G** / auto-refresh behavior |
|-----------|------------------------------|
| Forecast **fresh** (< 5 min) | Observation only (`Update-CurrentObservationOnly`) |
| Forecast **stale** (> 5 min) | Full refetch plus latest observation merge |

Light refresh does **not** reset the forecast fetch timestamp. Full refresh updates `$script:dataFetchTime`.

### Updated line

The **Updated:** row shows **when weather was last fully fetched**, plus station age when observation data is in use. With Advanced Nerd Font glyphs on, the line is prefixed with an Octicons clock (``).

```
Updated: just now [NWS: 24 minutes ago]
```

| Part | Meaning |
|------|---------|
| First value | Time since last **full** weather fetch (`fetchedAt` / `$script:dataFetchTime`). In Advanced multi-window mode this is the **shared cache** stamp so every client shows the same age. |
| `[NWS: …]` | Shown only when observation merge is active. Time since the station’s observation timestamp (UTC-safe). Never shown newer than the Updated fetch age. |

Without station data: `Updated: 2 minutes ago` (no NWS suffix).
### NWS observation delay

The `[NWS: …]` age is **how old the ground reading is**, not how long since you pressed **G**. gf already calls `observations/latest`, which is the newest report NWS has for the selected station. Refreshing again only helps if the station has transmitted a newer observation since your last fetch.

Most NWS current conditions come from **ASOS/METAR** sensors at airports and similar sites. Those networks are not continuous:

| Factor | Typical behavior |
|--------|------------------|
| **Routine reports** | About **once per hour** (often near :53–:56 local) |
| **Between-hour updates** | **SPECI** (special) observations only when weather changes enough to trigger one (large temp/wind/visibility shifts) |
| **Smaller AWOS sites** | Sometimes every ~20 minutes, still not real-time |

So seeing **15–30+ minutes** on the NWS suffix is normal for much of the day, especially mid-hour when the last routine report is aging. That reflects sensor reporting cadence, not a delay in gf or the weather.gov API.

gf picks the **nearest** observation station from NWS (`observationStations` list, first entry) and caches that ID for 24 hours. It does not scan multiple nearby stations for whichever reported most recently. The hourly forecast grid is a separate, model-based source and is not a fresher ground thermometer reading.

### Temperature trend

The trend arrow (↗️ ↘️ →) compares current temp to the **time-aligned next hourly period**. When observation temp diverges from the grid current hour by **≥ 2°F**, the arrow uses the **grid hour-to-hour** direction instead of obs vs next hour. Small changes fall back to the hourly period’s `temperatureTrend` when available.

### Station ID cache

Nearest `stationId` is cached per location for **24 hours** in `%LOCALAPPDATA%\gf\station-cache.json`. Observations mode reuses the cached station when available.

## Observations Mode

The observations mode (`-o` or `-observations`) provides historical weather data from the National Weather Service observation stations API. This mode displays daily aggregates of weather conditions for the last 7 days, showing only days that have actual observation data available.

### Observations Mode Features:

- **Historical Data:** Shows weather observations from the last 7 days
- **Sunrise/Sunset/Day Length:** Displays sunrise time, sunset time, and day length for each observation day (calculated astronomically)
- **Daily Aggregates:** Displays high/low temperatures, average and maximum wind speeds, wind direction, barometric pressure (inHg) after wind with color coding, humidity, total precipitation, general conditions, and cloud summary (Clouds:) on the same line as Conditions when available (white label, gray data; omitted when not). Cloud codes: SKC, FEW, SCT, BKN, OVC, VV
- **Moon Phase Information:** Includes moon phase emoji and information for each day
- **Windchill/Heat Index/WBGT:** Calculates windchill (≤50°F), heat index (≥80°F), or estimated WBGT (with `-wbgt`) when applicable
- **Data Filtering:** Only displays days that have actual observation data (skips days with no data)
- **Color Coding:** Uses the same color coding rules as other modes (temperature, wind speed, etc.)
- **Interactive Mode:** Enters interactive mode after display (use -x to exit immediately)
- **Pagination Support:** Automatically fetches all pages of observation data when preloading in full mode
- **Precipitation Accuracy:** Precipitation values correctly converted from millimeters to inches for accurate display

### Observations Mode Usage:

```powershell
# Basic observations display
.\gf.ps1 -o 97219

# Observations for city/state
.\gf.ps1 -observations "Portland, OR"

# Observations with verbose output
.\gf.ps1 -o 97219 -Verbose
```

### Observations Mode Display Format:

Each day shows:
- **Day Name and Date:** Day of week and date (e.g., "Thursday (11/06)")
- **High/Low Temperatures:** Maximum and minimum temperatures for the day
- **Wind Information:** Maximum wind speed (and average if different), with cardinal direction
- **Precipitation:** Total precipitation for the day in inches (if any), accurately converted from millimeters
- **Humidity:** Average relative humidity percentage
- **Conditions:** Most common weather condition description for the day
- **Clouds:** Cloud summary on the same line as Conditions when the station provides cloud data (e.g. "Conditions: Cloudy Clouds: BKN 2,400 ft, OVC 3,900 ft"); omitted when not available. Codes: SKC (clear), FEW (few), SCT (scattered), BKN (broken), OVC (overcast), VV (vertical visibility)
- **Moon Phase:** Moon phase emoji and information

### Observations Mode Use Cases:

- **Weather Review:** Review recent weather patterns and conditions
- **Historical Analysis:** Analyze weather trends over the past week
- **Activity Planning:** Understand recent weather conditions for planning future activities
- **Data Verification:** Verify forecast accuracy by comparing to actual observations
- **Pattern Recognition:** Identify weather patterns and trends

## Interactive Mode

By default, after weather data is displayed, the script enters **interactive mode** when the console supports keyboard input (PowerShell, cmd, Windows Terminal, and similar). Use `-x` to skip this and exit immediately.

Interactive mode shows a control bar with hotkey hints (hide with **B** or start hidden with `-b`) and lets you switch views without restarting.

### How to Use Interactive Mode:

1. **Run the script** (with or without a location; omit `-x` unless scripting)
2. **Wait for the weather data to load** and display
3. **Use keyboard shortcuts** to switch between views:
   - **H** — Hourly forecast (12-hour page; **↑**/**↓** scroll up to 48 hours)
   - **D** — Enhanced 7-day forecast
   - **T** — Terse mode (current + today)
   - **Shift+T** — TerseAlert mode (alternate with full alerts; not on the control bar)
   - **A** — Alerts-only view; in TerseAlert mode, toggle terse/alerts and reset the 20s timer (not on the control bar)
   - **Tab** / **Shift+Tab** — Advanced: next/previous favorite (800ms settle; not on the control bar)
   - **R** — Rain forecast (sparklines)
   - **W** — Wind forecast (glyphs)
   - **O** — History (`histOry`)
   - **G** — Refresh weather data
   - **U** — Toggle automatic updates
   - **B** — Toggle control bar on/off
   - **F** — Full display
   - **Enter**, **Esc**, or **Ctrl+C** — Exit the script

### Interactive Mode Benefits:

- **Quick View Switching:** No need to restart the script to see different data
- **Efficient Planning:** Switch between hourly and daily views for different planning needs
- **Focused Information:** Get exactly the weather data you need without scrolling through everything
- **Auto-Refresh:** Weather data automatically refreshes every 5 minutes to keep information current
- **Manual Refresh:** Press **G** to manually refresh data at any time (observation-only when forecast is still fresh)
- **Observed current conditions:** See [Observed current conditions](#observed-current-conditions).
- **Hourly Scrolling:** In hourly view, **↑**/**↓** move through 12-hour pages covering up to 48 hours

### When Interactive Mode Is Skipped:

- Pass `-x` or `-NoInteractive` for one-shot/scripting use
- Console key input is unavailable (redirected stdin, unsupported host) — the script exits after the initial display

**Note:** Rain (`-r`), wind (`-w`), and hourly (`-h`) modes also enter interactive mode unless `-x` is set.

## Rain Forecast Mode

The rain forecast mode (`-r` or `-rain`) provides a unique visual representation of rain likelihood over the next 96 hours using sparklines. This mode is perfect for planning outdoor activities and understanding precipitation patterns.

### Rain Forecast Features:

- **96-Hour Coverage:** Shows rain probability for the next 4 days (96 hours)
- **Visual Sparklines:** Each character represents one hour of rain likelihood
- **Color-Coded Intensity:**
  - **White** ( ): No rain likelihood (0%)
  - **White** (▁): Very low rain likelihood (1-10%)
  - **Cyan** (▂): Low rain likelihood (11-33%)
  - **Green** (▃): Light rain likelihood (34–44%)
  - **Yellow** (▄▅): Medium rain likelihood (45–80%)
  - **Red** (▇): High rain likelihood (81%+)
- **Day-by-Day Display:** Up to 5 days shown with abbreviated day names
- **Hourly Precision:** Each sparkline character represents one hour (00:00 to 23:00)
- **Interactive Mode:** Enters interactive mode after display (use `-x` to exit immediately)

### Rain Forecast Usage:

```powershell
# Basic rain forecast
.\gf.ps1 -r 97219

# Rain forecast for city/state
.\gf.ps1 -rain "Portland, OR"

# Rain forecast with verbose output
.\gf.ps1 -r 97219 -Verbose
```

### Reading the Rain Forecast:

- **Day Labels:** White text showing abbreviated day names (Mon, Tue, Wed, etc.)
- **Sparkline Characters:** Visual representation of rain likelihood for each hour
- **Color Coding:** Instantly identify high-risk periods for rain
- **Time Alignment:** Each character represents one hour, aligned from 00:00 to 23:00
- **Missing Data:** Hours without forecast data show as blank spaces

This mode is particularly useful for:
- Planning outdoor events and activities
- Understanding precipitation timing
- Identifying dry periods for travel
- Quick visual assessment of rain patterns

## Wind Forecast Mode

The wind forecast mode (`-w` or `-wind`) provides a unique visual representation of wind patterns over the next 96 hours using directional glyphs. This mode is perfect for understanding wind patterns, planning outdoor activities, and assessing wind conditions.

### Wind Forecast Features:

- **96-Hour Coverage:** Shows wind direction and speed for the next 4 days (96 hours)
- **Visual Direction Glyphs:** Each character represents one hour of wind direction and speed
- **Color-Coded Intensity:**
  - **White**: Calm (≤5 mph)
  - **Yellow**: Light breeze (6–9 mph)
  - **Red**: Moderate wind (10–14 mph)
  - **Magenta**: Strong wind (15+ mph)
- **Day-by-Day Display:** Up to 5 days shown with abbreviated day names
- **Hourly Precision:** Each glyph represents one hour (00:00 to 23:00)
- **Peak Wind Highlighting:** Hours with the highest wind speed for each day are displayed with inverted colors (black text on colored background)
- **Interactive Mode:** Enters interactive mode after display (use `-x` to exit immediately)

### Wind Forecast Usage:

```powershell
# Basic wind forecast
.\gf.ps1 -w 97219

# Wind forecast for city/state
.\gf.ps1 -wind "Portland, OR"

# Wind forecast with verbose output
.\gf.ps1 -w 97219 -Verbose
```

### Reading the Wind Forecast:

- **Day Labels:** White text showing abbreviated day names (Mon, Tue, Wed, etc.)
- **Max Wind Speed:** Highest wind speed for each day with color coding
- **Direction Glyphs:** Visual representation of wind direction and intensity for each hour
- **Color Coding:** Instantly identify wind intensity levels
- **Peak Wind Highlighting:** Hours with the highest wind speed for each day are highlighted with inverted colors
- **Time Alignment:** Each glyph represents one hour, aligned from 00:00 to 23:00
- **Missing Data:** Hours without forecast data show as blank spaces

This mode is particularly useful for:
- Planning outdoor activities and wind-dependent sports
- Understanding wind patterns and direction changes
- Identifying calm periods for outdoor events
- Quick visual assessment of wind conditions
- Planning wind-dependent activities (sailing, flying, etc.)

## Loading Messages

The script provides dynamic loading messages that update during the data fetching process:

- **Geocoding:** Displays "Geocoding ($Location)..." when geocoding starts
- **Forecast Loading:** Updates to "Loading $location Forecast..." when fetching forecast data
- **Hourly Loading:** Updates to "Loading $location Hourly..." when fetching hourly data
- **Screen Clearing:** All loading messages are cleared before displaying weather data for a clean presentation

These messages provide clear feedback about the script's progress and help users understand what data is being loaded.

## Changelog

- **v2.8** — Single-line `Sun:` day/night progress tracker (12-segment gold/blue meter, UTC-wrap-safe local-minutes calculation, polar fallback, active Golden/Blue Hour text tinting when `-m` is enabled); **Precipitation 2.0** 12-hour segmented outlook using Rain-page colors + trailing peak % (no `chance` text, omitted at `0%`); live wall-clock updates for `Sun:`, `Precipitation:`, `Irradiance:`, and Magic Hours on 1-minute interactive redraws; in-process `HttpClient` concurrency replacing `Start-Job` remoting (fixes `0xc00000fd` stack overflow in long-running sessions); station-scoped observation cache isolation across favorites.
- **v2.7** — NF title styles finalized (**Bars** / **Standard** with the full Pill→Standard list); bold section titles; `-config` setting glyphs use secondary color; locked profile saves for title-style/settings (fixes clobber / “Advanced profile missing”); Advanced boot status `Loading GF Advanced...`; Tab preview keeps weather titles on the loaded favorite’s colors until settle commits.
- **v2.6** — Advanced **Nerd Font glyphs** (config setting **2**, off by default): Cascadia Code NF weather/status icons, 28-step moon, compact °F/°C, line prefixes, selectable title wrappers (**Pill** / **Fire** / **Lean** / **Digital** / **Bars** / **Simple** / **Standard**), Powerline location chips, `-config` NF polish wired to Default Colors; enable warns if no Cascadia/Caskaydia NF family is detected.
- **v2.5** — **`-nosmallfire` / `-nsf`:** hide wildfires ≤1 acre and fires with no reported acres from display/counts; InciWeb probes skipped for filtered fires.
- **v2.4** — Wild Fire Info from NIFC WFIGS (50 mi default): full section after alerts with size/containment/behavior and InciWeb links; terse one-liner for the largest fire (`[1/X]` when multiple). Override radius with `-wf`/`-wildfire N` miles; `-wf 0` disables.
- **v2.3** — TerseAlert mode (`-ta` / `-tersealert`): alternate terse and full alerts every 20s when alerts are active; with `-x`, print terse then alerts. Alerts-only mode (`-a` / `-alerts`) with green empty state. Interactive hotkeys **A** (alerts-only, or TerseAlert pane toggle) and **Shift+T** (TerseAlert), not shown on the control bar.
- **v2.2** — Soft-warn on unrecognized CLI options (e.g. accidental `-c`) and continue; suppress NWS test/monitoring-only alerts; current-conditions header shows ⚠️/🌡 when alerts are active (matches forecast web); fix alert section when API returns a single GeoJSON feature.
- **v2.1** — Moon phase, rain/wind sparklines, observations mode, auto-refresh, solar irradiance, and related enhancements (see GEMINI.md).

## Notes
- The National Weather Service API is free and requires no API key.
- The API is limited to locations within the United States.
- Precipitation values are automatically converted from millimeters (NWS API standard) to inches for display.
- This script uses OpenStreetMap Nominatim for geocoding (US locations).
- This script uses the National Weather Service API endpoints:
  - `/points/{lat},{lon}` - Get metadata for a location
  - `/gridpoints/{office}/{gridX},{gridY}/forecast` - Get forecast data
  - `/gridpoints/{office}/{gridX},{gridY}/forecast/hourly` - Get hourly forecast
  - `/alerts/active` - Get active weather alerts
  - `/points/{lat},{lon}/stations` - Get observation stations for a location
  - `/stations/{stationId}/observations` - Get historical observations from a station
  - `/stations/{stationId}/observations/latest` - Get latest observation for current conditions merge
- This script also uses the AirNow API endpoint for AQI:
  - `https://www.airnowapi.org/aq/observation/current/ziplatLong?format=application/json&latitude={lat}&longitude={lon}&api_key={key}`
  - Rate limit: **500 requests per hour** per key.
- **NIFC WFIGS (Wild Fire Info):** `WFIGS_Incident_Locations_Current` FeatureServer query by point + 50 statute miles; soft-fail when unreachable. Full section shows Size, Discovered (`FireDiscoveryDateTime`), Cost (`EstimatedFinalCost` / `EstimatedCostToDate` as `$final ($toDate)` when both), containment, and behavior. InciWeb incident URLs try the NIFC name slug and a `-fire` variant (e.g. `HIGH LAVA` → `…/wagpf-high-lava-fire`), then confirm via InciWeb Views AJAX content (HEAD is unreliable because blank shells also return HTTP 200). Negative slug probes (no page yet) are re-checked after **60 minutes** so a later InciWeb publish can appear; successful probes stay cached for the session. State map links always offered.

## Features Added/Enhanced
- **Sun tracker / Sunrise-Sunset Times:** Calculated using NOAA astronomical algorithms based on location coordinates and time zone. Current Conditions shows a single-line `Sun:` 12-segment progress meter (daytime gold sunrise → sunset; nighttime blue sunset → next sunrise; polar night/day fallback shows `MM/dd HH:mm` dates). All displayed times (hourly forecasts, sunrise, sunset, update times) are shown in the destination location's local timezone, not your system's timezone.
- **Precipitation 2.0:** Current Conditions projects the next 12 hours of precipitation probability into 12 color-coded square cells matching the Rain Outlook bands (`0%` unfilled dim cell, `1–10%` White, `11–33%` Cyan, `34–44%` Green, `45–80%` Yellow, `81–100%` Red), followed by the peak percentage (without `chance`). Omitted when peak is `0%`.
- **Solar Irradiance:** Clear-sky global horizontal irradiance (GHI) in W/m² at the current wall-clock time plus peak at location solar noon with time, displayed as "Irradiance: XW/m² [YW/m² @ HH:mm]" in default color when available (including terse mode). Estimate only (NWS does not provide irradiance). With Nerd Font glyphs on, the line is prefixed with a tachometer glyph (``).
- **Temperature Trend:** Rising/falling/steady icons on the current temperature line when supported by observation data.
- **Observed current conditions:** Current Conditions prefer the nearest NWS station’s latest observation when fresh; see [Observed current conditions](#observed-current-conditions).
- **Estimated WBGT:** Optional `-wbgt` feels-like bracket using Stull wet-bulb + simplified globe term (matches forecast web heuristic).
- **Alert Header Icons:** ⚠️ and 🌡 prefixes on the current-conditions title when relevant alerts are in effect (v2.2); NF mode substitutes matching PUA glyphs.
- **Nerd Font glyphs (Advanced):** Opt-in setting **2** — see [Nerd Font glyphs mode](#nerd-font-glyphs-mode-advanced-setting-2). Titles support selectable wrappers and bold text; Advanced boot shows `Loading GF Advanced...`.
- **Humidity Data:** Available in current conditions display

## API Information
- **NWS Base URL:** https://api.weather.gov/
- **Geocoding:** OpenStreetMap Nominatim (https://nominatim.openstreetmap.org/) — no API key required
- **User Agent:** GetForecast/1.0 (081625PDX)
- **Format:** GeoJSON
- **Rate Limits:** None specified, but please be respectful of the service
- **AirNow (optional AQI):** `https://www.airnowapi.org/aq/observation/current/ziplatLong` — requires your own API key in the **`AirNowAPI`** User environment variable; the script never embeds a key. Rate limit: 500 requests/hour per key.