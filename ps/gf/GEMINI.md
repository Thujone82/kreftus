# Gemini Project File

## Project: gf (Get Forecast) - NWS Edition

**Author:** Kreft&Cursor
**Date:** 2026-09-24
**Version:** 2.8

---

### Description

`gf` is a command-line weather utility for PowerShell that provides detailed, real-time weather information for any specified location within the United States. It leverages the National Weather Service API to fetch comprehensive weather data, including current conditions, daily forecasts, and active weather alerts.

The script is designed for ease of use, accepting flexible location inputs like US zip codes, "City, State" strings, or the special "here" keyword for automatic location detection. It uses free geocoding services to determine coordinates and then fetches weather data from the official National Weather Service API. The output is color-coded to highlight important metrics, making it easy to assess conditions at a glance.

### Key Functionality

- **No API Key Required:** Uses the free National Weather Service API which requires no registration or API key.
- **Flexible Location Input:** Can determine latitude and longitude from either a 5-digit US zip code, a "City, State" formatted string, or the "here" keyword for automatic location detection.
- **Automatic Location Detection:** Uses a fallback provider chain (`ip-api.com` -> `ipwho.is` -> `ipapi.co`) to detect the user's current location from public IP when "here" is specified.
- **Comprehensive Data Display:** Shows current temperature, conditions, wind chill and heat index calculations (using NWS formulas), or optional estimated outdoor **WBGT** with **`-wbgt` / `-UseWbgt`** (Stull wet-bulb + simplified globe; warm band from 75°F; bracket colors match dry-bulb Blue/default/alert — aligned with the forecast web app), detailed forecasts for today and tomorrow, wind information, **Precipitation 2.0** (12-hour segmented outlook using Rain-page color bands and trailing peak %, omitted at 0%), single-line **`Sun:` tracker** (12-segment day/night progress meter calculated astronomically, UTC-wrap-safe local-minutes math, polar fallback, gold/blue text tinting when Magic Hours is active), solar irradiance (clear-sky GHI in W/m², live wall-clock value displayed after `Sun:` in full and terse modes; NF mode prefixes with tachometer glyph), optional Magic Hours lines (`-m`/`-magic`) for Golden/Blue hour timing immediately before `Updated:` in Current Conditions (NF: yellow/blue sun prefixes), moon phase information with emoji or 28-step Nerd Font moon glyphs when Advanced setting **2** is on, rain likelihood forecasts with visual sparklines, and wind outlook forecasts with direction glyphs. **All times (hourly forecasts, sunrise, sunset, update times) are displayed in the destination location's local timezone, not your system's timezone.** Enhanced Daily Mode and Observations Mode display sunrise, sunset, and day length for each day. Section titles (Hourly, 7-Day Summary, Rain Outlook, Wind Outlook) use as many words from the city name as fit within 20 characters to prevent title wrapping and maintain consistent formatting (e.g., "Salt Lake City" fits fully, "Portland International Airport" becomes "Portland"). With Advanced Nerd Font glyphs on, titles use the selected wrapper style (Pill/Fire/Lean/Digital/Bars/Simple/Standard) instead of `***`.
- **Weather Alerts:** Automatically fetches and displays any active weather alerts (e.g., warnings, watches) from official sources. Test/monitoring-only alerts are filtered (matches forecast web). Current-conditions title may show `⚠️` / `🌡` when displayable alerts / heat alerts are active.
- **Color-Coded Metrics:** Key data points (temperature, wind speed) change color (blue for cold, red for hot) to indicate potentially hazardous conditions. Rain likelihood sparklines use color coding (white for very low, cyan for low, green for light, yellow for medium, red for high probability). Wind outlook glyphs use color coding (white for calm, yellow for light breeze, red for moderate wind, magenta for strong wind) with peak wind hours highlighted using inverted colors. **Hour Labels:** Hour labels in the hourly forecast (e.g., "08:00", "09:00") are colored yellow when the majority of that hour is during daytime (determined by checking if the hour midpoint falls between sunrise and sunset), otherwise displayed in white. This applies to both the hourly forecast in the main modal and the dedicated hourly modal. **Humidity:** Uses meteorological comfort thresholds based on relative humidity percentage. Low humidity (<30%) can cause dry skin, static electricity, and respiratory discomfort (cyan). Comfortable range (30-60%) is ideal for human comfort (white). Elevated humidity (61-70%) begins to feel muggy and can affect perceived temperature (yellow). High humidity (>70%) is oppressive, significantly increases heat index, and can be dangerous in hot weather (red). **Dew Point:** More reliable than humidity for assessing comfort as it's independent of temperature. Dew point represents the temperature at which air becomes saturated and condensation forms. Values below 40°F indicate very dry air (cyan), 40-54°F is comfortable (white), 55-64°F feels sticky and muggy (yellow), and 65°F+ is oppressive and can be dangerous when combined with high temperatures (red). Dew points above 70°F are rare but extremely uncomfortable. **Pressure (Observations):** Barometric pressure in inHg with color coding: low (<29.50 inHg) cyan, normal (29.50-30.20) white, high (30.20-30.50) yellow, extreme (<29.0 or >30.5) alert/magenta.
- **AQI Line (AirNow):** Current conditions include an `AQI:` line immediately after `Wind:` when AirNow data is available and displayable **and** the user has configured the persisted Windows **User** environment variable **`AirNowAPI`** (your own key from AirNow; never embedded in the script). Use **`gf.ps1 -aqi`** for setup/validation, or set `AirNowAPI` manually. Format: `AQI: {CategoryName} O3[{O3AQI}] PM2.5[{PM25AQI}]`. `AQI:` is white; `CategoryName` is colored by the highest AirNow category number from O3/PM2.5 (1=Green, 2=Yellow, 3=DarkYellow, 4=Red, 5=Magenta, 6=DarkRed). `O3[...]` and `PM2.5[...]` are independently colored by each pollutant's category number. The line is suppressed when the env var is unset, data is unavailable, response is empty, highest category is 7 (Unavailable), or in terse mode unless highest category is 2-6.
- **Wild Fire Info (NIFC WFIGS + IRWIN):** Soft-fail query for current wildfire incidents within the configured radius (default **50** statute miles). Both feeds are queried and merged so stalled WFIGS publication cannot freeze sizes/containment or hide new fires. Full report shows a **Wild Fire Info** section after alerts (size, discovered time, estimated cost as `final (to-date)` when both NIFC cost fields are set and differ, containment, behavior, cause preferring `FireCauseGeneral` unless `FireCause` is `Undetermined`, relative `mi` + cardinal like NOAA stations, InciWeb incident link after Views AJAX validation, plus state map). Stats segments (`Size` · `Discovered` · …) wrap to a new line when the next piece would wrap mid-section. Terse / Current Conditions one-liner for the largest fire: `Fire: NAME …ac ✅|…% …mi DIR (N)` — label shortened, 100% containment as ✅, no behavior (details in full section), distance rounded to whole miles, multi-fire count as `(N)`. Override with **`-wf` / `-wildfire N`**; **`-wf 0`** disables all wildfire API/UI for the run. **`-nosmallfire` / `-nsf`** hides incidents at or below **1 acre** from display and counts (unknown/null acres kept). **HTTP/ArcGIS 429 (quota):** shared cooldown; launch shows **`Waiting to load wildfire data...`**, waits Retry-After (default 60s), retries once; auto-refresh skips NIFC while cooling down and **never wipes** a prior good list on failure. See **Wildfire (NIFC) Technical Notes** below. **Colors:** acres Default (<100) / Yellow (100–999) / Red (1k–99,999) / Magenta (≥100k); full-section name Yellow; Discovered default; Cost Yellow (≥$1M) / Red (≥$1B) / Magenta (≥$1T) (omit when null/`$0`); Contained 0% Yellow / 100% Green (omit when null); Behavior Magenta if Extreme / Red if Critical / Yellow if Active; terse `Fire:` label Red.
- **Multiple Display Modes:**
  - **Full Mode (default):** Shows all available weather information
  - **Terse Mode (`-t`):** Shows only current conditions and today's forecast (plus alerts)
  - **TerseAlert Mode (`-ta` / `-tersealert`):** Like terse; when alerts are active, alternates every 20s with a full alerts list (**A** toggles immediately and resets the timer). With `-x`, prints terse then alerts in sequence.
  - **Alerts Mode (`-a` / `-alerts`):** Shows only active weather alerts (green empty message if none)
  - **Hourly Mode (`-h`):** Shows only the 12-hour hourly forecast
  - **7-Day Mode (`-7`):** Shows only the 7-day forecast summary
  - **Enhanced Daily Mode (`-d`):** Shows comprehensive 7-day forecast with sunrise/sunset/day length for each day, detailed wind information, windchill/heat index, and word-wrapped detailed forecasts
  - **Rain Forecast Mode (`-r` or `-rain`):** Shows rain likelihood forecast with visual sparklines for 96 hours
  - **Wind Forecast Mode (`-w` or `-wind`):** Shows wind outlook forecast with direction glyphs for 96 hours
  - **Observations Mode (`-o` or `-observations`):** Shows historical weather observations for the last 7 days with sunrise/sunset/day length for each day, daily aggregates, barometric pressure (inHg) with color coding, and cloud summary ("Clouds:") on the same line as Conditions when the station provides cloud data (label white, data gray; omitted when unavailable). Cloud codes: SKC (clear), FEW (few), SCT (scattered), BKN (broken), OVC (overcast), VV (vertical visibility; sky obscured)
  - **No-Interactive Mode (`-x`):** Exits immediately after displaying data (perfect for scripting). Absolute `Updated:` times include the destination timezone abbreviation (e.g. `10:09 MDT [NWS: 09:45 MDT]`), DST-aware.
- **Interactive Mode:** When run from non-terminal environments, provides keyboard shortcuts for dynamic view switching:
  - **[H]** - Switch to hourly forecast only
  - **[D]** - Switch to 7-day forecast only
  - **[T]** - Switch to terse mode
  - **[Shift+T]** - Switch to tersealert mode (not on control bar)
  - **[A]** - Alerts-only view; in tersealert mode, toggle terse/alerts (not on control bar)
  - **[Tab]** - Advanced: next favorite (wraps; loads after 800ms settle; not on control bar)
  - **[Shift+Tab]** - Advanced: previous favorite (wraps; same 800ms settle; not on control bar)
  - **[R]** - Switch to rain forecast mode (sparklines)
  - **[W]** - Switch to wind forecast mode (direction glyphs)
  - **[O]** - Switch to history mode (historical weather data)
  - **[F]** - Return to full display
  - **[L]** - Advanced mode: toggle location bar (shown when favorites are imported)
  - **[1]-[0] / [Shift+1]-[Shift+0]** - Advanced mode: load favorite slots 1-10 / 11-20
  - **[Enter]** or **[Esc]** - Exit the script
  - **Ctrl+C** will also exit the script
- **Advanced Mode (Forecast import):** `-enableadvanced`/`-eadv [file]` enables Advanced mode into `%LOCALAPPDATA%\gf\gf.json` (`schemaVersion` 2). With a Forecast backup file, imports favorites + defaults and shows a colored import report. With no file, creates an empty profile (if needed) and opens the config modal so settings/locations can be built manually. `-disableadvanced`/`-dadv` confirms and removes it. `-load`/`-l N` starts on favorite slot N. `-config` opens a settings/favorites config modal (Advanced only) and exits without binding the last location or running weather fetch/geocode. Create/Edit Latitude accepts a `lat, lon` pair (e.g. `39.107, -77.190`) and skips the Longitude prompt when both are present. Setting **1** edits **Default Colors** (Primary `#00ff00`, Secondary `#00ced1`, Text `#00ced1` — Forecast accent defaults; hex pickers; titles use primary/secondary as truecolor, weather field text uses Text; `-config` chrome uses the same primary/secondary/text; per-location favorite colors still override when enabled). Setting **2** opens **Nerd Font glyphs** + title wrapper style (Off / Pill / Fire / Lean / Digital / Bars / Simple / Standard; default **off** / Simple; see **Nerd Font Glyphs Mode** below). Setting **14** edits the AirNow API key. Defaults cover Magic Hours, Irradiance (`-i` toggles), wildfire radius/filter, AQI (AirNow key → User env `AirNowAPI`), 24h clock, location-bar visibility, current mode, and per-location colors. CLI overrides win for the run. Location bar renders `▀ CustomName` with truecolor (active favorite fully highlighted; inactive show colored glyph only; with NF on, Powerline half-circle chips). **Tab** / **Shift+Tab** preview-wrap favorites and load **in-process** after an **800ms** settle (not on the control bar), hydrating from shared `weatherCache` when possible. If the location bar was **off** when Tabbing started, it is force-shown for the preview and **hidden again as soon as settle fires** (including wrap-back to the starting favorite). **Multi-session:** each window registers in `sessions` with heartbeat (~15s); per-location API leadership is the longest-running session whose `activeCacheKey` matches that location (not sticky — Tab-away promotes the next-oldest remaining viewer). Followers re-read cache; only the leader fetches NWS/AirNow/wildfire for that key. See **Weather Cache & Multi-Session Coordination** below. In TerseAlert, **A** toggles panes (Tab is reserved for favorites when Advanced is active). Section titles use favorite secondary for wrappers and primary for title text when per-location colors are enabled; otherwise Default Colors. With NF on, wrappers follow `nerdFontTitleStyle` (Pill/Fire/Lean/Digital/Bars/Simple/Standard) instead of `***`. Ignored import fields: UpdateAll, ShowRadar, AutoUpdate.
- **Interactive & Scriptable:** Can be run with command-line arguments or interactively, where it will prompt the user for a location.
- **Smart Exit:** Pauses for user input before closing if run outside of a standard terminal (e.g., by double-clicking).

### Technical Implementation

The script follows a multi-step process:

1. **Geocoding:** Uses free services (zippopotam.us for zip codes, Nominatim for city/state) to convert location input to coordinates. **`here`** uses the IP geolocation fallback chain. **Advanced saved favorites** with stored `location.lat`/`lon` skip Nominatim (and reverse geocode) on boot/restart; city/state come from the favorite when present.
2. **NWS Points Lookup:** Calls the NWS `/points/{lat},{lon}` endpoint to get grid metadata for the location.
3. **Forecast Data:** Fetches both regular forecast and hourly forecast data from the NWS gridpoints endpoints (parallel jobs on refresh).
4. **Alerts / optional AQI / Wildfire:** Retrieves active alerts; optional AirNow AQI when `AirNowAPI` is set; NIFC wildfire query when enabled (soft-fail; see Wildfire technical notes).
5. **Data Processing:** Parses and formats the GeoJSON responses for display (observation merge for current conditions when fresh).
6. **Output:** Displays formatted weather information with color coding and text wrapping.

**Color Threshold Implementation:** The script implements meteorological comfort thresholds for humidity and dew point based on established meteorological standards. Humidity thresholds are based on relative humidity percentage impact on human comfort and health. Dew point thresholds are based on the temperature at which air becomes saturated, providing a more reliable comfort indicator than humidity alone. These thresholds are applied in the Show-CurrentConditions function using conditional logic that evaluates numeric values and assigns appropriate PowerShell color names (Cyan, White, Yellow, Red) for terminal display.

**Exponential Backoff Retry Logic:** The script implements robust error handling through exponential backoff retry logic in the Update-WeatherData function. This addresses temporary service unavailability (HTTP 503 errors) by implementing a retry mechanism with increasing delays between attempts. The algorithm uses a base delay of 1 second with exponential growth: 1s, 2s, 4s, 8s, 16s, 32s, 64s, 128s, 256s, 512s (capped at 512 seconds). The implementation includes screen clearing between retry attempts for a clean user experience, progress indication showing current attempt number, and graceful exit after maximum retry attempts (10) with a clear "Service Unavailable" message. This prevents the script from flooding the terminal with error messages during service outages while providing respectful retry behavior that doesn't overwhelm the NWS API servers.

**Update-WeatherData URL Consistency & In-Process Concurrency:** The `Update-WeatherData` function uses URLs directly from the Points API response (`$pointsData.properties.forecast` and `$pointsData.properties.forecastHourly`) instead of manually constructing them, matching initial load behavior. Parallel API fetches use an in-process shared `HttpClient` task layer (`Get-GfHttpClient`, `Start-ApiTask`, `Wait-ApiTasks`, `Resolve-ApiTaskResult`, `Close-ApiTasks`, `Invoke-ApiHttpGet`) instead of `Start-Job` PowerShell remoting, eliminating thread/cancellation teardown stack overflows (`0xc00000fd`) in long-running sessions.

**Here Geolocation Fallback Chain:** The `here` path in `gf.ps1` uses provider-specific helpers (`Get-GeoFromIpApi`, `Get-GeoFromIpWhoIs`, `Get-GeoFromIpApiCo`) under `Get-CurrentLocation`, with ordered fallback and short-circuit success. Each provider attempt is normalized to a shared contract before being mapped into the existing `here` location object used by the rest of the weather flow.

- **Provider order:** `ip-api.com` -> `ipwho.is` -> `ipapi.co`
- **Normalized contract fields:** `Latitude`, `Longitude`, `City`, `Region`, `Country`, `PublicIP`, `Provider`, `Timezone`
- **Short-circuit behavior:** First successful provider ends lookup immediately; no additional providers are called.
- **Verbose diagnostics per attempt:** request URL, timeout, duration, API status/message, HTTP status (if available), exception type/message, plus detailed exception dump when `-Verbose` is enabled.
- **Aggregate failure handling:** If all providers fail, script prints concise provider-specific failure lines (`Failed provider: ... [reason]`) and throws a single final error for the caller path (`Location not found, try again` in existing control flow).

### Weather Cache & Multi-Session Coordination (Advanced, schemaVersion 2)

Advanced mode stores shared weather state and live-session coordination in `%LOCALAPPDATA%\gf\gf.json` so Tab switches are fast and multiple GF windows on the **same location** do not each hammer NWS/AirNow/wildfire independently.

#### Goals

1. Fast favorite switches via per-location `weatherCache` (in-process hydrate; process restart only as hard fallback).
2. Reduce API calls when several sessions share a location: one **leader** fetches; others hydrate from disk.
3. When the leader leaves a location (Tab, other favorite, exit), the **next-oldest session still viewing that location** takes API duty.
4. Graceful sign-off; dirty exits do not leave ghost leaders forever.

#### Storage layout (`gf.json`)

```text
schemaVersion: 2
weatherCache: {
  "<cacheKey>": {
    fetchedAt: ISO-8601 UTC,          # forecast/full-fetch stamp → Updated: age
    writtenAt: ISO-8601 UTC,          # last cache write (incl. light obs updates)
    fetchedBySessionId: guid,
    locationQuery, lat, lon, city, state, timeZone, radarStation, elevationFeet,
    observationStationId, locationKey,
    forecastData, hourlyData, alertsData,   # optimized payloads (not raw 7-day obs)
    current: {
      temp, conditions, tempTrend, wind, windDir, windGust, humidity, dewPoint,
      precipProb, usesObservation,
      currentTimeLocal,   # location wall-clock stored as UTC instant
      observationUtc      # unambiguous observation instant
    },
    todayForecast, todayPeriodName, tomorrowForecast, tomorrowPeriodName,
    aqiData?, wildFireIncidents?,
    wildFireQueried?,                 # true after a wildfire-capable leader queried feeds
    sunriseTime?, sunsetTime?         # location-local times stored as UTC instants
  }
}
sessions: {
  "<sessionId>": {
    sessionId: guid,
    startedAt: ISO-8601 UTC,          # immutable; secondary sort after capability
    lastHeartbeat: ISO-8601 UTC,
    pid: number,
    activeCacheKey: string|null,      # favorite uid/key or "lat,lon"
    mode: string,                     # full|rain|wind|… informational
    capabilities: {                   # elect preferred API owner
      wildfire: bool,
      wildfireRadius: number,
      aqi: bool,
      score: number                   # 1 + 4*wildfire + 2*aqi
    }
  }
}
```

**Cache key:** favorite `uid` if present, else `key`; ad-hoc / non-favorite CLI locations use normalized `"lat,lon"` (`N4` format). Ad-hoc entries are temporary: removed when the last session viewing that key unregisters (or on stale-session prune), with a 1h orphan safety net.

**Not stored:** sticky `leaderSessionId`, raw 7-day observation FeatureCollections, NOAA stations dump.

#### Constants (script)

| Symbol | Default | Role |
|--------|---------|------|
| `$script:gfWeatherCacheFreshSeconds` | **300** | Same as `$dataStaleThreshold` / auto-refresh |
| `$script:gfSessionHeartbeatSeconds` | **15** | Heartbeat + follower cache poll cadence |
| `$script:gfSessionStaleSeconds` | **45** | Prune if heartbeat older than this |
| `$script:gfFavoriteSettleMilliseconds` | **800** | Tab/Shift+Tab idle settle before load |

#### File locking

All `gf.json` mutations use **exclusive file lock** RMW via `Invoke-GfAdvancedProfileLocked` (`gf.json.lock`, ~4s wait/retry). Reads use `FileShare.ReadWrite` with retries; saves write a temp file then copy-overwrite with sharing-violation retries. Contended I/O soft-fails (verbose) so overnight multi-session followers keep running instead of exiting the interactive loop.

- Never hold the lock across network I/O.
- Pattern: decide leadership under lock → unlock → fetch → lock → write cache **only if still leader** for that key (`Save-GfWeatherCacheEntry` re-checks election).

#### Session lifecycle

| Event | Action |
|-------|--------|
| Launch (Advanced, after geocode) | `Register-GfSession` — new GUID, `startedAt`, PID, `activeCacheKey` |
| Every ~15s | `Update-GfSessionHeartbeat` — refresh heartbeat / key / mode; re-elect |
| Location switch / Tab settle | `Set-GfSessionActiveCacheKey` to **new** key (leaves old key’s candidate set) |
| Graceful exit | `Unregister-GfSession` (interactive `finally`, `-x` via `Exit-GfWithSessionCleanup`) |
| Dirty exit | Pruned when heartbeat > 45s **or** recorded PID is dead |

Prune runs on sign-in, heartbeat, and before every election / fetch decision (`Prune-GfStaleSessionsInProfile`).

#### Per-location leadership (ephemeral, never sticky)

`Get-GfSessionLeaderIdFromProfile -CacheKey K`:

1. Prune stale sessions.
2. Candidates = sessions with `activeCacheKey -eq K` (only sessions **currently viewing** K).
3. Leader = highest **capability score**, then earliest `startedAt`, then lowest `sessionId`.
   - Score: base 1 + 4 if wildfire enabled (`-wf` > 0) + 2 if `AirNowAPI` is set.
   - A `-wf 0` session yields immediately when a wildfire-capable peer registers/heartbeats.
4. Only that session may call NWS / AirNow / wildfire for K.
5. Capable leaders that inherit `wildFireQueried != true` fetch wildfires and rewrite cache (even if forecast is still fresh).
6. Leaders with wildfire **disabled** must not overwrite `wildFireIncidents` / `wildFireQueried` (preserve a prior capable leader’s data).

**Do not** persist a sticky leader id — Tab-away cannot leave an appointed ghost.

#### Leadership handoff (Tab away)

Example: S1 (oldest), S2, S3 on PDX; S1 Tabs to ANC.

1. S1 settle writes `activeCacheKey = ANC` under lock — S1 is no longer a PDX candidate.
2. S1 must not commit `weatherCache[PDX]` if mid-fetch (re-check before write).
3. S1 elects for ANC (may fetch if leader there).
4. S2/S3 still on PDX; on next heartbeat (≤15s) re-elect → S2 (next oldest) owns PDX APIs.
5. If no session remains on PDX, no leader and no fetch until someone returns (cache may remain for fast re-entry).

#### Cache read / fetch rules

| Situation | Behavior |
|-----------|----------|
| Hit + fresh | Hydrate; no API (any role) |
| Hit + stale + **leader** | Hydrate, then refresh, rewrite cache |
| Hit + stale + **follower** | Hydrate; do not fetch; poll until `writtenAt`/`fetchedAt` moves or handoff/prune makes them leader |
| Miss + leader | Fetch then cache |
| Miss + follower | Short poll; if they become leader, fetch |

**Boot:** Explicit CLI locations (e.g. `gf bend`) are geocoded and use ad-hoc `lat,lon` cache keys — they must not hydrate `lastActiveFavorite` weather. Saved favorites with stored coords skip geocoding; then register session; if cache fresh (or follower with any usable entry), skip initial NWS/AirNow/wildfire path (`$script:gfBootFromCache`). Leader + stale hydrates then falls through to refresh APIs.

**G / auto-refresh:** **leader only** for that key. Followers’ **G** / stale auto-refresh = re-read cache (redraw only when `writtenAt` is newer); otherwise cooldown ≈ heartbeat to avoid redraw spam.

#### In-process favorite switch

`Switch-GfAdvancedFavoriteInProcess`:

1. Persist `lastActiveFavorite`.
2. Under lock: set this session’s `activeCacheKey` to the **new** key.
3. Unlock; hydrate; if leader and miss/stale → fetch; re-check leadership before cache commit.
4. Input lock/flush during local fetch; keep mode in-process.
5. Restart (`gfRestartRequested`) only when lat/lon missing or fetch/cache wait fails hard.

Digit slots `1`–`0` / `Shift+1`–`0` use the same switch path (immediate, no settle).

#### Tab settle & location bar

- Preview updates location-bar highlight immediately; load waits **800ms** after the last Tab/Shift+Tab (`$script:gfFavoriteSettleMilliseconds`).
- Weather section titles keep the **loaded** favorite’s colors during preview (not the highlight target) so content does not flash another location’s theme before the switch.
- Queued Tab bursts drain into one nudge + one timer.
- Wrap-back to the already-loaded favorite **keeps** the settle timer (selection feedback) and does **not** clear pending early.
- If the location bar was **closed** when the preview gesture started (`$script:gfTabPreviewHideBarAfterSettle`), the bar is force-shown while pending, then **hidden immediately when settle fires** (redraw before any switch). If the bar was already open, it stays open.
- Non-Tab input cancels pending preview and reverts highlight to the loaded favorite.

#### `Updated:` line vs cache

- Shared-cache sessions: `Updated:` age comes from cache `fetchedAt` → `$script:dataFetchTime` (local G must not override via `lastManualRefreshTime`).
- `[NWS: …]` age uses observation UTC (`currentObservationTime` / `observationUtc`), with location wall-clock converted via the **location** timezone — never treat destination wall time as system-local.
- Display clamp: NWS age is never shown fresher than the `Updated:` fetch age (observation cannot post-date the fetch that retrieved it).
- Followers pick up leader writes when `writtenAt` advances (light obs saves bump `writtenAt` even if `fetchedAt` is unchanged).
- Minute re-age redraws full/terse views that show `Updated:` (shared `fetchedAt` stamps). In-place RawUI line rewrites are not used for aging — they are unreliable in Windows Terminal when the report is taller than the window (even if `Updated:` is on-screen).
- Advanced boot shows progressive status (`Loading GF Advanced...`, cache restore, etc.) so the console is not blank during profile/cache I/O.

#### Cache maintenance

- `Prune-GfWeatherCacheToFavoritesInProfile` drops orphaned **favorite-uid** keys when favorites are deleted, and drops **ad-hoc lat,lon** keys when no live session is viewing them (also invoked on session unregister).
- `Save-GfConfigProfileFavorites` invokes that prune on favorite list saves.

#### Key functions

| Function | Role |
|----------|------|
| `Invoke-GfAdvancedProfileLocked` | Exclusive lock RMW on `gf.json` |
| `Register-GfSession` / `Update-GfSessionHeartbeat` / `Unregister-GfSession` | Session lifecycle |
| `Get-GfSessionLeaderIdFromProfile` / `Test-GfSessionIsLeader` | Election |
| `Get-GfWeatherCacheEntry` / `Restore-GfWeatherCacheSnapshot` / `Save-GfActiveWeatherCacheIfLeader` | Cache I/O |
| `Switch-GfAdvancedFavoriteInProcess` | In-process favorite switch |
| `Move-GfAdvancedFavoritePreview` / `Complete-GfAdvancedFavoritePendingLoadIfDue` / `Get-GfWeatherThemeFavorite` | Tab settle + loaded-favorite title colors |
| `Convert-DateTimeToUtcInstant` / `Get-NwsObservationInstantUtc` | Updated/NWS age math |

### API Endpoints Used

- **Geocoding:** 
  - `https://api.zippopotam.us/us/{zipcode}` (for zip codes)
  - `https://nominatim.openstreetmap.org/search` (for city/state)
- **Here Auto-Location (fallback chain):**
  - `http://ip-api.com/json/` (primary)
  - `https://ipwho.is/` (secondary)
  - `https://ipapi.co/json/` (tertiary)
- **NWS Points:** `https://api.weather.gov/points/{lat},{lon}`
- **Forecast:** `https://api.weather.gov/gridpoints/{office}/{gridX},{gridY}/forecast`
- **Hourly:** `https://api.weather.gov/gridpoints/{office}/{gridX},{gridY}/forecast/hourly`
- **Alerts:** `https://api.weather.gov/alerts/active?point={lat},{lon}`
- **AirNow AQI (optional):** `https://www.airnowapi.org/aq/observation/current/ziplatLong?format=application/json&latitude={lat}&longitude={lon}&api_key={key}` — `{key}` comes only from the **`AirNowAPI`** environment variable (User scope preferred); no key ships with the script. Rate limit: 500 requests/hour per key.
- **NIFC Wildfires (WFIGS, rich attributes):** `https://services3.arcgis.com/T4QMspbfLg3qTGWY/arcgis/rest/services/WFIGS_Incident_Locations_Current/FeatureServer/0/query` — point geometry + configurable statute radius (default 50 mi); WF-only (`IncidentTypeCategory`); soft-fail. ArcGIS may return **HTTP 200 with an `error` payload** (including code **429** quota); treat as failure, not empty success.
- **IRWIN Wildfires (Esri Living Atlas, current measurements):** `https://services9.arcgis.com/RHVPKKiFTONKtxq3/arcgis/rest/services/USA_Wildfires_v1/FeatureServer/0/query` — same spatial parameters. Fed straight from IRWIN, so it keeps updating when WFIGS publication stalls. Leaner schema: acreage is `DailyAcres` / `CalculatedAcres`, modified time is `ModifiedOnDateTime` (no `_dt` suffix), and there is **no** cost, fire behavior, `POOProtectingUnit`, or `IncidentShortDescription`. Does include impact counts (`ResidencesDestroyed`, `OtherStructuresDestroyed`, `Injuries`, `Fatalities`) for the **Losses:** line when any value is > 0.
- **InciWeb (wildfire links):** `https://inciweb.wildfire.gov/incident-information/{unit}-{slug}` (+ optional `-fire` slug variant); confirmed via Views AJAX `view_name=incidents_page_`. State maps: `https://inciweb.wildfire.gov/state/{slug}`.
- **Observation Stations:** `https://api.weather.gov/points/{lat},{lon}/stations`
- **Latest Observation:** `https://api.weather.gov/stations/{stationId}/observations/latest`
- **Observations:** `https://api.weather.gov/stations/{stationId}/observations?start={startTime}&end={endTime}&limit=500`

### AQI Verbose Logging

When running with `-Verbose`, AQI-specific diagnostics are emitted to help troubleshoot display behavior:

- Logs the AirNow request line (`GET: ...`) with **`api_key=(redacted)`** in both initial load and refresh paths (never logs the secret).
- Logs row counts returned by AirNow and parsed values for category/O3/PM2.5.
- Logs explicit suppression reasons, including:
  - null or empty AirNow payload,
  - no usable O3/PM2.5 category numbers,
  - highest category of 7 (Unavailable),
  - terse mode suppression when highest category is outside 2-6.
- Logs whether AQI display was enabled or suppressed after parsing.

### AQI Terminal Color Approximation

Terminal AQI colors intentionally approximate the official EPA/AirNow palette using only standard PowerShell console color names. The web app uses hex values (`#00e400`, `#ffff00`, `#ff7e00`, `#ff0000`, `#8f3f97`, `#7e0023`), while terminal output maps to nearest named colors (`Green`, `Yellow`, `DarkYellow`, `Red`, `Magenta`, `DarkRed`) for broad compatibility across default console themes.

### Wildfire (NIFC) Technical Notes

Wildfire integration is soft-fail end-to-end: weather always displays even when NIFC or InciWeb is unavailable. Behavior is intentionally aligned with the Forecast web edition where practical.

#### Dual-source merge (WFIGS + IRWIN)

WFIGS publication can stall for days while incidents keep growing — on 2026-08-16 every WFIGS layer froze at the same `ModifiedOnDateTime_dt` (02:15 UTC) and `WFIGS_Incident_Locations_Last24h` returned **zero** rows, even though `lastEditDate` kept advancing. Both feeds are therefore queried every fetch and merged:

- **WFIGS is the base record** — it owns cost, fire behavior, `POOProtectingUnit`, and `IncidentShortDescription`, which IRWIN does not publish.
- **IRWIN overlays current measurements** — when its `ModifiedOnDateTime` is newer, it replaces `Acres`, `Contained`, `Updated`, and `Cause`; blank `Cause` / `County` / `Discovered` are filled regardless of age.
- **IRWIN-only incidents are added** — new fires reach IRWIN before WFIGS publishes them.
- **WFIGS-only incidents are kept** — IRWIN filters some non-statistical records, so dropping them risks hiding real fires.
- **Stale fully contained filter:** after merge, drop incidents with `PercentContained >= 100` whose `Updated` is **≥ 7 days** old (`WILDFIRE_FULLY_CONTAINED_STALE_MS` / `$script:WILDFIRE_FULLY_CONTAINED_STALE_SECONDS`). Fresh 100% fires stay visible; fires with no `Updated` timestamp are kept. This clears cases like Beachcomb that linger in WFIGS/IRWIN Current after InciWeb marks them inactive.
- **Identity:** `Get-WildFireSourceKey` prefers `UniqueFireIdentifier`, then `IrwinID`, then `unit|name`. WFIGS wraps `IrwinID` in braces and uppercases it, so `Get-NormalizedWildFireSourceId` strips `{}` and lowercases before matching.
- **Unit for IRWIN records:** derived from `UniqueFireIdentifier` (`2026-ORMHF-000688` → `ORMHF`) via `Get-ProtectingUnitFromFireId`, which is what the InciWeb slug needs.
- **Degraded modes:** either feed alone still renders (WFIGS-only = previous behavior; IRWIN-only = current numbers without cost/behavior/description). Only when **both** fail is the prior list preserved untouched.

| Helper | Role |
|--------|------|
| `Get-IrwinWildFireQueryUrl` | IRWIN query URL with explicit `outFields` |
| `Get-IrwinWildFireIncidentsFromApiResponse` | Normalizes IRWIN features into the same incident shape |
| `Merge-WildFireIncidentSources` | Overlays IRWIN onto WFIGS, adds IRWIN-only fires, applies stale fully-contained filter, re-sorts |
| `Filter-StaleFullyContainedWildFires` | Drops 100% contained fires with `Updated` ≥ 7 days old |
| `Finalize-WildFireIncidentList` | Stale filter + sort |
| `Update-WildFireWithFresherValues` | Field-level overlay; returns `$true` when size/containment moved |
| `Get-MergedWildFireIncidents` | Normalize both feeds → merge → resolve InciWeb links once |
| `Set-WildFireInciWebLinks` | InciWeb validation pass (`Loading Fire n/X...`) over the merged list |
| `Receive-WildFireJobData` | Drains one background job into parsed data, applying 429 cooldowns |

`Get-WildFireIncidentsFromApiResponse -DeferInciWeb $true` skips both the slug guess and the validation pass so links are resolved once **after** merging (otherwise IRWIN-only fires would never get a link).

#### Query and normalization

- **Endpoint:** `WFIGS_Incident_Locations_Current` FeatureServer `0/query` with `geometryType=esriGeometryPoint`, `distance={miles}`, `units=esriSRUnit_StatuteMile`, explicit `outFields` (incident identity, size, containment, behavior, POO/unit/state/county, cause, discovery/modified times, cost fields, initial lat/lon, `UniqueFireIdentifier`, `IrwinID`) — not `outFields=*`.
- **Filter:** Keep features with `IncidentTypeCategory` empty or `WF`; drop others.
- **Geometry:** Prefer feature geometry `y`/`x`; else `InitialLatitude` / `InitialLongitude`. Distance via Haversine; keep within radius + 0.5 mi tolerance.
- **Sort:** Largest acres first, then nearest.
- **Name:** Strip leading local fire numbers (`0433 BREWER` → `BREWER`) for InciWeb slug matching (`Get-NormalizedWildFireIncidentName`).
- **Fields shown:** Size (`IncidentSize` / IRWIN `DailyAcres`), Discovered (`FireDiscoveryDateTime` → `MM/dd HH:mm` local), Cost (`EstimatedFinalCost` / `EstimatedCostToDate` compact `$346k`/`$2M`/`$1B`/`$3T`; when both set and formats differ: `$final ($toDate)`; omit when both null or `$0`), Cause (prefer `FireCauseGeneral` unless `FireCause` is `Undetermined`), Contained (`PercentContained`), Behavior (`FireBehaviorGeneral*`), **Losses** (IRWIN-only when any count > 0: residences · other structures · injuries · fatalities), distance/cardinal, InciWeb + state map.
- **Display wrap:** Full-section stats use wrap-aware separators (`Write-WildFireStatsSegments`) so a segment never splits mid-token across the console width.
- **CLI:** `$script:WILDFIRE_RADIUS_MILES` from `-wf`/`-wildfire N` (default 50); `$script:wildFireEnabled` is false when radius is 0. **`$script:wildFireFilterSmall`** from `-nosmallfire`/`-nsf` (default false): `Filter-SmallWildFires` in `Finalize-WildFireIncidentList` removes ≤1 ac and no-acres incidents **before** `Set-WildFireInciWebLinks`; display uses the same filter via `Get-DisplayWildFireIncidents`.

#### Launch path (`Invoke-NifcWildFireLaunchFetch`)

1. `Invoke-WfigsWildFireLaunchQuery`: status **`Checking Wildfire...`** (clears host unless `-Verbose`), `Invoke-RestMethod` WFIGS query (30s timeout), returns the raw response or `$null`.
2. `Invoke-IrwinWildFireQuery`: single soft-fail attempt against IRWIN with its own cooldown, returns the raw response or `$null`.
3. If either returned data: `Get-MergedWildFireIncidents` normalizes, merges, then validates InciWeb links with progress **`Loading Fire n/X...`** (`ShowLinkProgress`).
4. On WFIGS **rate limit (429 / quota):** set that source's cooldown; status becomes **`Waiting to load wildfire data...`**; sleep until cooldown ends; **one** retry. If still limited, continue with IRWIN alone.
5. On other errors / exceptions, or when both sources fail: verbose log; empty list; continue.

`-Verbose` keeps the host buffer (no `Clear-Host` for status) so NIFC/InciWeb verbose lines remain readable.

#### Auto-refresh path (`Update-WeatherData`)

- Starts **two** background jobs (`WildFireData`, `IrwinWildFireData`); each is skipped independently when its own cooldown is active. `$wildFireSkippedCooldown` is only set when **both** are skipped.
- `Receive-WildFireJobData` per job: non-`Completed` state, empty payload, parse failure, or an `error` payload yields `$null` (rate-limited payloads also set that source's cooldown).
- If both jobs yield `$null` → **restore prior list**; otherwise merge whatever arrived and replace the list.
- Never clear to `@()` at the start of wildfire job processing (older builds wiped fires on every refresh failure).

#### Rate-limit cooldown (per source)

| Helper | Role |
|--------|------|
| `$script:wildfireCooldownUntil` | Hashtable (`wfigs`, `irwin`) of absolute local times when each source may be called again |
| `Get-NifcWildfireCooldownRemainingSeconds` | Seconds left for `-Source`, or the longest across sources when omitted (0 clears expired cooldowns) |
| `Set-NifcWildfireRateLimitCooldown` | Extends one source's cooldown; clamps Retry-After to 15–300s (default 60) |
| `Test-IsNifcRateLimited` | HTTP 429, ArcGIS `error.code` 429, or message/details matching quota / too many requests / rate limit |
| `Get-NifcRetryAfterSeconds` | Parses `Retry after N sec` from ArcGIS `details` / `message` |
| `Get-NifcErrorObjectFromResponse` | ArcGIS `error` object or `Start-ApiTask` / `Invoke-ApiHttpGet` `{ Error = $true; ... }` shape |

ArcGIS commonly returns **HTTP 200** with `{ "error": { "code": 429, "details": ["… Retry after 60 sec."] } }` — must be detected before treating missing `features` as a successful empty result.

#### InciWeb link enrichment

- Build candidate slugs from protecting unit + normalized name; also try a **`-fire`** suffix variant (e.g. `HIGH LAVA` → `…/wagpf-high-lava-fire`).
- Confirm via InciWeb Views AJAX content (HEAD alone is unreliable — blank shells also return HTTP 200).
- Probe response body is checked for length/markers then discarded (`$body`/`$resp` nulled in `finally`) to avoid retaining large HTML in memory.
- **`$script:inciwebUrlOkCache`:** successful probes stay cached for the session; **negative** probes expire after **`$script:INCIWEB_NEGATIVE_CACHE_SECONDS` (3600)** so a later InciWeb publish can be linked on a subsequent run/refresh.
- State map URL always offered from `POOState` when mappable (`Get-InciWebStateMapUrl`).

#### Verbose diagnostics

With `-Verbose`: NIFC GET URL, raw feature counts, normalized incident summary (`Write-VerboseWildFireSummary`), InciWeb probe outcomes, rate-limit cooldown messages, and refresh skip/preserve notes. Do not clear the host during verbose wildfire status updates.

### Configuration

The script uses a hardcoded user agent string "GetForecast/1.0 (081625PDX)" for API requests. No configuration file is required for basic (non-Advanced) use.

**Advanced profile:** `%LOCALAPPDATA%\gf\gf.json` (`schemaVersion` 2) — favorites, settings (including `defaultPrimaryColor` / `defaultSecondaryColor` / `defaultTextColor`, `useNerdFontGlyphs`, and `nerdFontTitleStyle`), shared `weatherCache`, and `sessions`. Edit with `-config` or import via `-eadv`.

**AirNow AQI:** Optional. Set the Windows **User** environment variable **`AirNowAPI`** to your AirNow API key (persisted; survives new terminals). Run **`gf.ps1 -aqi`** for an interactive setup screen that saves to User scope, validates the key (fixed test coordinates 45.5202471, -122.674194), and supports update/delete. Request keys at: https://docs.airnowapi.org/account/request/

**Nerd Font glyphs:** Advanced setting **2** (`useNerdFontGlyphs`, default `false`). Submenu selects **Off** or a title wrapper style (`nerdFontTitleStyle`: `pill` / `fire` / `lean` / `digital` / `bars` / `simple` / `standard`, default `simple`). Install **Cascadia Code NF** (or Cascadia Mono NF / CaskaydiaCove) and set it as the terminal Font face. Enabling detects installed Cascadia/Caskaydia NF families and warns if none are found. See **Nerd Font Glyphs Mode** below.

### Nerd Font Glyphs Mode

Opt-in Advanced feature controlled by `settings.useNerdFontGlyphs` (config setting **2**). When enabled, `Get-GfGlyph` prefers the Nerd Font registry over emoji/ASCII fallbacks for the whole session. Title chrome uses `settings.nerdFontTitleStyle` via `Write-GfNfWrappedTitle`.

**Requirements:** Cascadia Code NF / Cascadia Mono NF (or CaskaydiaCove / CaskaydiaMono Nerd Font) installed **and** selected as the host Font face. PUA glyphs otherwise render as tofu. Detection helpers: `Get-GfInstalledFontFamilyNames`, `Get-GfNerdFontFamilyName`.

**What switches on together:**

| Area | Behavior |
|------|----------|
| Conditions | Weather icons (`cond.*`, e.g. clear `E30D`, rain `E318`, thunder `E31D`) |
| Moon | 28-step cycle `E38D`–`E3A8` (`gfNerdMoonCycle`); named 8-phase labels unchanged |
| Alerts / wildfire / precip / trends | Warning, heat, flame (`EAF2`), check, precip drop, thermometer (`E350`), trend arrows |
| Wind | Compass glyphs `weather-wind_*` (`E354`–`E35B`) |
| Line prefixes | Magic Hours sun (`E30D`); Irradiance tachometer `` (`F0E4`); Updated clock `` (`F41C`) |
| Temp units | Compact `unit.f` / `unit.c` (`E341` / `E339`) via `Get-GfTempUnitSuffix` |
| Section titles | Style from `nerdFontTitleStyle`: **Pill** `E0B6`/`E0B4`, **Fire** `E0C2`/`E0C0`, **Lean** `E0BA`/`E0BC`, **Digital** `E0C7`/`E0C6` (title BG = secondary cap color; Fire/Lean/Digital also pad with `█`), **Bars** `=== Title ===`, **Simple** `──┤`/`├──` (no fill), or **Standard** `*** Title ***`; body in primary; titles render **bold** (ANSI SGR) |
| Location bar | Powerline half-circles `E0B6` / `E0B4` when NF framing is active |
| `-config` | Setting **2** submenu with live style samples; setting-row icons use **secondary** color; labels/values use Default Text; bool toggles `F205`/`F204`; chrome truecolor from Default Colors; NF/title-style saves use locked profile patch |
| Display width | BMP PUA (`E000`–`F8FF`) counted as 1 cell in `Get-StringDisplayWidth` when NF mode is on |

**Magic Hours (NF):** sun prefix Yellow on Golden Hour lines, Blue on Blue Hour lines; label/time keep default text color.

**Implementation notes:** Glyph tables live in `Initialize-GfGlyphTables` (`gfEmojiGlyphs` / `gfNerdGlyphs`). Titles: `Write-GfThemedSectionTitle` → `Write-GfNfWrappedTitle` / `Get-GfTitleWrapperSpec` (bold via `Write-GfTrueColorText -Bold`). Config UI: `Invoke-GfConfigNerdFontGlyphs`, `Write-GfConfigBanner`, `Write-GfConfigSectionHeader`, `Write-GfConfigSettingLine`, `Write-GfConfigNfIcon`, `Get-GfConfigBoolLabel`. Settings persistence: `Update-GfAdvancedProfileFields` → `Invoke-GfAdvancedProfileLocked`. Flag + style loaded in `Initialize-GfAdvancedMode` and refreshed each `-config` redraw. Advanced boot status defaults to `Loading GF Advanced...`.

### File Encoding

**The script MUST be saved as UTF-8 with BOM.** Using UTF-8 without BOM (or another encoding) can cause script errors when PowerShell parses characters such as directional glyphs, emoji, or other non-ASCII symbols. When editing `gf.ps1`, always preserve or re-save as **UTF-8 with BOM** and never change the encoding.

### Build (gf.exe)

Rebuild the packaged executable after `gf.ps1` changes:

```powershell
cd ps/gf
.\build.ps1
```

Uses PS2EXE (`Invoke-ps2exe`) to emit `gf.exe` with icon/metadata. When committing gf changes, include the rebuilt `gf.exe` if it was modified.

### Features Removed from Original Version

Due to differences between the OpenWeatherMap and National Weather Service APIs, the following features are not available in this version:

- UV Index data
- Moonrise/Moonset times
- Detailed weather overview reports
- Rain/Snow precipitation amounts (probability and sparklines are shown; quantitative precip totals come from observations when available)

### Features Added/Enhanced

- **Sunrise/Sunset Times:** Calculated using NOAA astronomical algorithms based on location coordinates and time zone. All displayed times (hourly forecasts, sunrise, sunset, update times) are shown in the destination location's local timezone, not your system's timezone.
- **Solar Irradiance:** Clear-sky global horizontal irradiance (GHI) in W/m² at the current time plus peak GHI at location solar noon with time; displayed after Sunset in white as "Irradiance: XW/m2 [Peak YW/m2 @ h:mm]" in both full and terse modes.
- **Temperature Trend Indicators:** Time-aligned hourly comparison with grid-divergence handling when station observation drives current conditions; `temperatureTrend` API fallback for small changes.
- **Estimated WBGT (`-wbgt`):** Optional outdoor WBGT bracket instead of heat index (aligned with forecast web heuristic).
- **Magic Hours (`-m` / `-magic`):** Optional Golden/Blue hour lines immediately before `Updated:`. With Nerd Font glyphs on, the sun prefix is Yellow (Golden) / Blue (Blue Hour).
- **Wild Fire Info (`-wf` / `-wildfire`):** NIFC WFIGS + InciWeb; see Wildfire technical notes.
- **Moon Phase Information:** Astronomical moon phase calculation with emoji display (or 28-step Nerd Font moon glyphs when setting **2** is on) and next full moon date
- **Humidity Data:** Available in current conditions display
- **Observed Current Conditions:** Prefer nearest station latest observation when fresh; two-tier G / auto-refresh.
- **Nerd Font Glyphs (Advanced setting 2):** Opt-in Cascadia Code NF icon set for weather UI and `-config`; selectable bold title wrappers (Pill/Fire/Lean/Digital/Bars/Simple/Standard); see **Nerd Font Glyphs Mode**.

### Benefits of NWS API

- **Free and Open:** No API key required, no usage limits
- **Official Data:** Direct from the National Weather Service
- **US Coverage:** Comprehensive coverage of all US territories
- **Reliable:** Government-operated service with high uptime
- **Detailed Alerts:** Official weather warnings and watches

### Usage Examples

```powershell
# Get weather for a zip code
.\gf.ps1 97219

# Get weather for a city and state
.\gf.ps1 "Portland, OR"

# Get weather using automatic location detection
.\gf.ps1 here

# Get terse output (current conditions + today's forecast only)
.\gf.ps1 -t "Seattle, WA"

# Get terse output using automatic location detection
.\gf.ps1 here -t

# Get hourly forecast only
.\gf.ps1 -h "Portland, OR"

# Get 7-day forecast only
.\gf.ps1 -7 "Portland, OR"

# Alternative 7-day forecast command
.\gf.ps1 -d "Portland, OR"

# Get hourly forecast and exit immediately (for scripting)
.\gf.ps1 -h -x "Portland, OR"

# Get terse forecast and exit immediately
.\gf.ps1 -t -x 97219

# Get rain likelihood forecast with sparklines
.\gf.ps1 97219 -r

# Get rain forecast for city and state
.\gf.ps1 -rain "Portland, OR"

# Get wind outlook forecast with direction glyphs
.\gf.ps1 97219 -w

# Get wind forecast for city and state
.\gf.ps1 -wind "Portland, OR"

# Get historical observations
.\gf.ps1 -o 97219

# Get observations for city and state
.\gf.ps1 -observations "Portland, OR"

# Enable Magic Hours lines in Current Conditions
.\gf.ps1 "Portland, OR" -m

# Use estimated WBGT instead of heat index
.\gf.ps1 "Portland, OR" -wbgt

# Wildfire search radius (miles); 0 disables wildfire API/UI
.\gf.ps1 "Portland, OR" -wf 75
.\gf.ps1 here -wf 0

# Hide wildfires at or below 1 acre from display and counts
.\gf.ps1 "Reno, NV" -nsf
.\gf.ps1 here -nosmallfire -wf 70

# Use specific NOAA station by ID (overrides automatic selection)
.\gf.ps1 "Portland, OR" -Noaa 9440357

# AirNow AQI key setup / validation
.\gf.ps1 -aqi

# View help
.\gf.ps1 -Help
```

### Interactive Mode

The script features an advanced **Interactive Mode** that activates when run from non-terminal environments (such as double-clicking the script file). This mode provides a dynamic, user-friendly interface for exploring weather data.

#### How Interactive Mode Works:

1. **Automatic Activation:** When the script detects it's not running from a standard terminal (PowerShell, Command Prompt, Windows Terminal), it automatically enters interactive mode
2. **Manual Override:** Interactive mode can be disabled using the `-x` or `-NoInteractive` flag for scripting scenarios
2. **Display Options:** After showing the initial weather data, the script presents keyboard shortcuts for different view modes
3. **Dynamic Switching:** Users can switch between different display modes without restarting the script
4. **Persistent Session:** The script remains active until the user chooses to exit

#### Interactive Mode Controls:

- **[H]** - **Hourly View:** Switch to 12-hour hourly forecast display
- **[D]** - **Daily View:** Switch to 7-day forecast summary display  
- **[T]** - **Terse View:** Switch to streamlined view (current conditions + today's forecast)
- **[Shift+T]** - **TerseAlert View:** Alternate terse with full alerts every 20s when alerts are active (hotkey only; not on the control bar)
- **[Tab]** - **Advanced favorites:** Move to the next favorite (wraps); highlight updates immediately and the load waits **800ms** after the last Tab, then switches **in-process** via shared `weatherCache` when possible (hotkey only; not on the control bar)
- **[Shift+Tab]** - **Advanced previous favorite:** Move to the previous favorite (wraps; same 800ms settle before in-process load; hotkey only; not on the control bar)
- **[A]** - **Alerts / TerseAlert toggle:** Outside TerseAlert, switch to alerts-only view. In TerseAlert, flip between terse and alerts and reset the 20s timer (hotkey only; not on the control bar)
- **[R]** - **Rain View:** Switch to rain forecast mode with sparklines
- **[W]** - **Wind View:** Switch to wind forecast mode with direction glyphs
- **[O]** - **Observations View:** Switch to observations mode with historical weather data
- **[G]** - **Get/Refresh:** Manually refresh weather data (auto-refreshes every 5 minutes)
- **[U]** - **Update Toggle:** Toggle automatic updates on/off
- **[F]** - **Full View:** Return to complete weather information display
- **[Enter]** - **Exit:** Close the script and return to the system

#### Benefits of Interactive Mode:

- **User-Friendly Interface:** Perfect for users who prefer GUI-like interaction over command-line options
- **Efficient Data Exploration:** Quickly switch between different weather perspectives without multiple script executions
- **Contextual Planning:** View hourly data for immediate planning, then switch to weekly for long-term planning
- **Reduced Cognitive Load:** Focus on specific weather aspects without information overload
- **Accessibility:** Makes weather data accessible to users unfamiliar with command-line interfaces

#### Technical Implementation:

The interactive mode uses PowerShell's `$Host.UI.RawUI.ReadKey()` method to capture keyboard input without requiring the Enter key. It implements a state machine that:
- Monitors for specific virtual key codes (H=72, D=68, T=84, F=70, Enter=13)
- Dynamically re-renders the display based on the selected mode
- Maintains all weather data in memory for instant switching
- **Memory hygiene:** hourly/forecast/alerts payloads are trimmed after fetch; 7-day observation history is re-fetched at most once per hour (`OBSERVATIONS_STALE_SECONDS`); large temporary API objects are nulled and optionally GC'd after processing
- Provides clear visual feedback about available options

#### Use Cases:

- **Quick Weather Checks:** Double-click the script and use [T] for immediate current conditions
- **Planning Activities:** Use [H] to see hourly breakdown for day planning
- **Weekly Planning:** Use [D] to see the 7-day outlook for weekly scheduling
- **Comprehensive Review:** Use [F] to see all available weather information
- **Scripting & Automation:** Use `-x` flag for automated weather checks in scripts, cron jobs, or scheduled tasks

### Rain Forecast Mode (v2.1)

The rain forecast mode (`-r` or `-rain`) is a unique feature that provides visual representation of rain likelihood over the next 96 hours using sparklines. This mode is particularly useful for planning outdoor activities and understanding precipitation patterns.

#### Rain Forecast Features:

- **96-Hour Coverage:** Shows rain probability for the next 4 days (96 hours)
- **Visual Sparklines:** Each character represents one hour of rain likelihood
- **Color-Coded Intensity:**
  - **White** ( ): No rain likelihood (0%)
  - **White** (▁): Very low rain likelihood (1-10%)
  - **Cyan** (▂): Low rain likelihood (11-33%)
  - **Green** (▃): Light rain likelihood (34-40%)
  - **Yellow** (▄▅): Medium rain likelihood (41-80%)
  - **Red** (▇): High rain likelihood (81%+)
- **Day-by-Day Display:** Up to 5 days shown with abbreviated day names
- **Hourly Precision:** Each sparkline character represents one hour (00:00 to 23:00)
- **Interactive Mode:** Enters interactive mode after display (use -x to exit immediately)

#### Rain Forecast Use Cases:

- **Outdoor Planning:** Identify dry periods for events and activities
- **Travel Planning:** Understand precipitation timing for trips
- **Quick Assessment:** Visual overview of rain patterns at a glance
- **Activity Scheduling:** Plan outdoor activities during low-rain periods
- **Precipitation Analysis:** Understand rain intensity and timing patterns

#### Technical Implementation:

The rain forecast mode uses the same NWS hourly forecast data but processes it differently:
- Groups hourly data by day for display
- Maps rain probability percentages to sparkline characters
- Applies color coding based on probability thresholds
- Handles missing data gracefully with blank spaces
- Uses 96-hour data limit for comprehensive coverage

### Wind Forecast Mode (v2.1)

The wind forecast mode (`-w` or `-wind`) provides a unique visual representation of wind patterns over the next 96 hours using directional glyphs. This mode is particularly useful for understanding wind patterns, planning outdoor activities, and assessing wind conditions.

#### Wind Forecast Features:

- **96-Hour Coverage:** Shows wind direction and speed for the next 4 days (96 hours)
- **Visual Direction Glyphs:** Each character represents one hour of wind direction and speed
- **Color-Coded Intensity:**
  - **White**: Calm conditions (≤5mph)
  - **Yellow**: Light breeze (>5mph and ≤9mph)
  - **Red**: Moderate wind (>9mph and ≤14mph)
  - **Magenta**: Strong wind (>14mph)
- **Day-by-Day Display:** Up to 5 days shown with abbreviated day names
- **Hourly Precision:** Each glyph represents one hour (00:00 to 23:00)
- **Peak Wind Highlighting:** Hours with the highest wind speed for each day are displayed with inverted colors (black text on colored background)
- **Interactive Mode:** Enters interactive mode after display (use -x to exit immediately)

#### Wind Forecast Use Cases:

- **Outdoor Planning:** Identify calm periods for outdoor activities
- **Wind Assessment:** Understand wind patterns and direction changes
- **Activity Scheduling:** Plan wind-dependent activities (sailing, flying, etc.)
- **Quick Assessment:** Visual overview of wind conditions at a glance
- **Direction Analysis:** Track wind direction changes throughout the day
- **Peak Wind Identification:** Instantly spot the strongest wind hours for each day

#### Technical Implementation:

The wind forecast mode uses the same NWS hourly forecast data but processes it differently:
- Groups hourly data by day for display
- Maps wind direction to directional glyphs (N, NE, E, SE, S, SW, W, NW)
- Applies color coding based on wind speed thresholds
- Uses different glyph sets for light winds (<7mph) vs strong winds (≥7mph)
- Handles missing data gracefully with blank spaces
- Uses 96-hour data limit for comprehensive coverage

### Enhanced Daily Mode (v2.1)

The Enhanced Daily Mode (`-d`) provides a comprehensive 7-day forecast with detailed wind information, windchill/heat index calculations, and word-wrapped detailed forecasts. This mode is designed for users who need detailed weather information for comprehensive weekly planning.

#### Enhanced Daily Mode Features:

- **3-Line Display Per Day:** Each day shows summary line, day detailed forecast, and night detailed forecast
- **Wind Information:** Wind speed and direction with color coding (red for high wind ≥16mph)
- **Temperature Indices:** Windchill (≤50°F) and Heat Index (≥80°F) calculations when applicable
- **Precipitation Clarity:** Precipitation percentage with "Precip" label for clarity
- **Word Wrapping:** Detailed forecasts automatically wrap to terminal width
- **Smart Period Detection:** Automatically detects day vs night periods for single-period days
- **Consistent Styling:** All detailed forecast text uses configurable gray color
- **Interactive Mode:** Enters interactive mode after display (use -x to exit immediately)

#### Enhanced Daily Mode Display Format:

```
Sun: ☁ H:47°F 2 to 8mph SSW (36% Precip)
  Day: A chance of rain showers before 5am. Mostly cloudy, with a low around 47. 
       South southwest wind 2 to 6 mph. Chance of precipitation is 30%.
  Night: Mostly clear, with a low around 43. North wind around 3 mph.

Mon: ☀ H:62°F L:43°F 5mph ESE (10% Precip)
  Day: Mostly sunny. High near 62, with temperatures falling to around 60 in 
       the afternoon. East southeast wind around 5 mph.
  Night: Mostly clear, with a low around 43. North wind around 3 mph.
```

#### Enhanced Daily Mode Use Cases:

- **Comprehensive Planning:** Detailed weekly weather assessment for complex planning
- **Outdoor Activities:** Wind and temperature information for activity planning
- **Travel Planning:** Detailed forecasts for multi-day trips and events
- **Weather Analysis:** In-depth understanding of weather patterns and conditions
- **Professional Use:** Detailed weather information for work planning and scheduling

#### Technical Implementation:

The Enhanced Daily Mode uses advanced processing techniques:

- **Wind Speed Extraction:** Parses wind speed from NWS forecast data and applies color coding
- **Temperature Index Calculations:** Implements NWS formulas for windchill and heat index
- **Text Wrapping:** Uses `Format-TextWrap` function with terminal width detection
- **Period Detection:** Time-based logic to determine day vs night periods (6 PM to 6 AM = night)
- **Color Management:** Centralized `$detailedForecastColor` variable for consistent styling
- **Interactive Integration:** Full integration with interactive mode keyboard shortcuts

#### Text Wrapping Implementation:

The Enhanced Daily Mode implements sophisticated text wrapping to ensure detailed forecasts display properly across different terminal widths:

**Core Wrapping Function:**
- **Function:** `Format-TextWrap` (lines 644-683)
- **Algorithm:** Word-boundary splitting with intelligent line building
- **Width Calculation:** `$terminalWidth - $labelLength` to account for label space
- **Array Return:** Returns array of wrapped lines for multi-line display

**Wrapping Process:**
1. **Terminal Width Detection:** `$Host.UI.RawUI.WindowSize.Width`
2. **Label Length Calculation:** Accounts for "  Day: " (7 chars) and "  Night: " (9 chars)
3. **Text Processing:** Splits detailed forecast text on word boundaries
4. **Line Building:** Constructs lines that fit within calculated width
5. **Array Output:** Returns array of properly wrapped lines

**Indentation Strategy:**
- **First Line:** Uses label prefix ("  Day: " or "  Night: ")
- **Subsequent Lines:** Padded with spaces to align with text start
  - Day lines: 7-space indentation to align with "  Day: " text
  - Night lines: 9-space indentation to align with "  Night: " text
- **Visual Alignment:** Maintains consistent left margin for wrapped text

**Color Coding:**
- **Labels:** White color for "Day:" and "Night:" labels
- **Forecast Text:** Configurable gray color via `$detailedForecastColor` variable
- **Consistency:** All detailed forecast text uses same color scheme

**Terminal Width Handling:**
- **Dynamic Adaptation:** Automatically adjusts to current terminal width
- **Narrow Terminal Support:** Gracefully handles very narrow terminals
- **Word Boundary Respect:** Never breaks words mid-character
- **Overflow Prevention:** Ensures text never exceeds terminal boundaries

**Implementation Example:**
```powershell
# Get terminal width for text wrapping
$terminalWidth = $Host.UI.RawUI.WindowSize.Width

# Day detailed forecast with wrapping
$dayLabel = "  Day: "
$wrappedDayForecast = Format-TextWrap -Text $dayForecastText -Width ($terminalWidth - $dayLabel.Length)

Write-Host $dayLabel -ForegroundColor White -NoNewline
Write-Host $wrappedDayForecast[0] -ForegroundColor $detailedForecastColor
# Additional wrapped lines with proper indentation
for ($i = 1; $i -lt $wrappedDayForecast.Count; $i++) {
    Write-Host ("       " + $wrappedDayForecast[$i]) -ForegroundColor $detailedForecastColor
}
```

#### Color Coding System:

- **Wind Speed:** Red for high wind (≥16mph), default color for normal wind
- **Temperature:** Red for extreme temperatures (<33°F or >89°F)
- **Precipitation:** Red for high probability (>80%), yellow for medium (40-80%), default for low
- **Windchill:** Blue color when applicable (≤50°F and difference >1°F)
- **Heat Index:** Red color when applicable (≥80°F and difference >1°F)
- **Detailed Forecasts:** Configurable gray color (default: "Gray")

### Moon Phase Information (v2.1)

The moon phase feature provides astronomical moon phase information with visual emoji representation and next full moon date calculation. This feature enhances the weather display with lunar information that's useful for planning outdoor activities, understanding natural lighting conditions, and general astronomical awareness.

#### Moon Phase Features:

- **8 Moon Phases:** Complete lunar cycle representation with accurate phase names
  - **New Moon** (🌑): 0-12.5% of lunar cycle
  - **Waxing Crescent** (🌒): 12.5-25% of lunar cycle  
  - **First Quarter** (🌓): 25-37.5% of lunar cycle
  - **Waxing Gibbous** (🌔): 37.5-62.5% of lunar cycle
  - **Full Moon** (🌕): 62.5-75% of lunar cycle
  - **Waning Gibbous** (🌖): 75-87.5% of lunar cycle
  - **Last Quarter** (🌗): 87.5-93.75% of lunar cycle
  - **Waning Crescent** (🌘): 93.75-100% of lunar cycle

- **Astronomical Calculation:** Uses precise astronomical method with:
  - **Reference New Moon:** January 6, 2000 18:14 UTC (known astronomical event)
  - **Lunar Cycle:** 29.53058867 days (average synodic month)
  - **Phase Detection:** Simple percentage-based phase determination
  - **Next Full Moon:** Calculates next full moon date (occurs at ~14.77 days in cycle)

- **Visual Display:**
  - **Emoji Representation (default):** Each named phase displays the matching moon emoji
  - **Nerd Font mode:** When Advanced `useNerdFontGlyphs` is on, the glyph is taken from the 28-step weather-moon PUA cycle (`E38D`–`E3A8`) by phase fraction; phase **name** still uses the 8-band labels above
  - **Phase Name:** Full descriptive name of current moon phase
  - **Next Full Moon:** Shows "Next Full Moon: MM/DD/YYYY" only when not currently full moon
  - **Gray Color:** Displays in gray color for subtle integration
  - **Position:** Appears after sunset information in current conditions

#### Moon Phase Use Cases:

- **Outdoor Planning:** Understand natural lighting conditions for evening activities
- **Astronomical Awareness:** Track lunar cycle for astronomical observations
- **Activity Scheduling:** Plan moon-dependent activities (stargazing, photography, etc.)
- **Natural Lighting:** Assess available moonlight for outdoor activities
- **Lunar Calendar:** Track moon phases for personal or cultural reasons
- **Photography Planning:** Plan moon photography sessions and timing

#### Technical Implementation:

The moon phase calculation uses a simple but accurate astronomical method:

**Function:** `Get-MoonPhase`
**Location:** After `Get-SunriseSunset` function (around line 788)
**Algorithm:** Simple astronomical calculation with known reference point

**Mathematical Formula:**
```
Days Since Reference = (Current Date - Reference New Moon).TotalDays
Current Cycle Position = Days Since Reference % 29.53058867
Phase = Current Cycle Position / 29.53058867
```

**Phase Detection Logic:**
```powershell
if ($phase -lt 0.125) return "New Moon"
elseif ($phase -lt 0.25) return "Waxing Crescent"  
elseif ($phase -lt 0.375) return "First Quarter"
elseif ($phase -lt 0.625) return "Waxing Gibbous"
elseif ($phase -lt 0.75) return "Full Moon"
elseif ($phase -lt 0.875) return "Waning Gibbous"
elseif ($phase -lt 0.9375) return "Last Quarter"
else return "Waning Crescent"
```

**Next Full Moon Calculation:**
```powershell
$daysUntilNextFullMoon = (14.77 - $currentCycle) % $lunarCycle
if ($daysUntilNextFullMoon -le 0) {
    $daysUntilNextFullMoon += $lunarCycle
}
$nextFullMoonDate = $Date.AddDays($daysUntilNextFullMoon).ToString("MM/dd/yyyy")
```

**Display Integration:**
- **Function:** `Show-CurrentConditions` (line 1251-1257)
- **Parameters:** `MoonPhase`, `MoonEmoji`, `IsFullMoon`, `NextFullMoonDate`
- **Display Logic:** Shows moon phase info after sunset line in gray color
- **Conditional Display:** Only shows "Next Full Moon" when not currently full moon

**Data Flow:**
1. **Calculation:** `Get-MoonPhase` called in main script after sunrise/sunset calculation
2. **Storage:** Results stored in `$moonPhaseInfo` hashtable
3. **Passing:** Moon phase data passed to all `Show-CurrentConditions` calls
4. **Display:** Moon phase information rendered in current conditions section

**Error Handling:**
- **Graceful Degradation:** Missing moon phase data doesn't break display
- **Null Safety:** Handles missing or invalid date inputs
- **Fallback:** Returns empty values for invalid calculations

**Performance Considerations:**
- **Lightweight Calculation:** Simple arithmetic operations for fast execution
- **Single Calculation:** Moon phase calculated once per script run
- **Memory Efficient:** Minimal memory footprint for moon phase data
- **No External APIs:** No additional network requests required

#### Benefits:

- **Astronomical Accuracy:** Uses scientifically validated lunar cycle calculations
- **Visual Clarity:** Emoji representation makes moon phase instantly recognizable
- **Practical Utility:** Next full moon date helps with planning and scheduling
- **Seamless Integration:** Fits naturally into existing weather display
- **No Dependencies:** Self-contained calculation requiring no external services
- **Cultural Relevance:** Moon phases have cultural and practical significance worldwide

### Recent Enhancements (v2.8)
- **Single-line `Sun:` tracker (`Get-DayTrackingState`, `Format-DayTrackingDuration`):** Replaces separate `Sunrise:`/`Sunset:` lines (and terse `Sunrise-Sunset:`) with a 12-segment day/night progress meter (`■` cells: daytime gold sunrise → sunset, nighttime blue sunset → next sunrise, brighter leading cell; polar day/night fallback shows `MM/dd HH:mm` dates). Uses location-local minutes-of-day arithmetic to avoid UTC-midnight wraparound artifacts in Western/Eastern hemispheres. With Magic Hours (`-m`) enabled, text tints gold (`#f5b82e`) during active Golden Hour and blue (`#60a5fa`) during active Blue Hour (default text color otherwise). NF mode uses `sun.day` (`E30D`) / `sun.night` (`E32B`) endpoint glyphs.
- **Precipitation 2.0 (`Get-PrecipOutlook12h`, `Get-RainPeakColor`):** Replaces `Precipitation: X% chance` with a 12-hour segmented outlook using the same `■` cell glyph and Rain-page colors (`0%` dim unfilled `#4a4a4a`, `1–10%` White, `11–33%` Cyan, `34–44%` Green, `45–80%` Yellow, `81–100%` Red), followed by the trailing peak percentage colored by the same scale (without the word `chance`). Omitted when peak is `0%`.
- **Live wall-clock updates:** `Show-CurrentConditions` evaluates `Precipitation:`, `Sun:`, and Magic Hours from a single live location-local/UTC timestamp per render (sharing the Magic Hours evaluation between `Sun:` and Golden/Blue Hour rows), and callers (`Show-FullWeatherReport`, `Show-GfInteractiveTersePane`) pass `(Get-Date)` to `Get-SolarIrradianceSummary` and `-HourlyData` to `Show-CurrentConditions` so 1-minute interactive redraws stay current.
- **In-process `HttpClient` concurrency & cache hygiene:** Replaced `Start-Job` remoting with shared `HttpClient` helpers (`Get-GfHttpClient`, `Start-ApiTask`, `Wait-ApiTasks`, `Resolve-ApiTaskResult`, `Close-ApiTasks`, `Invoke-ApiHttpGet`) to prevent `0xc00000fd` stack overflows in long-running polling sessions, and isolated station observation caches per favorite.

### Recent Enhancements (v2.7)
- **Title wrapper styles completed:** Setting **2** submenu order **Pill** / **Fire** / **Lean** / **Digital** / **Bars** (`=== Title ===`) / **Simple** (`──┤`/`├──`) / **Standard** (`*** Title ***`); Fire/Lean/Digital keep `█` pads; titles render **bold**.
- **Config polish:** Setting-line NF icons use Default **secondary** color; labels/values stay on Default **text**. Locked `Update-GfAdvancedProfileFields` for NF/title-style (and other config settings) so concurrent session heartbeats cannot clobber saves; profile load retries torn reads; config modal falls back to in-memory profile instead of aborting with “Advanced profile missing.”
- **Boot status:** Advanced launch message shortened to `Loading GF Advanced...` (no location suffix).
- **Tab preview theme:** Section titles theme from the **loaded** favorite (`Get-GfWeatherThemeFavorite`) so Tab/Shift+Tab highlight moves without recoloring weather chrome to the preview target before settle.

### Recent Enhancements (v2.6)
- **Nerd Font glyphs (Advanced setting 2):** Opt-in `useNerdFontGlyphs` (default off) with `nerdFontTitleStyle` (`pill` / `fire` / `lean` / `digital` / `bars` / `simple` / `standard`). Cascadia Code NF / CaskaydiaCove PUA icons for conditions, 28-step moon, alerts/wildfire/precip/trends/wind, compact °F/°C, Magic/Irradiance/Updated prefixes, selectable title wrappers, Powerline location chips, and `-config` icons/toggles. Enable warns if no Cascadia/Caskaydia NF family is installed; terminal Font face must be set to Cascadia Code NF (or Mono NF). Default Colors wire into `-config` chrome (primary/secondary/text). Magic Hours sun glyph is Yellow/Blue by line. PUA display width forced to 1 cell in NF mode.

### Recent Enhancements (v2.5)
- **Small-fire filter (`-nosmallfire` / `-nsf`):** Hide wildfires ≤1 acre and fires with no reported acres (Size —) from terse/full output and `(N)` counts; filter runs in `Finalize-WildFireIncidentList` before InciWeb probes. Matches Forecast web **Filter Small Fires** (web edition keeps unknown acres unless changed separately).

### Recent Enhancements (v2.4)
- **WBGT (`-wbgt` / `-UseWbgt`):** Estimated outdoor wet-bulb globe temperature option aligned with the forecast web app.
- **Magic Hours (`-m` / `-magic`):** Golden/Blue hour lines in Current Conditions.
- **Wild Fire Info:** When NIFC WFIGS reports wildfires within the configured radius (default 50 mi; `-wf`/`-wildfire N`), a **Wild Fire Info** section appears after alerts (size, discovered time, estimated cost as `final (to-date)` when both differ, cause preferring `FireCauseGeneral` unless `Undetermined`, containment, behavior, relative mi/cardinal like NOAA stations, InciWeb + state map links). Terse one-liner for the largest fire: `Fire: NAME …ac ✅|…% …mi DIR (N)`. `-wf 0` disables. Stats wrap mid-section–aware. **Colors:** acres Default (<100) / Yellow (100–999) / Red (1k–99,999) / Magenta (≥100k); full-section name Yellow; Discovered default; Cost Yellow (≥$1M) / Red (≥$1B) / Magenta (≥$1T) (omit null/`$0`); Contained 0% Yellow / 100% Green; Behavior Magenta Extreme / Red Critical / Yellow Active; terse `Fire:` label Red.
- **NIFC 429 / quota cooldown:** Detect ArcGIS/HTTP rate limits; per-source `$script:wildfireCooldownUntil` (`wfigs`, `irwin`). Launch status **`Waiting to load wildfire data...`**, wait Retry-After, one retry. Auto-refresh skips a source during its cooldown and preserves the previous incident list when no source returns data (does not wipe to empty). Explicit NIFC `outFields` (not `*`).
- **Dual wildfire source (WFIGS + IRWIN):** WFIGS publication stalled for ~33 hours on 2026-08-16 (all layers frozen at one `ModifiedOnDateTime_dt`, `…_Last24h` empty), so sizes/containment went stale and new fires never appeared. Every fetch now also queries Esri Living Atlas `USA_Wildfires_v1/0` (IRWIN) and merges: WFIGS keeps cost/behavior/short description, IRWIN supplies current acres/containment/updated time, impact **Losses** (residences / other structures / injuries / fatalities when > 0), and any incidents WFIGS has not published. After merge, hide fully contained fires (`>= 100%`) whose `Updated` is **≥ 7 days** old. Either source alone still renders; the prior list is preserved only when both fail.
- **InciWeb robustness:** Try name slug and `-fire` variant; confirm via Views AJAX; negative probe cache TTL **60 minutes**; successful probes session-sticky. Probe HTML bodies discarded after validation. `-Verbose` keeps wildfire status lines on-screen (no Clear-Host).
- **Memory (interactive):** 1-hour stale gate on 7-day observation history re-fetch (`$script:OBSERVATIONS_STALE_SECONDS`); trim retained hourly (≤96 periods + used fields), forecast periods, and alert properties; `Clear-LargeTransientMemory` after heavy observation/NOAA/wildfire work.

### Recent Enhancements (v2.3)

- **TerseAlert Mode (`-ta` / `-tersealert`):** Terse-like view; when alerts are active, interactive mode alternates every 20s with a full alerts list (**A** toggles immediately and resets the timer). With `-x`, prints terse then full alerts in sequence.
- **Alerts Mode (`-a` / `-alerts`):** Alerts-only display with location in the header; green empty message when none are active.
- **Interactive Hotkeys:** **A** switches to alerts-only (or toggles TerseAlert panes while in TerseAlert); **Shift+T** switches to TerseAlert (case-sensitive `KeyChar` so Shift+T is not swallowed by classic **T**); Advanced **Tab**/**Shift+Tab** wrap favorites with an 800ms settle before load (closed location bar force-shown during preview, hidden again on settle; weather titles stay on loaded-favorite colors during preview). Hotkeys only — not shown on the control bar.

### Recent Enhancements (v2.2)

- **Unknown CLI Options:** Unrecognized switches (e.g. accidental `-c`) print a yellow warning and are ignored instead of failing parameter binding; known options unchanged.
- **NWS Test Alert Suppression:** Filters test/monitoring-only alerts to match `forecast/js/display.js` (`isSuppressedAlert` / `getDisplayableAlerts`).
- **Alert Header Prefix:** Current conditions title shows `⚠️` when displayable alerts exist and `🌡` when an active heat alert is in effect (matches web `displayCurrentConditions`).
- **Alert Display Robustness:** Treats `features` as an array when JSON deserializes a lone feature; shows the alerts section only for displayable alerts; skips malformed entries with verbose logging.

### Recent Enhancements (v2.1)

- **Moon Phase Information:** Added astronomical moon phase calculation with emoji display and next full moon date
- **Rain Forecast Mode:** Added visual sparkline representation of rain likelihood over 96 hours
- **Wind Forecast Mode:** Added visual directional glyph representation of wind patterns over 96 hours
- **Observations Mode:** Added historical weather observations display for the last 7 days with daily aggregates
- **Interactive Integration:** Rain, wind, and observations modes now fully integrated into interactive mode
- **Enhanced Color Coding:** Implemented color-coded sparklines for rain probability and wind speed visualization
- **Peak Wind Highlighting:** Added visual feedback mechanism that inverts colors for peak wind hours
- **Extended Forecast Coverage:** Both rain and wind modes use 96-hour data instead of standard 12-hour limit
- **Improved Visual Design:** Better sparkline characters and directional glyphs that don't interfere with each other
- **Auto-Refresh Functionality:** Weather data automatically refreshes every 5 minutes in interactive mode
- **Auto-Update Toggle:** Added 'U' key to toggle automatic updates on/off during interactive mode
- **Command Line Control:** Added `-u` flag to start with automatic updates disabled
- **Manual Refresh Control:** Added 'G' key for manual data refresh while preserving current view mode
- **Temperature Trend Indicators:** Time-aligned next-hour comparison; when observation diverges from grid by ≥2°F, uses grid hour-to-hour direction; 1°F threshold; `temperatureTrend` fallback for small changes
- **Display Title Optimization:** Hourly, 7-Day Summary, Rain Outlook, and Wind Outlook sections now use as many words from city names as fit within 20 characters (default, configurable) to prevent title wrapping and maintain consistent formatting across all display modes. Example: "Salt Lake City" (16 chars) displays fully, "Portland International Airport" (31 chars) becomes "Portland" (8 chars)
- **Update Consistency Fix:** Fixed `Update-WeatherData` to use URLs directly from Points API response (same as initial load) and removed timeout-based `Wait-Job` to match initial load behavior, ensuring consistent behavior between initial load and refresh operations
- **Dynamic Period Names:** Forecast sections now use actual NWS period names instead of hardcoded labels
- **NWS Resources Links:** Added clickable links to official NWS resources with custom display text
- **Control Bar Toggle:** Added command line flag and interactive key to hide/show control bar
- **Observations Pagination:** Added automatic pagination support for observations data prefetch in full mode, ensuring all observation pages are fetched (up to 50 pages maximum for safety)
- **Dynamic Loading Messages:** Implemented progressive loading messages that update during data fetching: "Geocoding ($Location)...", "Loading $location Forecast...", and "Loading $location Hourly..." with automatic screen clearing
- **Precipitation Conversion Fix:** Corrected precipitation conversion from millimeters to inches (using factor 0.0393701) for accurate display in both PowerShell and web editions
- **Screen Clearing Improvements:** Enhanced screen clearing to remove loading messages before displaying data, and fixed "Waiting for preloaded data..." message persistence issue
- **Observations Display Polish:** Removed empty line above Observations modal title for consistent formatting with other modals
- **NOAA Resources Integration:** Added conditional NOAA tide station resources display when a station is found within 100 miles of the location. Displays NOAA Station information (name, clickable station ID link, coordinates) and NOAA Resources links (Tide Prediction, Datums, Water Levels if supported). Uses known stations list for efficient lookup and Haversine distance calculation for proximity verification
- **NOAA Tide Predictions Enhancement:** Improved tide prediction fetching to automatically retrieve adjacent days (yesterday and tomorrow) when today's predictions don't include a "last" or "next" tide, ensuring complete tide information is always available regardless of time of day
- **Hour Label Color Coding:** Hour labels in the hourly forecast are now colored yellow when the majority of that hour is during daytime (determined by checking if the hour midpoint falls between sunrise and sunset), making it easier to quickly distinguish daytime vs nighttime hours at a glance. Applies to both the hourly forecast in the main modal and the dedicated hourly modal.
- **Comprehensive Documentation:** Updated README and project documentation
- **Solar Irradiance Display:** Clear-sky GHI (W/m²) at current time plus peak at solar noon with time, after Sunset in white, shown in both full and terse modes

### Solar Irradiance (v2.1)

The solar irradiance feature displays estimated clear-sky global horizontal irradiance (GHI) in W/m² at the current wall-clock time for the location, plus the peak GHI at the location's solar noon and the time of solar noon. It appears after the `Sun:` tracker line in the current conditions section (full mode and terse mode).

#### Solar Irradiance Features:

- **Display Format:** "Irradiance: XW/m² [YW/m² @ HH:mm]" in default text color (X = current GHI, Y = peak at solar noon, HH:mm = solar noon local time), shown after `Sun: ...` and before `Moon Phase: ...`. With Nerd Font glyphs on, prefixed with tachometer `` (`prefix.irradiance` / `F0E4`).
- **Units:** Watts per square meter (W/m²), integer
- **Scope:** Full mode, terse mode, and after manual/auto refresh and 1-minute interactive redraws
- **Terse Mode:** Uses the same `Sun:`, `Precipitation:`, and `Irradiance:` lines as full mode; terse layout saves vertical space by omitting the Dew Point line.

#### Technical Implementation:

**Function:** `Get-SolarIrradiance`  
**Location:** After `Get-SunriseSunset` (around line 1938)

**Parameters:**
- `[double]$Latitude` – Location latitude
- `[double]$Longitude` – Location longitude
- `[DateTime]$Date` – Time for which to compute irradiance (interpreted as UTC via `$Date.ToUniversalTime()`)
- `[string]$TimeZoneId` – IANA or Windows time zone ID (used by callers for context; calculation uses UTC)

**Algorithm:**
1. **Date/UTC:** `$utcNow = $Date.ToUniversalTime()`; date-only and `$dayOfYear` from UTC date.
2. **NOAA solar math (same as sunrise/sunset):**
   - Fractional year: `γ = 2π × (dayOfYear - 1) / 365`
   - Equation of time (minutes): NOAA series in γ
   - Solar declination (radians): NOAA series in γ
   - Solar noon (minutes from UTC midnight): `720 - 4×Longitude - equationOfTime`
3. **Hour angle:** `utcMinutesFromMidnight = hour×60 + minute + second/60`; `H_deg = (utcMinutesFromMidnight - solarNoonUtcMin) / 4` (15° per hour from solar noon).
4. **Solar zenith:** `cos(θ) = sin(lat)·sin(δ) + cos(lat)·cos(δ)·cos(H_rad)`. Clamp inputs to [-1,1] for safety.
5. **Irradiance:** If `cos(θ) ≤ 0` (sun below horizon), return 0. Otherwise `GHI = 1000 × cos(θ)` (simple clear-sky model; max ~1000 W/m² at zenith). Return `[Math]::Round(GHI)`.

**Helper:** `Get-SolarNoonForDate` (after `Get-SolarIrradiance`) returns solar noon in UTC and local time for a given date using the same NOAA solar math; used to compute peak irradiance at solar noon and the display time.

**Display Integration:**
- **Show-CurrentConditions:** Optional parameters `[string]$SolarIrradiance = $null` and `[object]$HourlyData = $null`. When non-null, after the `Sun:` tracker line: `Write-GfHost "$(Get-GfGlyph 'prefix.irradiance')Irradiance: $SolarIrradiance"` with default text color.
- **Show-FullWeatherReport:** Computes `$solarStr` using live `(Get-Date)` wall-clock time via `Get-SolarIrradianceSummary` and passes `-SolarIrradiance $solarStr -HourlyData $HourlyData` to `Show-CurrentConditions`.
- **Terse mode:** `Show-GfInteractiveTersePane` likewise computes `$solarStr` with `(Get-Date)` and passes `-HourlyData $script:hourlyData` (terse keeps `Sun:`, `Precipitation:`, and `Irradiance:`, omitting Dew Point).

**Edge Cases:**
- **Polar night:** Sun never rises → GHI = 0 → "Irradiance: 0W/m2 [Peak 0W/m2 @ ...]" if solar were shown (full mode shows it).
- **Polar day:** Sun never sets → calculation still varies by hour angle; valid GHI returned.
- **Missing coords/timezone/DateTime:** Callers skip irradiance and pass `$null` for `SolarIrradiance`.

**Data Flow:**
1. Main/refresh code keeps Lat, Lon, TimeZone, and hourly forecast data (`$HourlyData` / `$script:hourlyData`).
2. Full and terse reports: compute `$solarStr` with live `(Get-Date)` when coords/timezone are present and pass `-SolarIrradiance $solarStr -HourlyData ...` to `Show-CurrentConditions`.
3. Interactive 1-minute redraws re-invoke the current view so `Sun:`, `Precipitation:`, `Irradiance:`, and Magic Hours update against live wall-clock time.

**Notes:**
- NWS API does not provide irradiance; this is a clear-sky estimate only (no clouds, aerosols, or observed sky condition).
- Formula `1000 × cos(zenith)` approximates typical clear-sky GHI; real conditions vary.

### Observed Current Conditions

Current Conditions prefer the nearest NWS station’s **latest observation** when it is fresh; otherwise they use the hourly forecast grid (`periods[0]`). The hourly table always stays forecast-based.

#### Data flow

1. **Station lookup:** `/points/{lat},{lon}/stations` returns nearby stations; nearest `stationId` is cached per location for 24 hours in `%LOCALAPPDATA%\gf\station-cache.json`.
2. **Latest observation:** `GET /stations/{stationId}/observations/latest` returns one GeoJSON feature.
3. **Merge:** `Parse-LatestObservation` + merge into current conditions when observation has temperature and `timestamp` is within ~2 hours.
4. **Fallback:** Hourly `periods[0]` when observation is missing, stale, or has no temperature.

#### Two-tier refresh

Forecast data is fresh for **5 minutes** after a full load (`$script:dataFetchTime`).

| Trigger | Forecast fresh | Forecast stale |
|---------|----------------|----------------|
| **G** key | `Update-CurrentObservationOnly` | `Update-WeatherData` (full) |
| Auto-refresh (5 min) | Same logic | Full refetch |

Light refresh updates current conditions from the station but does **not** reset `$script:dataFetchTime`.

#### Updated line

`Write-UpdatedConditionsLine` / `Get-UpdatedConditionsLineText` formats:

```
Updated: just now [NWS: 24 minutes ago]
```

- **First segment:** age from `$script:dataFetchTime` (last full fetch / cache `fetchedAt`). In Advanced multi-session mode this tracks the **shared** cache stamp for every client.
- **`[NWS: …]`:** Only when `$script:usesObservation` is true; age from observation UTC (`$script:currentObservationTime`), not system-local misinterpretation of location wall-clock. Clamped so it is never shown newer than the Updated fetch age.
- Interactive mode re-ages in place once per minute; `-x` prints absolute location-local times with timezone abbreviation.
#### Temperature trend

`Get-TemperatureTrend` time-aligns hourly periods to the observation timestamp (or now for grid-only mode), then:

1. Compare current temp to the next hourly period (1°F threshold for rising/falling).
2. When observation drives current conditions and obs diverges from the aligned grid hour by **≥ 2°F**, use **grid hour-to-hour** direction (`gridNow` → `gridNext`) instead of obs → `gridNext`.
3. For smaller changes, fall back to the hourly period’s `temperatureTrend` when present; otherwise **steady**.

Matches the forecast web app (`resolveTemperatureTrend` in `forecast/js/utils.js`).

### Auto-Refresh Technical Implementation

The auto-refresh functionality provides seamless data updates in interactive mode:

#### Key Components:
- **Timer Tracking:** Uses `$dataFetchTime` to track when data was last fetched
- **Staleness Detection:** Checks if current time exceeds 5-minute threshold (`$dataStaleThreshold = 300`)
- **Refresh Function:** `Update-WeatherData` re-fetches all API endpoints and updates global variables; `Update-CurrentObservationOnly` fetches only `observations/latest` when forecast is still fresh
- **View Preservation:** Maintains current display mode (hourly/daily/terse/rain/wind/full) during refresh
- **Error Handling:** Graceful fallback to existing data if refresh fails

#### Implementation Details:
- **Automatic Refresh:** Triggered in interactive loop when data is stale **and** this session is the location leader (Advanced); followers re-read `weatherCache` instead of calling APIs
- **Manual Refresh:** 'G' key — leader fetches (light obs or full); follower re-reads shared cache and redraws
- **Data Consistency:** All weather variables updated atomically to prevent partial updates; leader writes `weatherCache` after successful refresh
- **User Feedback:** Visual indicators show refresh status and completion
- **Performance:** Reuses existing API job infrastructure for consistent behavior; multi-window sessions share one API owner per location

#### Benefits:
- **Always Current:** Weather data never becomes outdated during long interactive sessions
- **Seamless Experience:** Users don't need to restart the script to get fresh data
- **Flexible Control:** Manual refresh available for immediate updates when needed
- **View Continuity:** Current display mode preserved across refreshes
- **User Control:** Toggle auto-updates on/off as needed with 'U' key
- **Battery Friendly:** Disable auto-updates to save battery on mobile devices
- **Network Conscious:** Turn off auto-updates when on limited data connections
- **Wildfire soft-fail:** Full refresh still updates weather if NIFC is rate-limited; prior wildfire list is preserved and NIFC is retried after cooldown on a later refresh

### Auto-Update Toggle Feature (v2.1)

The auto-update toggle provides users with control over automatic data refreshing:

#### Key Features:
- **Toggle Control:** Press 'U' key to toggle automatic updates on/off
- **Visual Feedback:** Clear status messages show current auto-update state
- **Timer Reset:** When re-enabling updates, the refresh timer resets to current time
- **Command Line Option:** Use `-u` flag to start with auto-updates disabled
- **State Preservation:** Current display mode maintained when toggling updates

#### Implementation Details:
- **Status Display:** Green text for "Automatic Updates Enabled", Yellow for "Automatic Updates Disabled"
- **Timer Management:** `$dataFetchTime` reset when re-enabling to prevent immediate refresh
- **Conditional Logic:** Auto-refresh only occurs when `$autoUpdateEnabled` is true
- **User Feedback:** 800ms status message display with appropriate color coding
- **Mode Continuity:** Current view (hourly/daily/terse/rain/wind/full) preserved during toggle

#### Use Cases:
- **Battery Conservation:** Disable auto-updates on mobile devices to save battery
- **Data Usage Control:** Turn off updates when on limited data connections
- **Manual Control:** Users who prefer to manually refresh data only when needed
- **Network Issues:** Disable updates when experiencing network connectivity problems
- **Focused Sessions:** Turn off updates during focused work sessions to avoid interruptions

### NWS Resources Links Feature (v2.1)

The NWS Resources feature provides direct access to official National Weather Service resources through clickable links in the Location Information section.

#### Key Features:

- **Custom Link Text:** Displays "Forecast" and "Radar" instead of full URLs
- **ANSI Escape Sequences:** Uses modern terminal hyperlink support for clickable links
- **Dynamic Radar Station:** Automatically determines the appropriate radar station for the location
- **Fallback Support:** Includes fallback display for terminals that don't support ANSI sequences

#### Technical Implementation:

**Data Extraction:**
- **Radar Station ID:** Extracted from `$pointsData.properties.radarStation` in NWS points API response
- **Location Coordinates:** Uses existing latitude and longitude variables
- **Auto-Refresh Support:** Radar station preserved during data refresh operations

**Link Construction:**
- **Forecast Link:** `https://forecast.weather.gov/MapClick.php?lat={lat}&lon={lon}`
- **Graph Link:** `https://forecast.weather.gov/MapClick.php?lat={lat}&lon={lon}&unit=0&lg=english&FcstType=graphical`
- **Radar Link:** `https://radar.weather.gov/ridge/standard/{RADAR_STATION}_loop.gif`
- **Display Format:** "NWS Resources: Forecast | Graph | Radar"

**ANSI Escape Sequence Format:**
```powershell
# Forecast link
$forecastUrl = "https://forecast.weather.gov/MapClick.php?lat=$lat&lon=$lon"
Write-Host "`e]8;;$forecastUrl`e\Forecast`e]8;;`e\" -ForegroundColor Cyan -NoNewline

# Graph link
$graphUrl = "https://forecast.weather.gov/MapClick.php?lat=$lat&lon=$lon&unit=0&lg=english&FcstType=graphical"
Write-Host "`e]8;;$graphUrl`e\Graph`e]8;;`e\" -ForegroundColor Cyan -NoNewline

# Radar link  
$radarUrl = "https://radar.weather.gov/ridge/standard/${radarStation}_loop.gif"
Write-Host "`e]8;;$radarUrl`e\Radar`e]8;;`e\" -ForegroundColor Cyan
```

**Function Updates:**
- **Show-LocationInfo:** Added `[string]$RadarStation` parameter
- **Show-FullWeatherReport:** Added `[string]$RadarStation` parameter
- **Update-WeatherData:** Added radar station extraction and preservation

**Terminal Compatibility:**
- **Supported:** Windows Terminal, PowerShell 7+, VS Code integrated terminal, most modern terminals
- **Fallback:** Full URLs displayed for terminals without ANSI support
- **Visual Feedback:** Links appear underlined and clickable in supported terminals

#### Benefits:

- **Direct Access:** One-click access to official NWS forecast and radar pages
- **Location-Specific:** Radar link automatically uses the correct local radar station
- **Clean Interface:** Custom text instead of long URLs improves readability
- **Modern UX:** Clickable links provide modern terminal experience
- **Official Sources:** Links directly to authoritative NWS resources

#### Use Cases:

- **Quick Forecast Check:** Click "Forecast" to view detailed NWS forecast page
- **Graphical Analysis:** Click "Graph" to view detailed graphical forecast with charts and graphs
- **Radar Analysis:** Click "Radar" to view current radar imagery for the area
- **Weather Planning:** Access official NWS resources for detailed weather analysis
- **Professional Use:** Direct access to authoritative weather information sources

### NOAA Resources Feature (v2.1)

The NOAA Resources feature provides conditional access to NOAA tide station information and resources when a tide station is found within 100 miles of the location.

#### Key Features:

- **Conditional Display:** Only appears when a NOAA tide station is found within 100 miles (or when `-Noaa` parameter is used)
- **Station Information:** Displays station name, clickable station ID link, distance, and cardinal direction
- **Resource Links:** Provides direct access to Tide Prediction, Datums, and Water Levels (if supported)
- **API-Based Lookup:** Uses official NOAA CO-OPS Metadata API for comprehensive station coverage
- **Distance Calculation:** Uses Haversine formula for accurate great-circle distance calculation
- **Station Override:** `-Noaa` parameter allows specifying a station ID directly, bypassing distance limits

#### Technical Implementation:

**Station Discovery:**
- **NOAA CO-OPS Metadata API:** Uses official NOAA API to fetch all available tide stations
- **API Endpoint:** `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations.json`
- **Distance Calculation:** Haversine formula calculates great-circle distance between location and all stations
- **Proximity Threshold:** 100-mile radius for station inclusion (when using automatic selection)
- **Station Selection:** Returns closest station within threshold (or specified station when using `-Noaa` parameter)
- **Dynamic Lookup:** No hardcoded station list - searches all available NOAA stations in real-time
- **Station Override:** `-Noaa` parameter allows direct station ID specification, bypassing distance limits and automatic selection

**Display Format:**
- **NOAA Station Line:** "NOAA Station: {Name} ({StationID}) {Distance}mi {Direction}"
  - Station ID is clickable link to station homepage
  - Format: `https://tidesandcurrents.noaa.gov/stationhome.html?id={stationId}`
  - Distance is displayed in miles (e.g., "5.63mi")
  - Direction is cardinal direction from weather location to station (e.g., "N", "NE", "SW")
- **NOAA Resources Line:** "NOAA Resources: Tide Prediction | Datums | Water Levels"
  - Tide Prediction: `https://tidesandcurrents.noaa.gov/noaatidepredictions.html?id={stationId}`
  - Datums: `https://tidesandcurrents.noaa.gov/datums.html?id={stationId}`
  - Water Levels: `https://tidesandcurrents.noaa.gov/waterlevels.html?id={stationId}` (only if supported)
- **Tides Line:** "Tides: Last[↑/↓]: {Height}ft@{Time} Next[↑/↓]: {Height}ft@{Time}"
  - Displays last and next high/low tide predictions
  - Format: Height in feet (2 decimal places), time in HHmm format (24-hour)
  - Arrows indicate tide type: ↑ for high tide, ↓ for low tide
  - "Tides:" label in default color, rest of line in gray
  - Shows only available tides (last only, next only, or both if available)
  - **Adjacent Day Fetching:** Automatically fetches tomorrow's predictions if no "next" tide found for today, and yesterday's predictions if no "last" tide found for today, ensuring complete tide information is always available

**Functions:**
- **Get-NoaaTideStation:** Fetches all stations from NOAA API, calculates distances, and returns closest within 100 miles
- **Get-NoaaTideStationById:** Fetches a specific station by ID, calculates distance from location, and returns station information (used when `-Noaa` parameter is specified)
- **Get-DistanceMiles:** Calculates Haversine distance between two coordinates
- **Get-Bearing:** Calculates bearing (direction) from location to station in degrees (0-360)
- **Get-CardinalDirection:** Converts bearing degrees to cardinal direction (N, NE, E, etc.)
- **Get-NoaaTidePredictionsForDate:** Fetches tide predictions for a specific date (today, YYYYMMDD format)
- **Get-NoaaTidePredictions:** Fetches today's tide predictions and automatically fetches adjacent days when needed:
  - If no "next" tide found for today, fetches tomorrow's predictions and selects earliest future tide
  - If no "last" tide found for today, fetches yesterday's predictions and selects latest past tide
- **Convert-NoaaTidePredictions:** Processes tide prediction data to find last and next high/low tides
- **Show-LocationInfo:** Conditionally displays NOAA Station, Resources, and Tides lines (checks for `-Noaa` parameter to override station selection)

**API Integration:**
- **Stations Endpoint:** `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations.json`
  - Method: GET request to fetch all available tide stations
  - Response Format: JSON with stations array containing id, name, lat, lng fields
  - Coverage: All NOAA tide stations (typically 300+ stations)
- **Tide Predictions Endpoint:** `https://api.tidesandcurrents.noaa.gov/api/prod/datagetter`
  - Parameters: `product=predictions&datum=mllw&station={stationId}&date={date}&interval=hilo&format=json&units=english&time_zone=lst_ldt`
  - Date Format: "today" or "YYYYMMDD" (e.g., "20250127")
  - Response Format: JSON with predictions array containing t (time), v (value/height), type (H/L) fields
  - **Adjacent Day Support:** Automatically fetches tomorrow's predictions when no "next" tide available, and yesterday's predictions when no "last" tide available
- **Products Endpoint:** `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{stationId}/products.json`
  - Used to check if station supports water level data
- **No Authentication Required:** All endpoints are public API endpoints

#### Benefits:

- **Tide Information:** Direct access to NOAA tide predictions for coastal locations
- **Complete Tide Data:** Always shows last and next tide predictions by automatically fetching adjacent days when needed
- **Station Details:** Quick access to station metadata and datums information
- **Water Level Data:** Access to historical and real-time water level data when available
- **Automatic Detection:** No manual station lookup required
- **Official Sources:** Links directly to authoritative NOAA resources
- **Reliable Display:** No missing tide information at day boundaries (end of day or beginning of day)

#### Use Cases:

- **Coastal Planning:** Access tide predictions for beach activities and boating
- **Tide Timing:** Always know the last and next high/low tides, even at day boundaries
- **Water Level Monitoring:** Check water levels for flood planning and navigation
- **Station Information:** View station coordinates and metadata for reference
- **Marine Activities:** Plan activities based on tide and water level conditions
- **24/7 Availability:** Complete tide information available at any time of day
- **Specific Station Access:** Use `-Noaa` parameter to access stations beyond 100 miles or specific stations of interest
- **Station Override:** Override automatic station selection when you know the exact station ID you want to use

### Control Bar Toggle Feature (v2.1)

The Control Bar Toggle feature provides users with the ability to hide the interactive control bar for a cleaner display experience.

#### Key Features:

- **Command Line Control:** Start with control bar hidden using `-b` or `-NoBar` flag
- **Interactive Toggle:** Use 'B' key during interactive mode to toggle control bar on/off
- **State Persistence:** Control bar state is maintained across mode changes and data refreshes
- **Status Feedback:** Visual confirmation when toggling control bar state

#### Technical Implementation:

**Command Line Parameter:**
```powershell
[Alias('b')]
[switch]$NoBar
```

**State Management:**
```powershell
# Initialize control bar visibility (can be toggled with 'b' key)
$script:showControlBar = -not $NoBar.IsPresent
```

**Control Function Modification:**
```powershell
function Show-InteractiveControls {
    # Don't show controls if bar is hidden
    if (-not $script:showControlBar) {
        return
    }
    # ... existing control bar display code ...
}
```

**Interactive Toggle Handler:**
```powershell
'b' { # B key - Toggle control bar
    $script:showControlBar = -not $script:showControlBar
    # Show status message and re-render current view
}
```

#### Benefits:

- **Cleaner Display:** Hide control bar for distraction-free weather viewing
- **Flexible Usage:** Toggle on/off as needed during interactive sessions
- **State Persistence:** Control bar setting maintained across all mode changes
- **User Control:** Both command line and interactive control options

#### Use Cases:

- **Clean Screenshots:** Hide control bar for cleaner weather display captures
- **Distraction-Free Viewing:** Focus on weather data without interface clutter
- **Presentation Mode:** Hide controls when displaying weather information to others
- **Custom Workflows:** Start with hidden bar and toggle as needed

### Observations Mode (v2.1)

The observations mode (`-o` or `-observations`) provides historical weather data from the National Weather Service observation stations API. This mode displays daily aggregates of weather conditions for the last 7 days, showing only days that have actual observation data available.

#### Observations Mode Features:

- **Historical Data:** Shows weather observations from the last 7 days
- **Daily Aggregates:** Displays high/low temperatures, average and maximum wind speeds, wind direction, humidity, total precipitation, and general conditions
- **Barometric Pressure:** Displays sea-level pressure in inHg for each day (after wind), with color coding: low (Cyan), normal (White), high (Yellow), extreme (Alert)
- **Cloud Summary:** When the station provides cloud layers data, "Clouds:" is shown on the same line as Conditions (label white, data gray). Codes: SKC (clear), FEW (few), SCT (scattered), BKN (broken), OVC (overcast), VV (vertical visibility; sky obscured). Omitted when not available
- **Moon Phase Information:** Includes moon phase emoji and information for each day
- **Windchill/Heat Index:** Calculates and displays windchill (≤50°F) and heat index (≥80°F) when applicable
- **Data Filtering:** Only displays days that have actual observation data (skips days with no data)
- **Color Coding:** Uses the same color coding rules as other modes (temperature, wind speed, etc.)
- **Interactive Mode:** Enters interactive mode after display (use -x to exit immediately)
- **Timezone Conversion:** Observations are converted from UTC to local timezone before grouping by date

#### Observations Mode Use Cases:

- **Weather Review:** Review recent weather patterns and conditions
- **Historical Analysis:** Analyze weather trends over the past week
- **Activity Planning:** Understand recent weather conditions for planning future activities
- **Data Verification:** Verify forecast accuracy by comparing to actual observations
- **Pattern Recognition:** Identify weather patterns and trends

#### Technical Implementation:

The observations mode uses a multi-step process to fetch and process historical weather data:

**Data Fetching:**
1. **Observation Stations Lookup:** Uses the NWS points API to get observation stations for the location
2. **Station Selection:** Selects the first available observation station
3. **Time Range Calculation:** Calculates time range for last 7 days (from 7 days ago to current time)
4. **Observations API Call:** Fetches observations from the NWS observation stations API with a limit of 500 observations
5. **Pagination Support:** Automatically handles pagination to fetch all available observation pages (up to 50 pages maximum for safety)

**Data Processing:**
1. **Timezone Conversion:** Converts observation timestamps from UTC to local timezone using `Get-ResolvedTimeZoneInfo`
2. **Date Grouping:** Groups observations by local date (yyyy-MM-dd format)
3. **Daily Aggregation:** Calculates daily aggregates for each day:
   - **High Temperature:** Maximum temperature for the day
   - **Low Temperature:** Minimum temperature for the day
   - **Average Wind Speed:** Average wind speed for the day
   - **Maximum Wind Speed:** Maximum wind speed for the day
   - **Wind Direction:** Average wind direction for the day (converted to cardinal direction)
   - **Average Humidity:** Average relative humidity for the day
   - **Total Precipitation:** Sum of all precipitation values for the day, converted from millimeters to inches (handles multiple time periods: last hour, last 3 hours, last 6 hours)
   - **Conditions:** Most common weather condition description for the day

**Display Format:**
- **Day Name and Date:** Day of week and date (e.g., "Thursday (11/06)")
- **High/Low Temperatures:** Maximum and minimum temperatures with color coding
- **Wind Information:** Maximum wind speed (and average if different), with cardinal direction
- **Precipitation:** Total precipitation for the day (if any)
- **Humidity:** Average relative humidity percentage
- **Conditions:** Most common weather condition description with moon phase emoji
- **Windchill/Heat Index:** Calculated and displayed when applicable

**Function Location:**
- **Get-NWSObservations:** Lines 279-511 - Fetches and processes observation data
- **Show-Observations:** Lines 2309-2450 - Displays observation data
- **Get-CardinalDirection:** Lines 2274-2281 - Converts wind direction degrees to cardinal directions

**Timezone Handling:**
- **UTC to Local Conversion:** Observation timestamps are parsed as `DateTimeOffset` and converted to local timezone
- **Date Matching:** Both observation dates and expected dates use the same timezone for accurate matching
- **Date Range:** Uses local timezone for calculating the 7-day date range

**Data Filtering:**
- **Empty Data Filtering:** Days with no actual data (all null values) are filtered out before display
- **Conditional Display:** Only days with at least one data point (temperature, wind speed, or humidity) are shown

**Error Handling:**
- **Graceful Degradation:** Missing observation data doesn't break the display
- **Null Safety:** Handles missing or invalid observation timestamps
- **API Failures:** Returns null if API calls fail, with verbose error logging
- **Loading States:** Prevents multiple simultaneous API calls with loading flag

**Performance Considerations:**
- **History stale window:** `$script:OBSERVATIONS_STALE_SECONDS` (**3600** / 1 hour). `Update-WeatherData` skips the 7-day observation pagination re-fetch while `$script:observationsData` is present and `$script:observationsLastFetchTime` is within that window. Latest observation (`observations/latest`) still refreshes with weather. First load / preload / `-o` always fetch when history is missing.
- **API Limit:** Uses limit=500 to fetch up to 500 observations per request (documented; pagination still walks `pagination.next` up to 50 pages)
- **Pagination Handling:** Automatically fetches all pages of observation data (up to 50 pages maximum) to ensure complete data collection
- **Efficient Grouping:** Groups observations by date using hashtable for O(1) lookups
- **Single Calculation:** Daily aggregates calculated once per day
- **Memory Efficient:** Retained form is daily aggregates (~7 hashtables), not raw FeatureCollections; raw pages/JSON nulled after `Convert-ObservationsData` with optional `Clear-LargeTransientMemory -ForceCollect`
- **Precipitation Conversion:** Accurately converts precipitation from millimeters (NWS API standard) to inches using conversion factor 0.0393701 (1 mm = 0.0393701 inches)

**Integration Points:**
- **Command Line:** `-o` or `-observations` flag triggers observations mode
- **Interactive Mode:** 'O' key switches to observations mode
- **Control Bar:** Shows "Observations" with 'O' highlighted as trigger key
- **Auto-Refresh / G:** Weather refresh does **not** re-pull 7-day history more often than the 1-hour stale window; open Observations uses whatever is already loaded (or preload)

**API Endpoints:**
- **Observation Stations:** `/points/{lat},{lon}/stations` - Get available observation stations
- **Observations:** `/stations/{stationId}/observations?start={startTime}&end={endTime}&limit=500` - Get historical observations (with automatic pagination support)

**Benefits:**
- **Historical Context:** Provides actual observed weather data, not forecasts
- **Data Accuracy:** Uses official NWS observation station data
- **Comprehensive Coverage:** Shows up to 7 days of historical data
- **User-Friendly:** Only displays days with actual data available
- **Consistent Format:** Uses same display format as other modes for familiarity

### Future Enhancements

Potential improvements could include:
- Support for international locations (would require different weather APIs)
- Additional weather data points if they become available in the NWS API
- Integration with other weather services for missing data points
- Enhanced alert filtering and categorization
- Additional display modes for specific use cases
- Export functionality for weather data
- Integration with calendar/scheduling applications
- Interactive rain forecast mode with scrolling capabilities
- Additional sparkline visualizations for other weather metrics (temperature, wind, etc.)

## Wind Chill and Heat Index Calculations

The script includes sophisticated wind chill and heat index calculations using official NWS formulas to provide accurate "feels like" temperature information.

### Wind Chill Calculation

**Function:** `Get-WindChill`
**Formula:** NWS Wind Chill Formula
**Conditions:** Only calculated when temperature ≤ 50°F and wind speed ≥ 3 mph
**Display:** Blue color when difference > 1°F from actual temperature

**Mathematical Formula:**
```
Wind Chill = 35.74 + (0.6215 × T) - (35.75 × V^0.16) + (0.4275 × T × V^0.16)
```
Where:
- T = Temperature in Fahrenheit
- V = Wind speed in mph

**Implementation Details:**
- Uses `[Math]::Pow()` for power calculations
- Rounds result to nearest integer
- Returns `$null` if conditions not met
- Displayed as `[value°F]` in blue when significant difference

### Heat Index Calculation

**Function:** `Get-HeatIndex`
**Formula:** NWS Rothfusz Regression
**Conditions:** Only calculated when temperature ≥ 80°F
**Display:** Red color when difference > 1°F from actual temperature

**Mathematical Formula:**
```
HI = -42.379 + (2.04901523 × T) + (10.14333127 × RH) - (0.22475541 × T × RH) 
     - (0.00683783 × T²) - (0.05481717 × RH²) + (0.00122874 × T² × RH) 
     + (0.00085282 × T × RH²) - (0.00000199 × T² × RH²)
```
Where:
- T = Temperature in Fahrenheit
- RH = Relative Humidity percentage

**Adjustment Factors:**
- **Low Humidity (RH < 13%):** Additional adjustment for dry conditions
- **High Humidity (RH > 85%):** Additional adjustment for very humid conditions

**Implementation Details:**
- Uses full Rothfusz regression for temperatures ≥ 80°F
- Includes humidity adjustment factors for extreme conditions
- Rounds result to nearest integer
- Returns `$null` if conditions not met
- Displayed as `[value°F]` in red when significant difference

### Display Integration

**Temperature Display Format:**
- **Wind Chill:** `Temperature: 45°F [37°F] ↗️` (blue wind chill)
- **Heat Index:** `Temperature: 85°F [92°F] ↘️` (red heat index)
- **Normal:** `Temperature: 65°F →` (no additional values)

**Color Coding:**
- **Wind Chill:** Blue (`-ForegroundColor Blue`)
- **Heat Index:** Red (`-ForegroundColor Red`)
- **Integration:** Seamlessly works with existing temperature trend icons

**Thresholds:**
- **Wind Chill:** Only displays when temp ≤ 50°F and difference > 1°F
- **Heat Index:** Only displays when temp ≥ 80°F and difference > 1°F
- **Significance:** Only shows when the calculated value differs significantly from actual temperature

### Technical Implementation

**Function Location:** After `Get-WindSpeed` function (around line 868)
**Integration Point:** `Show-CurrentConditions` function temperature display section
**Data Sources:** 
- Temperature: `$currentTemp` (from NWS API)
- Wind Speed: `$currentWind` (parsed by `Get-WindSpeed`)
- Humidity: `$currentHumidity` (from NWS API)

**Error Handling:**
- Graceful handling of missing or invalid data
- Returns `$null` for invalid conditions
- No display when calculation not applicable

This implementation provides users with accurate "feels like" temperature information using official NWS standards, enhancing the weather display with scientifically validated comfort metrics.

### Temperature Trend Detection

`Get-TemperatureTrend` (with `Get-HourlyPeriodIndexForTime`) implements trend for Current Conditions:

**Calculation method:**
- Resolve hourly period index `i` for observation time (or now when grid-only).
- `gridNext` = `periods[i + 1].temperature`; significant change threshold = **1°F**.
- **Aligned** (obs within 2°F of `periods[i]`): trend from **current temp → gridNext**.
- **Diverged** (obs ≥ 2°F from grid current hour): trend from **gridNow → gridNext** so a warm observation is not compared blindly to a cooler next-hour forecast.
- **Small change:** use hourly `temperatureTrend` when present; else **steady**.

**Display icons:** ↗️ rising, ↘️ falling, → steady

**Functions:** `Get-HourlyPeriodIndexForTime`, `Get-TrendFromTempDiff`, `Get-TemperatureTrend` — called from `Set-CurrentConditionsFromHourly` and `Merge-LatestObservationIntoCurrentConditions`.
