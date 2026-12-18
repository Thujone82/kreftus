// Display mode rendering functions

function renderSectionHeader(text, anchorId) {
    if (anchorId) {
        return `<div id="${anchorId}" class="forecast-section-anchor section-header" tabindex="-1">${text}</div>`;
    }
    return `<div class="section-header">${text}</div>`;
}

function renderModeTopAnchor() {
    return '<div id="forecast-anchor-top" class="forecast-section-anchor forecast-section-anchor-top" tabindex="-1" aria-hidden="true"></div>';
}

// Unit formatting (uses appState.useMetric and utils conversion helpers)
function formatTemp(f) {
    if (f == null || isNaN(Number(f))) return '';
    const n = Number(f);
    return appState.useMetric ? (typeof tempFtoC !== 'undefined' ? tempFtoC(n) + '°C' : n + '°F') : n + '°F';
}
function formatWindSpeed(mph) {
    if (mph == null || isNaN(Number(mph))) return '';
    const n = Number(mph);
    return appState.useMetric ? (typeof mphToMps !== 'undefined' ? mphToMps(n) + ' m/s' : n + ' mph') : n + ' mph';
}
function formatPressure(inHg) {
    if (inHg == null || isNaN(Number(inHg))) return '';
    const n = Number(inHg);
    return appState.useMetric ? (typeof inHgToHpa !== 'undefined' ? inHgToHpa(n) + ' hPa' : n + ' inHg') : n + ' inHg';
}
function formatElevation(ft) {
    if (ft == null || isNaN(Number(ft))) return '';
    const n = Number(ft);
    return appState.useMetric ? (typeof ftToM !== 'undefined' ? ftToM(n) + 'm' : n + 'ft') : n + 'ft';
}
function formatDistance(mi) {
    if (mi == null || isNaN(Number(mi))) return '';
    const n = Number(mi);
    return appState.useMetric ? (typeof miToKm !== 'undefined' ? miToKm(n) + 'km' : n.toFixed(2) + 'mi') : n.toFixed(2) + 'mi';
}
function formatTideHeight(ft) {
    if (ft == null || isNaN(Number(ft))) return '';
    const n = Number(ft);
    return appState.useMetric ? (n * 0.3048).toFixed(2) + 'm' : n.toFixed(2) + 'ft';
}
function formatPrecipInches(inches) {
    if (inches == null || isNaN(Number(inches))) return '';
    const n = Number(inches);
    return appState.useMetric ? (typeof inToMm !== 'undefined' ? inToMm(n) + 'mm' : n + '"') : n + '"';
}
function formatCloudSummary(cloudSummary) {
    if (cloudSummary == null) return '';
    if (typeof cloudSummary === 'object' && cloudSummary.amount != null) {
        const amount = cloudSummary.amount;
        const baseM = cloudSummary.baseM;
        if (baseM == null || isNaN(Number(baseM))) return amount + ' ?';
        const n = Number(baseM);
        return appState.useMetric
            ? amount + ' ' + Math.round(n) + ' m'
            : amount + ' ' + Math.round(n * 3.28084).toLocaleString() + ' ft';
    }
    const s = String(cloudSummary).trim();
    if (!s) return '';
    if (appState.useMetric && typeof ftToM !== 'undefined') {
        const match = s.match(/^(.+?)\s+([\d,]+)\s*ft\s*$/i);
        if (match) {
            const amountPart = match[1].trim();
            const ftNum = parseFloat(match[2].replace(/,/g, ''));
            if (!isNaN(ftNum)) return amountPart + ' ' + ftToM(ftNum) + ' m';
        }
    }
    return s;
}

function wbgtFeelsLikeEnabled() {
    return typeof appState !== 'undefined' && appState.feelsLikeMode === 'wbgt';
}

/** Same °F banding as primary temps — use for WBGT bracket styling when WBGT mode is on. */
function wbgtDisplayColorClass(wbgtF) {
    return typeof getTempColor === 'function' ? getTempColor(wbgtF) : 'temp-normal';
}

// Get time ago string (helper function, also defined in app.js)
function getTimeAgo(date) {
    const now = new Date();
    const diff = now - date;
    const seconds = Math.floor(diff / 1000);
    const minutes = Math.floor(seconds / 60);
    const hours = Math.floor(minutes / 60);
    
    if (seconds < 60) {
        return 'just now';
    } else if (minutes < 60) {
        return `${minutes} minute${minutes !== 1 ? 's' : ''} ago`;
    } else if (hours < 24) {
        return `${hours} hour${hours !== 1 ? 's' : ''} ago`;
    } else {
        return date.toLocaleString();
    }
}

function getAqiCategoryColor(categoryNumber) {
    switch (Number(categoryNumber)) {
        case 1: return '#00e400'; // Good
        case 2: return '#ffff00'; // Moderate
        case 3: return '#ff7e00'; // Unhealthy for Sensitive Groups
        case 4: return '#ff0000'; // Unhealthy
        case 5: return '#8f3f97'; // Very Unhealthy
        case 6: return '#7e0023'; // Hazardous
        default: return 'var(--color-text)';
    }
}

function renderAqiToken(text, categoryNumber) {
    const category = Number(categoryNumber);
    const categoryColor = getAqiCategoryColor(category);
    if (category === 5 || category === 6) {
        return `<span class="aqi-token aqi-token-severe" style="background-color:${categoryColor}; border-color:#ffffff;">${text}</span>`;
    }
    return `<span class="aqi-token" style="color:${categoryColor};">${text}</span>`;
}

function formatMagicHourInstant(date, timeZoneId, referenceNow) {
    if (!date) return 'Unavailable';
    const ref = referenceNow || new Date();
    try {
        const fmt = new Intl.DateTimeFormat('en-CA', {
            timeZone: timeZoneId,
            year: 'numeric',
            month: '2-digit',
            day: '2-digit'
        });
        const dKey = fmt.format(date);
        const rKey = fmt.format(ref);
        if (dKey !== rKey) {
            return formatSunriseDateForDisplay(date, timeZoneId);
        }
    } catch (e) {
        // Fall back to time-only if timezone comparison fails.
    }
    return formatTimeForDisplay(date, timeZoneId);
}

function formatMagicHourValue(periodState, timeZoneId, referenceNow) {
    if (!periodState) return 'Unavailable';
    if (periodState.isActive && periodState.activeUntil) {
        return `Active Until ${formatMagicHourInstant(periodState.activeUntil, timeZoneId, referenceNow)}`;
    }
    if (periodState.nextStart && periodState.nextEnd) {
        return `${formatMagicHourInstant(periodState.nextStart, timeZoneId, referenceNow)}-${formatMagicHourInstant(periodState.nextEnd, timeZoneId, referenceNow)}`;
    }
    if (periodState.nextStart) {
        return formatMagicHourInstant(periodState.nextStart, timeZoneId, referenceNow);
    }
    return 'Unavailable';
}

// Display current conditions
// Header should always use normalized City, ST from the location object, not custom labels
function isSuppressedAlert(alert) {
    const props = alert && alert.properties;
    if (!props) return true;
    const event = (props.event || '').trim().toLowerCase();
    const headline = (props.headline || '').toLowerCase();
    const description = (props.description || '').toLowerCase();
    if (event === 'test message') return true;
    if (headline.includes('monitoring message only. please disregard.')) return true;
    if (description.includes('monitoring message only. please disregard.')) return true;
    return false;
}

function getDisplayableAlerts(alerts) {
    if (!Array.isArray(alerts) || alerts.length === 0) return [];
    return alerts.filter(alert => !isSuppressedAlert(alert));
}

function isAlertCurrentlyInEffect(alert, now = new Date()) {
    const props = alert && alert.properties ? alert.properties : {};
    if (!props.effective) return false;

    const effective = new Date(props.effective);
    const eventEnd = props.ends ? new Date(props.ends) : new Date(props.expires);
    if (Number.isNaN(effective.getTime()) || Number.isNaN(eventEnd.getTime())) return false;

    return now >= effective && now <= eventEnd;
}

function getAlertHeaderEmojiSuffix(alerts, now = new Date()) {
    if (!Array.isArray(alerts) || alerts.length === 0) return '';

    const hasActiveHeatAlert = alerts.some((alert) => {
        if (!isAlertCurrentlyInEffect(alert, now)) return false;
        const props = alert && alert.properties ? alert.properties : {};
        const subjectText = `${props.event || ''} ${props.headline || ''}`.toLowerCase();
        return subjectText.includes('heat');
    });

    return hasActiveHeatAlert ? '🌡' : '';
}

function buildPrecipTrackingRowHtml(weather, location, nowTime = new Date()) {
    const current = weather?.current || {};
    const precipOutlook = (typeof getPrecipOutlook12h === 'function')
        ? getPrecipOutlook12h(weather?.hourly?.periods, location?.timeZone, nowTime)
        : null;
    const currentPct = Number.isFinite(Number(current.precipProb)) ? Math.max(0, Math.round(Number(current.precipProb))) : 0;
    const overallPct = precipOutlook ? Math.max(precipOutlook.maxPercent, currentPct) : currentPct;

    if (overallPct <= 0) {
        return '<div class="condition-row hidden" data-live-row="precip"></div>';
    }

    const pctColorClass = (typeof getRainPeakColorClass === 'function')
        ? getRainPeakColorClass(overallPct)
        : getPrecipColor(overallPct);

    if (precipOutlook) {
        const cellsHtml = precipOutlook.hours.map((h) => {
            const tip = h.label ? `${h.label}: ${h.percent}%` : `${h.percent}%`;
            const styleAttr = h.color ? ` style="background-color:${h.color};"` : '';
            return `<span class="day-tracking-seg" title="${escapeHtml(tip)}"${styleAttr} aria-hidden="true"></span>`;
        }).join('');

        return (
            '<div class="condition-row" data-live-row="precip">' +
            '<span class="condition-label">Precipitation:</span>' +
            '<span class="condition-value precip-tracking-value">' +
            `<span class="day-tracking-meter precip-tracking-meter" role="img" aria-label="Next 12 hours precipitation outlook, peak ${overallPct}%">${cellsHtml}</span>` +
            `<span class="precip-tracking-pct ${pctColorClass}">${overallPct}%</span>` +
            '</span>' +
            '</div>'
        );
    }

    return (
        '<div class="condition-row" data-live-row="precip">' +
        '<span class="condition-label">Precipitation:</span>' +
        `<span class="condition-value ${pctColorClass}">${overallPct}%</span>` +
        '</div>'
    );
}

function buildDayTrackingRowHtml(weather, location, nowTime = new Date()) {
    const loc = weather?.location || {};
    const { sunrise, sunset } = loc;
    const magicHoursEnabled = (typeof localStorage !== 'undefined') && localStorage.getItem('forecastShowMagicHours') === 'true';
    const dayTrackingCtx = { ...location, ...loc };
    const dayTracking = (sunrise && sunset && typeof getDayTrackingState === 'function')
        ? getDayTrackingState(sunrise, sunset, dayTrackingCtx, nowTime)
        : null;

    if (dayTracking) {
        let magicColorClass = '';
        if (magicHoursEnabled && location?.lat != null && location?.lon != null && typeof getMagicHoursSummary === 'function') {
            const mh = getMagicHoursSummary(location.lat, location.lon, nowTime);
            if (mh?.blue?.isActive) {
                magicColorClass = ' day-tracking-blue-hour';
            } else if (mh?.golden?.isActive) {
                magicColorClass = ' day-tracking-golden-hour';
            }
        }

        if (dayTracking.isPolar) {
            const polarRise = formatSunriseDateForDisplay(sunrise, location.timeZone);
            const polarSet = formatSunriseDateForDisplay(sunset, location.timeZone);
            return (
                '<div class="condition-row" data-live-row="sun">' +
                '<span class="condition-label">Sun:</span>' +
                `<span class="condition-value${magicColorClass}">${polarRise} / ${polarSet}</span>` +
                '</div>'
            );
        }

        const leftTime = formatTimeForDisplay(dayTracking.startTime, location.timeZone);
        const rightTime = formatTimeForDisplay(dayTracking.endTime, location.timeZone);
        const leftIcon = dayTracking.isDay ? '☀' : '☾';
        const rightIcon = dayTracking.isDay ? '☾' : '☀';
        const totalSegs = 12;
        const filledSegs = Math.max(0, Math.min(totalSegs, Math.round(dayTracking.progress * totalSegs)));
        let segmentsHtml = '';
        for (let i = 0; i < totalSegs; i++) {
            const segClasses = ['day-tracking-seg'];
            if (i < filledSegs) {
                segClasses.push('is-filled');
                if (i === filledSegs - 1) {
                    segClasses.push('is-lead');
                }
            }
            segmentsHtml += `<span class="${segClasses.join(' ')}" aria-hidden="true"></span>`;
        }

        return (
            '<div class="condition-row" data-live-row="sun">' +
            '<span class="condition-label">Sun:</span>' +
            `<span class="condition-value day-tracking-value${magicColorClass}">` +
            `<span class="day-tracking-time">${leftIcon} ${leftTime}</span>` +
            `<span class="day-tracking-meter ${dayTracking.isDay ? 'is-day' : 'is-night'}" role="progressbar" aria-valuenow="${dayTracking.percent}" aria-valuemin="0" aria-valuemax="100" aria-label="${dayTracking.isDay ? 'Progress to sunset' : 'Progress to sunrise'}">${segmentsHtml}</span>` +
            `<span class="day-tracking-time">${rightTime} ${rightIcon}</span>` +
            `<span class="day-tracking-meta">${dayTracking.percent}% · ${dayTracking.remainingText}</span>` +
            '</span>' +
            '</div>'
        );
    }

    let html = '';
    if (sunrise) {
        const sunriseDisplay = (loc.isPolarNight || loc.isPolarDay)
            ? formatSunriseDateForDisplay(sunrise, location.timeZone)
            : formatTimeForDisplay(sunrise, location.timeZone);
        html += `<div class="condition-row"><span class="condition-label">Sunrise:</span><span class="condition-value">${sunriseDisplay}</span></div>`;
    }
    if (sunset) {
        const sunsetDisplay = (loc.isPolarNight || loc.isPolarDay)
            ? formatSunriseDateForDisplay(sunset, location.timeZone)
            : formatTimeForDisplay(sunset, location.timeZone);
        html += `<div class="condition-row"><span class="condition-label">Sunset:</span><span class="condition-value">${sunsetDisplay}</span></div>`;
    }
    return html;
}

function buildIrradianceRowHtml(location, nowTime = new Date()) {
    if (
        typeof localStorage === 'undefined' ||
        localStorage.getItem('forecastShowIrradiance') !== 'true' ||
        location?.lat == null ||
        location?.lon == null ||
        !location?.timeZone
    ) {
        return '';
    }
    const irradianceStr = getSolarIrradianceSummary(location.lat, location.lon, nowTime, location.timeZone);
    if (!irradianceStr) return '';
    return (
        '<div class="condition-row" data-live-row="irradiance">' +
        '<span class="condition-label">Irradiance:</span>' +
        `<span class="condition-value">${irradianceStr}</span>` +
        '</div>'
    );
}

function buildMagicHoursRowsHtml(location, nowTime = new Date()) {
    if (
        typeof localStorage === 'undefined' ||
        localStorage.getItem('forecastShowMagicHours') !== 'true' ||
        location?.lat == null ||
        location?.lon == null ||
        !location?.timeZone ||
        typeof getMagicHoursSummary !== 'function'
    ) {
        return '';
    }
    const magicHours = getMagicHoursSummary(location.lat, location.lon, nowTime);
    if (!magicHours) return '';
    const goldenActive = magicHours.golden && magicHours.golden.isActive && magicHours.golden.activeUntil;
    const blueActive = magicHours.blue && magicHours.blue.isActive && magicHours.blue.activeUntil;
    return (
        '<div class="live-magic-hours-rows" data-live-row="magic-hours">' +
        '<div class="condition-row">' +
        `<span class="condition-label">${goldenActive ? 'Golden Hour:' : 'Next Golden Hour:'}</span>` +
        `<span class="condition-value">${formatMagicHourValue(magicHours.golden, location.timeZone, nowTime)}</span>` +
        '</div>' +
        '<div class="condition-row">' +
        `<span class="condition-label">${blueActive ? 'Blue Hour:' : 'Next Blue Hour:'}</span>` +
        `<span class="condition-value">${formatMagicHourValue(magicHours.blue, location.timeZone, nowTime)}</span>` +
        '</div>' +
        '</div>'
    );
}

function refreshLiveCurrentConditionRows(weather, location, nowTime = new Date()) {
    if (!weather || !location || typeof document === 'undefined') return;
    const updates = [
        ['[data-live-row="sun"]', () => buildDayTrackingRowHtml(weather, location, nowTime)],
        ['[data-live-row="precip"]', () => buildPrecipTrackingRowHtml(weather, location, nowTime)],
        ['[data-live-row="irradiance"]', () => buildIrradianceRowHtml(location, nowTime)],
        ['[data-live-row="magic-hours"]', () => buildMagicHoursRowsHtml(location, nowTime)]
    ];
    updates.forEach(([selector, build]) => {
        const el = document.querySelector(selector);
        if (!el) return;
        const nextHtml = build();
        if (nextHtml && el.outerHTML !== nextHtml) {
            el.outerHTML = nextHtml;
        }
    });
}

function displayCurrentConditions(weather, location, optionalDisplayName, sectionAnchorId) {
    const { current, location: loc } = weather;
    const { moonPhase } = loc;
    const liveNow = new Date();

    let html = '<div class="current-conditions">';
    const locationDisplayName = formatLocationDisplayName(location.city, location.state);
    const displayableAlerts = getDisplayableAlerts(weather.alerts);
    const hasActiveAlerts = displayableAlerts.length > 0;
    const alertEmojiSuffix = hasActiveAlerts ? getAlertHeaderEmojiSuffix(displayableAlerts) : '';
    const alertPrefix = hasActiveAlerts ? `⚠️${alertEmojiSuffix} ` : '';
    const headerText = alertPrefix + locationDisplayName + ' Current Conditions';
    html += renderSectionHeader(headerText, sectionAnchorId);
    
    html += '<div class="condition-row">';
    html += `<span class="condition-label">Currently:</span>`;
    html += `<span class="condition-value">${current.icon} ${current.conditions}</span>`;
    html += '</div>';

    html += '<div class="condition-row">';
    html += `<span class="condition-label">Temperature:</span>`;
    html += `<span class="condition-value ${getTempColor(current.temp)}">${formatTemp(current.temp)}</span>`;
    
    const currentTempNum = parseFloat(current.temp);
    if (current.windChill) {
        html += ` <span class="temp-cold">[${formatTemp(current.windChill)}]</span>`;
    } else if (
        wbgtFeelsLikeEnabled() &&
        current.wbgt != null &&
        shouldShowEstimatedWBGTBracket(currentTempNum, current.wbgt)
    ) {
        html += ` <span class="condition-value ${wbgtDisplayColorClass(current.wbgt)}">[${formatTemp(current.wbgt)}]</span>`;
    } else if (current.heatIndex) {
        html += ` <span class="${getTempColor(current.heatIndex)}">[${formatTemp(current.heatIndex)}]</span>`;
    }
    
    if (current.trend) {
        html += ` ${getTrendIcon(current.trend)}`;
    }
    html += '</div>';
    
    html += '<div class="condition-row">';
    html += `<span class="condition-label">Wind:</span>`;
    const windSpeedNum = getWindSpeed(current.wind);
    const windGlyphData = getWindGlyph(current.windDir, windSpeedNum);
    html += `<span class="condition-value" style="color:${windGlyphData.color}">${formatWindSpeed(windSpeedNum)} ${current.windDir} ${windGlyphData.char}</span>`;
    if (current.windGust) {
        const gustSpeedNum = typeof current.windGust === 'number'
            ? current.windGust
            : getWindSpeed(String(current.windGust));
        html += ` <span class="${getWindColor(gustSpeedNum)}">(gusts to ${formatWindSpeed(current.windGust)})</span>`;
    }
    html += '</div>';

    if (weather.aqi && weather.aqi.show && typeof appState !== 'undefined' && appState.enableAqi) {
        html += '<div class="condition-row">';
        html += '<span class="condition-label">AQI:</span>';
        html += '<span class="condition-value">';
        if (weather.aqi.categoryName) {
            html += renderAqiToken(weather.aqi.categoryName, weather.aqi.categoryNumber);
        }
        if (weather.aqi.o3 && weather.aqi.o3.aqi != null) {
            html += ` ${renderAqiToken(`O3[${weather.aqi.o3.aqi}]`, weather.aqi.o3.categoryNumber)}`;
        }
        if (weather.aqi.pm25 && weather.aqi.pm25.aqi != null) {
            html += ` ${renderAqiToken(`PM2.5[${weather.aqi.pm25.aqi}]`, weather.aqi.pm25.categoryNumber)}`;
        }
        html += '</span>';
        html += '</div>';
    }

    if (typeof appState === 'undefined' || appState.enableWildfire) {
        html += displayWildFireCompactRow(weather.wildFires);
    }
    
    html += '<div class="condition-row">';
    html += `<span class="condition-label">Humidity:</span>`;
    html += `<span class="condition-value ${getHumidityColor(current.humidity)}">${current.humidity}%</span>`;
    html += '</div>';
    
    if (current.dewPoint !== null) {
        html += '<div class="condition-row">';
        html += `<span class="condition-label">Dew Point:</span>`;
        html += `<span class="condition-value ${getDewPointColor(current.dewPoint)}">${formatTemp(current.dewPoint)}</span>`;
        html += '</div>';
    }
    
    html += buildPrecipTrackingRowHtml(weather, location, liveNow);
    html += buildDayTrackingRowHtml(weather, location, liveNow);
    html += buildIrradianceRowHtml(location, liveNow);
    
    if (moonPhase && moonPhase.emoji) {
        html += '<div class="condition-row">';
        html += `<span class="condition-label">Moon Phase:</span>`;
        html += `<span class="condition-value">${moonPhase.emoji} ${moonPhase.name}</span>`;
        html += '</div>';
        
        if (moonPhase.showNextFullMoon && moonPhase.nextFullMoon) {
            html += '<div class="condition-row">';
            html += `<span class="condition-label">Next Full Moon:</span>`;
            html += `<span class="condition-value">${moonPhase.nextFullMoon}</span>`;
            html += '</div>';
        }
        
        if (moonPhase.showNextNewMoon && moonPhase.nextNewMoon) {
            html += '<div class="condition-row">';
            html += `<span class="condition-label">Next New Moon:</span>`;
            html += `<span class="condition-value">${moonPhase.nextNewMoon}</span>`;
            html += '</div>';
        }
    }

    html += buildMagicHoursRowsHtml(location, liveNow);
    
    html += '<div class="condition-row">';
    html += `<span class="condition-label">Updated:</span>`;

    let updatedValueHtml = '';
    if (typeof buildUpdatedConditionsHtml === 'function') {
        updatedValueHtml = buildUpdatedConditionsHtml();
    } else if (typeof appState !== 'undefined' && appState.lastFetchTime) {
        updatedValueHtml = `<span class="updated-fetch-time">${getTimeAgo(appState.lastFetchTime)}</span>`;
    }

    html += `<span class="condition-value updated-conditions-line">${updatedValueHtml}</span>`;
    html += '</div>';
    
    html += '</div>';
    
    return html;
}

// Display forecast text (normalized to one paragraph; wrapping handled by CSS)
function displayForecastText(title, text, sectionAnchorId) {
    const normalized = (text == null ? '' : String(text)).replace(/\s+/g, ' ').trim();
    let html = renderSectionHeader(title, sectionAnchorId);
    html += `<div class="forecast-period-text forecast-text">${normalized}</div>`;
    return html;
}

// Display hourly forecast
function displayHourlyForecast(weather, location, startIndex = 0, maxHours = 12, showNavigation = true, sectionAnchorId) {
    const { hourly } = weather;
    const periods = hourly.periods;
    const totalHours = Math.min(periods.length, 48);
    const endIndex = Math.min(startIndex + maxHours, totalHours);
    
    const cityName = truncateCityName(location.city, 20);
    let html = renderSectionHeader(`${cityName} Hourly`, sectionAnchorId);
    
    // Only show navigation buttons if showNavigation is true (for hourly mode)
    if (showNavigation) {
        if (startIndex > 0) {
            html += '<button class="hourly-nav-btn" data-action="scroll-up" style="color: yellow; margin-bottom: 0.5rem; background: none; border: none; cursor: pointer; text-decoration: underline; padding: 0;">↑ Previous hours available</button><br>';
        }
        if (endIndex < totalHours) {
            html += '<button class="hourly-nav-btn" data-action="scroll-down" style="color: yellow; margin-bottom: 0.5rem; background: none; border: none; cursor: pointer; text-decoration: underline; padding: 0;">↓ More hours available</button>';
        }
        html += `<div class="hourly-range-label" style="color: cyan; margin-bottom: 1rem;">Showing hours ${startIndex + 1}-${endIndex} of ${totalHours}</div>`;
    }
    
    html += '<div class="hourly-forecast forecast-section-anchor" id="forecast-anchor-hourly-hours" tabindex="-1">';
    html += '<table class="hourly-table">';
    const timeColumnHeader = formatHourlyTimeColumnHeader(periods, startIndex, endIndex, location.timeZone);
    html += `<thead><tr><th>${timeColumnHeader}</th><th>Temp</th><th>Wind</th><th>Precip</th><th>Forecast</th></tr></thead>`;
    html += '<tbody>';
    
    // Get sunrise/sunset from location for hour label color coding
    // Ensure they are Date objects (they may be Date objects, ISO strings, or null/undefined)
    let sunrise = null;
    let sunset = null;
    if (location.sunrise) {
        sunrise = location.sunrise instanceof Date ? location.sunrise : new Date(location.sunrise);
        // Validate the date is not invalid
        if (isNaN(sunrise.getTime())) {
            sunrise = null;
        }
    }
    if (location.sunset) {
        sunset = location.sunset instanceof Date ? location.sunset : new Date(location.sunset);
        // Validate the date is not invalid
        if (isNaN(sunset.getTime())) {
            sunset = null;
        }
    }
    
    // If sunrise/sunset are not available, calculate them now
    // This ensures hour label coloring always works, even if location data is incomplete
    if ((!sunrise || !sunset) && location.lat && location.lon && location.timeZone) {
        // Use the location's current date (not the viewer's local date) for accuracy
        const locationToday = convertToTimeZone(new Date(), location.timeZone);
        // Create date in UTC to avoid timezone issues when extracting year/month/day
        const locationDate = new Date(Date.UTC(
            locationToday.getFullYear(),
            locationToday.getMonth(),
            locationToday.getDate()
        ));
        const sunTimes = calculateSunriseSunset(
            location.lat,
            location.lon,
            locationDate,
            location.timeZone
        );
        if (sunTimes.sunrise && !sunrise) {
            sunrise = sunTimes.sunrise instanceof Date ? sunTimes.sunrise : new Date(sunTimes.sunrise);
        }
        if (sunTimes.sunset && !sunset) {
            sunset = sunTimes.sunset instanceof Date ? sunTimes.sunset : new Date(sunTimes.sunset);
        }
    }
    
    for (let i = startIndex; i < endIndex; i++) {
        const period = periods[i];
        const periodTime = new Date(period.startTime);
        const hourDisplay = formatTimeForDisplay(periodTime, location.timeZone);
        const temp = period.temperature;
        const wind = period.windSpeed;
        const windDir = period.windDirection;
        const precipProb = period.probabilityOfPrecipitation?.value || 0;
        const shortForecast = period.shortForecast;
        
        // Determine if daytime for icon: use sunrise/sunset so night icons only from first full hour after sunset, day from hour sun comes up
        const isPeriodDaytime = (sunrise && sunset)
            ? isHourDaytimeForIcon(periodTime, sunrise, sunset, location.timeZone)
            : (period.isDaytime !== undefined ? period.isDaytime : (periodTime.getHours() >= 6 && periodTime.getHours() < 18));
        
        const periodIcon = getWeatherIcon(period.icon, isPeriodDaytime, precipProb);
        
        // Calculate windchill or heat index
        const tempNum = parseFloat(temp);
        const windSpeedNum = getWindSpeed(wind);
        let windchillHeatIndex = "";
        let windchillHeatIndexClass = "";
        
        if (tempNum <= 50) {
            const windChill = calculateWindChill(tempNum, windSpeedNum);
            if (windChill && Math.abs(tempNum - windChill) > 1) {
                windchillHeatIndex = ` [${formatTemp(windChill)}]`;
                windchillHeatIndexClass = "temp-cold";
            }
        } else if (wbgtFeelsLikeEnabled()) {
            const humidityNum = period.relativeHumidity?.value || 0;
            const wbgtVal = calculateEstimatedWBGT(
                tempNum,
                humidityNum,
                windSpeedNum,
                location.lat,
                location.lon,
                periodTime,
                isPeriodDaytime,
                shortForecast
            );
            if (wbgtVal != null && shouldShowEstimatedWBGTBracket(tempNum, wbgtVal)) {
                windchillHeatIndex = ` [${formatTemp(wbgtVal)}]`;
                windchillHeatIndexClass = wbgtDisplayColorClass(wbgtVal);
            }
        } else if (tempNum >= 80) {
            const humidityNum = period.relativeHumidity?.value || 0;
            const heatIndex = calculateHeatIndex(tempNum, humidityNum);
            if (heatIndex && Math.abs(heatIndex - tempNum) > 1) {
                windchillHeatIndex = ` [${formatTemp(heatIndex)}]`;
                windchillHeatIndexClass = getTempColor(heatIndex);
            }
        }
        
        // Get hour label color class (yellow for daytime, white for nighttime)
        const hourLabelColorClass = getHourLabelColor(periodTime, sunrise, sunset, location.timeZone);
        
        html += '<tr>';
        html += `<td class="${hourLabelColorClass}">${hourDisplay}</td>`;
        html += `<td>${periodIcon} <span class="${getTempColor(temp)}">${formatTemp(temp)}</span>${windchillHeatIndex ? `<span class="${windchillHeatIndexClass}">${windchillHeatIndex}</span>` : ''}</td>`;
        html += `<td class="${getWindColor(windSpeedNum)}">${formatWindSpeed(windSpeedNum)} ${windDir}</td>`;
        html += `<td class="${getPrecipColor(precipProb)}">${precipProb > 0 ? `${precipProb}%` : ''}</td>`;
        html += `<td>${shortForecast}</td>`;
        html += '</tr>';
    }
    
    html += '</tbody></table></div>';
    
    return html;
}

function isPeriodDaytime(period) {
    const periodTime = new Date(period.startTime);
    return period.isDaytime !== undefined
        ? !!period.isDaytime
        : (periodTime.getHours() >= 6 && periodTime.getHours() < 18);
}

function getDayHighLowPeriods(periods, periodTime) {
    const currentDay = formatDate(periodTime);
    let daytimePeriod = null;
    let nighttimePeriod = null;
    for (const p of periods) {
        const t = new Date(p.startTime);
        if (formatDate(t) !== currentDay) continue;
        if (isPeriodDaytime(p)) {
            if (!daytimePeriod) daytimePeriod = p;
        } else if (!nighttimePeriod) {
            nighttimePeriod = p;
        }
    }
    return { daytimePeriod, nighttimePeriod };
}

function formatSevenDayHighLowTempHtml(daytimePeriod, nighttimePeriod) {
    let html = '';
    if (daytimePeriod) {
        const high = daytimePeriod.temperature;
        html += `<span class="${getTempColor(high)}">H:${formatTemp(high)}</span>`;
    }
    if (nighttimePeriod) {
        const low = nighttimePeriod.temperature;
        if (daytimePeriod) html += ' ';
        html += `<span class="${getTempColor(low)}">L:${formatTemp(low)}</span>`;
    }
    return html;
}

// Display 7-day forecast
function displaySevenDayForecast(weather, location, enhanced = false, sectionAnchorId) {
    const { forecast } = weather;
    const periods = forecast.periods;
    const cityName = truncateCityName(location.city, 20);
    
    let html = renderSectionHeader(`${cityName} ${enhanced ? '7-Day Forecast' : '7-Day Summary'}`, sectionAnchorId);
    if (!enhanced) {
        html += '<div class="hourly-forecast">';
        html += '<table class="hourly-table seven-day-summary-table">';
        html += '<thead><tr><th>Day</th><th>Temp</th><th>Precip</th><th>Forecast</th></tr></thead>';
        html += '<tbody>';
    }

    const processedDays = {};
    let dayCount = 0;
    const maxDays = 7;
    
    for (const period of periods) {
        if (dayCount >= maxDays) break;
        
        const periodTime = new Date(period.startTime);
        const dayName = enhanced ? getDayName(periodTime, false) : getDayName(periodTime, true);
        
        // Format date as MM/DD for day label
        const month = String(periodTime.getMonth() + 1).padStart(2, '0');
        const day = String(periodTime.getDate()).padStart(2, '0');
        const dateStr = `${month}/${day}`;
        const dayNameWithDate = `${dayName} (${dateStr})`;
        
        // Skip if we've already processed this day
        if (processedDays[dayName]) continue;

        const { daytimePeriod, nighttimePeriod } = getDayHighLowPeriods(periods, periodTime);
        const displayPeriod = daytimePeriod || period;
        const temp = displayPeriod.temperature;
        const shortForecast = displayPeriod.shortForecast;
        const precipProb = displayPeriod.probabilityOfPrecipitation?.value || 0;
        const periodIcon = getWeatherIcon(displayPeriod.icon, true, precipProb);
        const dayDetailedForecast = daytimePeriod?.detailedForecast || null;
        const nightDetailedForecast = nighttimePeriod?.detailedForecast || null;
        const nightPeriodTime = nighttimePeriod ? new Date(nighttimePeriod.startTime) : null;
        
        if (enhanced) {
            html += `<div class="daily-item forecast-section-anchor" id="forecast-anchor-daily-${dayCount}" tabindex="-1">`;
            // Enhanced mode
            const windSpeed = getWindSpeed(displayPeriod.windSpeed);
            const windColor = windSpeed >= 16 ? "wind-strong" : "";
            const windDisplay = appState.useMetric ? (typeof mphToMps !== 'undefined' ? mphToMps(windSpeed) + ' m/s' : displayPeriod.windSpeed) : displayPeriod.windSpeed.replace(/\s+mph/, 'mph');
            
            const tempNum = parseFloat(temp);
            let windChillHeatIndex = "";
            
            // Calculate sunrise/sunset for this specific day (use date only, not time)
            let sunriseStr = "";
            let sunsetStr = "";
            let dayLengthStr = "";
            let daySunTimes = null;
            if (location.lat && location.lon && location.timeZone) {
                // Use the location's date (not viewer local) for accurate sunrise/sunset calculation
                const periodLocal = location.timeZone ? convertToTimeZone(periodTime, location.timeZone) : periodTime;
                const dayDate = new Date(periodLocal.getFullYear(), periodLocal.getMonth(), periodLocal.getDate());
                daySunTimes = calculateSunriseSunset(
                    location.lat,
                    location.lon,
                    dayDate,
                    location.timeZone
                );
                if (daySunTimes.sunrise) {
                    // Format sunrise: date/time (MM/dd HH:mm) if polar night/day, otherwise time (24-hour format)
                    // During polar night: shows next sunrise; during polar day: shows last sunrise
                    sunriseStr = (daySunTimes.isPolarNight || daySunTimes.isPolarDay) ? formatSunriseDateForDisplay(daySunTimes.sunrise, location.timeZone) : formatTimeForDisplay(daySunTimes.sunrise, location.timeZone);
                    // Show sunset if available (during polar night: last sunset; during polar day: next sunset)
                    if (daySunTimes.sunset) {
                        sunsetStr = (daySunTimes.isPolarNight || daySunTimes.isPolarDay) ? formatSunriseDateForDisplay(daySunTimes.sunset, location.timeZone) : formatTimeForDisplay(daySunTimes.sunset, location.timeZone);
                        // Only show day length if not polar night/day (normal day)
                        if (!daySunTimes.isPolarNight && !daySunTimes.isPolarDay) {
                            dayLengthStr = formatDayLength(daySunTimes.sunrise, daySunTimes.sunset);
                        }
                    }
                }
            }

            let isWbgtPeriodDaytime = daytimePeriod
                ? true
                : (period.isDaytime !== undefined
                    ? period.isDaytime
                    : periodTime.getHours() >= 6 && periodTime.getHours() < 18);
            if (
                daySunTimes &&
                daySunTimes.sunrise &&
                daySunTimes.sunset &&
                !daySunTimes.isPolarNight &&
                !daySunTimes.isPolarDay &&
                location.timeZone
            ) {
                isWbgtPeriodDaytime = isHourMidpointDaytime(
                    periodTime,
                    daySunTimes.sunrise,
                    daySunTimes.sunset,
                    location.timeZone
                );
            }

            if (tempNum <= 50) {
                const windChill = calculateWindChill(tempNum, windSpeed);
                if (windChill && Math.abs(tempNum - windChill) > 1) {
                    windChillHeatIndex = ` <span class="temp-cold">[${formatTemp(windChill)}]</span>`;
                }
            } else if (wbgtFeelsLikeEnabled()) {
                const humidityNum = displayPeriod.relativeHumidity?.value || 0;
                // Peak WBGT for the day: solar term uses clear-sky GHI at solar noon (location calendar day), not period start
                let wbgtAtDate = periodTime;
                let wbgtIsDaytime = isWbgtPeriodDaytime;
                if (location.lat && location.lon) {
                    let anchorForSolarNoon = periodTime;
                    if (location.timeZone) {
                        const ymd = new Intl.DateTimeFormat('en-CA', {
                            timeZone: location.timeZone,
                            year: 'numeric',
                            month: '2-digit',
                            day: '2-digit',
                        }).format(periodTime);
                        const [y, m, d] = ymd.split('-').map(Number);
                        anchorForSolarNoon = new Date(Date.UTC(y, m - 1, d, 12, 0, 0));
                    }
                    wbgtAtDate = getSolarNoonForDate(location.lat, location.lon, anchorForSolarNoon);
                    wbgtIsDaytime = getSolarIrradiance(location.lat, location.lon, wbgtAtDate) > 0;
                }
                const wbgtVal = calculateEstimatedWBGT(
                    tempNum,
                    humidityNum,
                    windSpeed,
                    location.lat,
                    location.lon,
                    wbgtAtDate,
                    wbgtIsDaytime,
                    shortForecast
                );
                if (wbgtVal != null && shouldShowEstimatedWBGTBracket(tempNum, wbgtVal)) {
                    windChillHeatIndex = ` <span class="${wbgtDisplayColorClass(wbgtVal)}">[${formatTemp(wbgtVal)}]</span>`;
                }
            } else if (tempNum >= 80) {
                const humidityNum = displayPeriod.relativeHumidity?.value || 0;
                const heatIndex = calculateHeatIndex(tempNum, humidityNum);
                if (heatIndex && Math.abs(heatIndex - tempNum) > 1) {
                    windChillHeatIndex = ` <span class="${getTempColor(heatIndex)}">[${formatTemp(heatIndex)}]</span>`;
                }
            }
            
            // Display day label on its own line (slightly larger)
            // Then sunrise/sunset/day length on the next line
            if (sunriseStr) {
                html += `<div class="daily-day-label">${dayNameWithDate}:</div>`;
                if (sunsetStr) {
                    if (dayLengthStr) {
                        // Normal case: show sunrise, sunset, and day length
                        html += `<div class="condition-row">Sunrise: <span class="forecast-text">${sunriseStr}</span> Sunset: <span class="forecast-text">${sunsetStr}</span> Day Length: <span class="forecast-text">${dayLengthStr}</span></div>`;
                    } else {
                        // Polar night/day: show sunrise and sunset (with date/time), no day length
                        html += `<div class="condition-row">Sunrise: <span class="forecast-text">${sunriseStr}</span> Sunset: <span class="forecast-text">${sunsetStr}</span></div>`;
                    }
                } else {
                    // Only sunrise available
                    html += `<div class="condition-row">Sunrise: <span class="forecast-text">${sunriseStr}</span></div>`;
                }
                html += '<div></div>'; // Line feed after day length (or sunrise/sunset)
            }
            
            const highLowTempHtml = formatSevenDayHighLowTempHtml(daytimePeriod, nighttimePeriod);

            // Temperature and info row (combined) - day name only if no sunrise/sunset
            if (sunriseStr && sunsetStr && dayLengthStr) {
                // No day name here, it's on the sunrise line
                html += `<div class="daily-temp-row"> ${highLowTempHtml}${windChillHeatIndex || ' '}`;
            } else {
                // If no sunrise/sunset, show day name on temperature line
                html += `<div class="daily-temp-row">${dayNameWithDate}:${highLowTempHtml}${windChillHeatIndex || ' '}`;
                html += '<div></div>'; // Line feed after day label for narrow mode
            }
            html += ` <span class="${windColor}">${windDisplay} ${displayPeriod.windDirection}</span>`;
            if (precipProb > 0) {
                html += ` <span class="${getPrecipColor(precipProb)}">${precipProb}%☔️</span>`;
            }
            html += '</div>';
            
            // Day and night detailed forecasts
            if (dayDetailedForecast && nightDetailedForecast) {
                const dayForecastText = dayDetailedForecast.replace(/\s+/g, ' ').trim();
                const nightForecastNormalized = nightDetailedForecast.replace(/\s+/g, ' ').trim();
                
                html += `<div class="daily-details forecast-period-text">${periodIcon} Day: ${dayForecastText}</div>`;
                
                // Calculate moon phase for the night period's date
                const nightDate = nightPeriodTime || periodTime;
                const moonPhaseInfo = calculateMoonPhase(nightDate);
                
                html += `<div class="daily-details forecast-period-text">${moonPhaseInfo.emoji} Night: ${nightForecastNormalized}</div>`;
            } else {
                // Determine if this single period should be treated as night or day.
                // Prefer per-day sunrise/sunset (including polar flags) when available; otherwise fall back to a simple time-based rule.
                let isCurrentPeriodNight;
                if (daySunTimes) {
                    if (daySunTimes.isPolarNight) {
                        isCurrentPeriodNight = true;
                    } else if (daySunTimes.isPolarDay) {
                        isCurrentPeriodNight = false;
                    } else {
                        // Use the same sunrise/sunset-based daytime check as hourly coloring,
                        // then invert it to get night vs day for this period.
                        const isDaytime = isHourMidpointDaytime(periodTime, daySunTimes.sunrise, daySunTimes.sunset, location.timeZone);
                        isCurrentPeriodNight = !isDaytime;
                    }
                } else {
                    const currentHour = periodTime.getHours();
                    isCurrentPeriodNight = (currentHour >= 18 || currentHour < 6);  // Fallback: Evening (6 PM) to morning (6 AM)
                }
                
                // Calculate moon phase for this period's date
                const moonPhaseInfo = calculateMoonPhase(periodTime);
                const singlePeriodLabel = isCurrentPeriodNight ? `${moonPhaseInfo.emoji} Night: ` : `${periodIcon} Day: `;
                const singlePeriodText = (period.detailedForecast || "No detailed forecast available").replace(/\s+/g, ' ').trim();
                
                html += `<div class="daily-details forecast-period-text">${singlePeriodLabel}${singlePeriodText}</div>`;
            }
            html += '</div>';
        } else {
            // Standard mode: table row (Day | Temp | Precip | Forecast)
            const tempCell = `${periodIcon} ${formatSevenDayHighLowTempHtml(daytimePeriod, nighttimePeriod)}`;
            const precipDisplay = precipProb > 0 ? `${precipProb}%` : '';
            html += '<tr>';
            html += `<td>${dayName}</td>`;
            html += `<td>${tempCell}</td>`;
            html += `<td class="${getPrecipColor(precipProb)}">${precipDisplay}</td>`;
            html += `<td>${shortForecast}</td>`;
            html += '</tr>';
        }

        processedDays[dayName] = true;
        dayCount++;
    }

    if (!enhanced) {
        html += '</tbody></table></div>';
    }

    return html;
}

// Display rain forecast
function displayRainForecast(weather, location) {
    const { hourly } = weather;
    const periods = hourly.periods;
    const totalHours = Math.min(periods.length, 96);
    const cityName = truncateCityName(location.city, 20);
    
    let html = renderSectionHeader(`${cityName} <span class="section-header-forecast">Forecast</span> Rain Outlook`, 'forecast-anchor-rain-header');
    
    // Add hour header row
    html += '<div class="rain-day">';
    html += '<div class="rain-day-header">Hour:</div>';
    html += '<div class="rain-grid">';
    for (let hour = 0; hour < 24; hour++) {
        // Skip even double-digit numbers (10, 12, 14, 16, 18, 20, 22) to reduce clutter
        if (hour >= 10 && hour % 2 === 0) {
            html += '<div class="rain-block rain-hour-header"></div>';
        } else {
            html += `<div class="rain-block rain-hour-header">${hour}</div>`;
        }
    }
    html += '</div></div>';
    
    // Group periods by day
    const daysData = groupHourlyByDay(periods.slice(0, totalHours), location.timeZone);
    const sortedDays = Object.keys(daysData).sort();
    let dayCount = 0;
    
    for (const dayKey of sortedDays) {
        if (dayCount >= 5) break;
        
        const [year, month, day] = dayKey.split('-').map(Number);
        const periodTime = new Date(year, month - 1, day);
        const dayName = getDayName(periodTime, true);
        const dayData = daysData[dayKey];
        
        // Find max rain percentage for this day
        let maxRainPercent = 0;
        for (const hour in dayData) {
            const period = dayData[hour];
            const rainPercent = period.probabilityOfPrecipitation?.value || 0;
            if (rainPercent > maxRainPercent) {
                maxRainPercent = rainPercent;
            }
        }
        
        // Cap at 99% to prevent alignment issues
        if (maxRainPercent === 100) maxRainPercent = 99;
        
        // Get color for max percentage
        const maxRainColor = maxRainPercent <= 10 ? "precip-low" :
                            maxRainPercent <= 33 ? "humidity-low" :
                            maxRainPercent <= 44 ? "humidity-normal" :
                            maxRainPercent <= 80 ? "precip-medium" : "precip-high";
        
        html += `<div class="rain-day forecast-section-anchor" id="forecast-anchor-rain-${dayCount}" tabindex="-1">`;
        html += `<div class="rain-day-header">${dayName} <span class="rain-percent ${maxRainColor}">${maxRainPercent < 10 ? ' ' : ''}${maxRainPercent}%</span></div>`;
        html += '<div class="rain-grid">';
        
        // Build CSS Grid with colored blocks for 24 hours
        for (let hour = 0; hour < 24; hour++) {
            if (dayData[hour]) {
                const period = dayData[hour];
                const rainPercent = period.probabilityOfPrecipitation?.value || 0;
                
                // Create block with background color based on percentage
                if (rainPercent === 0) {
                    // Empty space for 0%
                    html += '<div class="rain-block rain-block-empty"></div>';
                } else {
                    // Colored block with gradient - top 40% background, bottom percentage% filled
                    const fillPercent = 100 - rainPercent; // Top portion that's transparent
                    const blockColor = getRainBlockColor(rainPercent);
                    html += `<div class="rain-block" style="background: linear-gradient(to bottom, transparent ${fillPercent}%, ${blockColor} ${fillPercent}%);"></div>`;
                }
            } else {
                // Empty space for missing data
                html += '<div class="rain-block rain-block-empty"></div>';
            }
        }
        
        html += '</div></div>';
        dayCount++;
    }
    
    return html;
}

// Display wind forecast
function displayWindForecast(weather, location) {
    const { hourly } = weather;
    const periods = hourly.periods;
    const totalHours = Math.min(periods.length, 96);
    const cityName = truncateCityName(location.city, 20);
    
    let html = renderSectionHeader(`${cityName} <span class="section-header-forecast">Forecast</span> Wind Outlook`, 'forecast-anchor-wind-header');
    
    // Add hour header row
    html += '<div class="wind-day">';
    html += '<div class="wind-day-header">Hour:</div>';
    html += '<div class="wind-hour-grid">';
    for (let hour = 0; hour < 24; hour++) {
        // Skip even double-digit numbers (10, 12, 14, 16, 18, 20, 22) to reduce clutter
        if (hour >= 10 && hour % 2 === 0) {
            html += '<div class="wind-hour-cell"></div>';
        } else {
            html += `<div class="wind-hour-cell">${hour}</div>`;
        }
    }
    html += '</div></div>';
    
    // Group periods by day
    const daysData = groupHourlyByDay(periods.slice(0, totalHours), location.timeZone);
    const sortedDays = Object.keys(daysData).sort();
    let dayCount = 0;
    
    for (const dayKey of sortedDays) {
        if (dayCount >= 5) break;
        
        const [year, month, day] = dayKey.split('-').map(Number);
        const periodTime = new Date(year, month - 1, day);
        const dayName = getDayName(periodTime, true);
        const dayData = daysData[dayKey];
        
        // Find max wind speed for this day
        let maxWindSpeed = 0;
        for (const hour in dayData) {
            const period = dayData[hour];
            const windSpeed = getWindSpeed(period.windSpeed);
            if (windSpeed > maxWindSpeed) {
                maxWindSpeed = windSpeed;
            }
        }
        
        // Get color for max wind speed
        const maxWindColor = maxWindSpeed <= 5 ? "wind-calm" :
                            maxWindSpeed <= 9 ? "wind-light" :
                            maxWindSpeed <= 14 ? "wind-moderate" : "wind-strong";
        
        html += `<div class="wind-day forecast-section-anchor" id="forecast-anchor-wind-${dayCount}" tabindex="-1">`;
        html += `<div class="wind-day-header">${dayName} <span class="wind-speed ${maxWindColor}">${formatWindSpeed(maxWindSpeed)}</span></div>`;
        html += '<span class="wind-grid">';
        
        // Build wind glyphs for 24 hours (on same line)
        for (let hour = 0; hour < 24; hour++) {
            if (dayData[hour]) {
                const period = dayData[hour];
                const windSpeed = getWindSpeed(period.windSpeed);
                const windDirection = period.windDirection;
                const windGlyphData = getWindGlyph(windDirection, windSpeed);
                
                // Check if this hour matches peak wind speed
                if (windSpeed === maxWindSpeed) {
                    html += `<span class="wind-char wind-glyph-peak" style="background-color: ${windGlyphData.color}; color: black;">${windGlyphData.char}</span>`;
                } else {
                    html += `<span class="wind-char" style="color: ${windGlyphData.color};">${windGlyphData.char}</span>`;
                }
            } else {
                html += '<span class="wind-char"> </span>';
            }
        }
        
        html += '</span></div>';
        dayCount++;
    }
    
    return html;
}

// Display weather alerts
function displayWeatherAlerts(alerts, showDetails = true, timeZoneId = null, sectionAnchorId) {
    if (!alerts || alerts.length === 0) {
        return '';
    }

    // Filter out suppressed test/monitoring-only alerts
    const filteredAlerts = getDisplayableAlerts(alerts);

    if (filteredAlerts.length === 0) {
        return '';
    }
    
    let html = renderSectionHeader('Active Weather Alerts', sectionAnchorId);
    
    filteredAlerts.forEach((alert, index) => {
        const props = alert.properties;
        const event = props.event;
        const headline = props.headline;
        const description = props.description;
        
        // Parse dates - NWS API returns ISO 8601 format, typically UTC (with 'Z' suffix)
        // We need to ensure they're treated as UTC and then converted to location's timezone
        // Note: 'expires' is when the alert message expires, 'ends' is when the event actually ends
        // We use 'ends' if available to match the description text, otherwise fall back to 'expires'
        const effective = new Date(props.effective);
        const eventEnd = props.ends ? new Date(props.ends) : new Date(props.expires);
        
        // Format times in location's timezone to match the alert description text
        // The description text already contains times in local time, so we must match that
        const targetTimeZone = timeZoneId || Intl.DateTimeFormat().resolvedOptions().timeZone;
        const effectiveFormatted = formatDateTimeForDisplay(effective, targetTimeZone);
        const expiresFormatted = formatDateTimeForDisplay(eventEnd, targetTimeZone);
        
        const normalizedHeadline = headline ? String(headline).replace(/\s+/g, ' ').trim() : '';

        html += '<div class="alert-item">';
        html += `<div class="alert-title">${escapeHtml(event)}</div>`;
        if (normalizedHeadline) {
            html += `<div class="alert-description">${escapeHtml(normalizedHeadline)}</div>`;
        }

        if (showDetails && description) {
            const paragraphs = typeof normalizeAlertParagraphs === 'function'
                ? normalizeAlertParagraphs(description)
                : [String(description).replace(/\s+/g, ' ').trim()].filter(Boolean);
            if (paragraphs.length > 0) {
                html += '<div class="alert-description">';
                html += paragraphs.map(p => `<p class="alert-paragraph">${escapeHtml(p)}</p>`).join('');
                html += '</div>';
            }
        }
        
        html += '<div class="alert-times">';
        html += `Effective: ${effectiveFormatted}<br>`;
        html += `Expires: ${expiresFormatted}`;
        html += '</div>';
        html += '</div>';
    });
    
    return html;
}

// Get UTC offset string for a timezone (e.g., "UTC-8" or "UTC+5")
function getUtcOffsetString(timeZoneId) {
    if (!timeZoneId) {
        return '';
    }
    
    try {
        const now = new Date();
        
        // Get UTC time components
        const utcHour = now.getUTCHours();
        const utcMinute = now.getUTCMinutes();
        const utcTime = utcHour * 60 + utcMinute; // minutes since midnight UTC
        
        // Get timezone time components for the same moment
        const tzFormatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            hour: '2-digit',
            minute: '2-digit',
            hour12: false
        });
        
        const tzParts = tzFormatter.formatToParts(now);
        const tzHour = parseInt(tzParts.find(p => p.type === 'hour').value, 10);
        const tzMinute = parseInt(tzParts.find(p => p.type === 'minute').value, 10);
        const tzTime = tzHour * 60 + tzMinute; // minutes since midnight in timezone
        
        // Calculate offset in minutes, then convert to hours
        let offsetMinutes = tzTime - utcTime;
        
        // Handle day rollover (if timezone is ahead/behind by more than 12 hours)
        if (offsetMinutes > 12 * 60) {
            offsetMinutes -= 24 * 60; // Subtract a full day
        } else if (offsetMinutes < -12 * 60) {
            offsetMinutes += 24 * 60; // Add a full day
        }
        
        const offsetHours = offsetMinutes / 60;
        const sign = offsetHours >= 0 ? '+' : '';
        
        return ` (UTC${sign}${Math.round(offsetHours)})`;
    } catch (error) {
        console.error('Error calculating UTC offset:', error);
        return '';
    }
}

// Compact Current Conditions row for the largest nearby wildfire (terse; full details in Wild Fire Info)
function displayWildFireCompactRow(wildFires) {
    const list = typeof getDisplayWildFires === 'function'
        ? getDisplayWildFires(wildFires)
        : (Array.isArray(wildFires) ? wildFires : []);
    if (list.length === 0) return '';
    const f = list[0];
    const acresStr = typeof formatWildFireAcres === 'function' ? formatWildFireAcres(f.acres) : null;
    const acresClass = typeof getWildFireAcresClass === 'function' ? getWildFireAcresClass(f.acres) : '';
    const restParts = [];
    if (f.contained != null && Number.isFinite(Number(f.contained))) {
        const pct = Math.round(Number(f.contained));
        restParts.push(pct >= 100 ? '✅' : `${pct}%`);
    }
    const distMi = Number(f.distanceMi);
    if (Number.isFinite(distMi)) {
        let distStr;
        if (typeof appState !== 'undefined' && appState.useMetric) {
            const km = typeof miToKm === 'function' ? miToKm(distMi) : distMi * 1.60934;
            distStr = `${Math.round(Number(km))}km`;
        } else {
            distStr = `${Math.round(distMi)}mi`;
        }
        restParts.push(`${distStr} ${f.cardinal || ''}`.trim());
    }
    if (list.length > 1) restParts.push(`(${list.length})`);

    let html = '<div class="condition-row">';
    html += '<span class="condition-label wildfire-label">Fire:</span>';
    html += '<span class="condition-value">';
    if (f.inciwebUrl) {
        html += `<a href="${f.inciwebUrl}" target="_blank" rel="noopener" class="location-info-link no-margin">${escapeHtml(f.name)}</a>`;
    } else {
        html += escapeHtml(f.name);
    }
    if (acresStr) {
        const cls = acresClass ? ` ${acresClass}` : '';
        html += ` <span class="wildfire-acres${cls}">${escapeHtml(acresStr)}ac</span>`;
    }
    if (restParts.length) {
        html += ` ${escapeHtml(restParts.join(' '))}`;
    }
    html += '</span></div>';
    return html;
}

function escapeHtml(text) {
    if (text == null) return '';
    return String(text)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
}

function formatWildFireUpdated(dt) {
    let date = null;
    if (dt instanceof Date) {
        date = dt;
    } else if (typeof dt === 'number' && Number.isFinite(dt)) {
        date = new Date(dt);
    } else if (typeof dt === 'string' && dt.trim()) {
        const parsed = new Date(dt);
        if (!Number.isNaN(parsed.getTime())) date = parsed;
    }
    if (!date || Number.isNaN(date.getTime())) return null;
    const mm = String(date.getMonth() + 1).padStart(2, '0');
    const dd = String(date.getDate()).padStart(2, '0');
    const hh = String(date.getHours()).padStart(2, '0');
    const mi = String(date.getMinutes()).padStart(2, '0');
    return `${mm}/${dd} ${hh}:${mi}`;
}

function titleCaseStateSlug(slug) {
    if (!slug) return 'State Map';
    return slug.split('-').map(w => w.charAt(0).toUpperCase() + w.slice(1)).join(' ');
}

// Full Wild Fire Info section (only when fires within 50 mi)
function displayWildFireInfo(wildFires, sectionAnchorId) {
    const list = typeof getDisplayWildFires === 'function'
        ? getDisplayWildFires(wildFires)
        : (Array.isArray(wildFires) ? wildFires : []);
    if (list.length === 0) return '';

    let html = '<div class="wildfire-info">';
    const wfTitle = list.length > 1 ? `Wild Fire Info (${list.length})` : 'Wild Fire Info';
    html += renderSectionHeader(wfTitle, sectionAnchorId);

    list.forEach((f, idx) => {
        const distStr = typeof formatDistance === 'function' ? formatDistance(f.distanceMi) : `${f.distanceMi}mi`;
        html += `<div class="wildfire-item${idx > 0 ? ' wildfire-item-spaced' : ''}">`;
        html += `<div class="wildfire-name"><span class="wildfire-name-text">${escapeHtml(f.name)}</span>  ${escapeHtml(distStr)} ${escapeHtml(f.cardinal || '')}</div>`;

        const acresStr = typeof formatWildFireAcres === 'function' ? formatWildFireAcres(f.acres) : null;
        const acresClass = typeof getWildFireAcresClass === 'function' ? getWildFireAcresClass(f.acres) : '';
        const acresSpan = acresStr
            ? `<span class="wildfire-acres${acresClass ? ` ${acresClass}` : ''}">${escapeHtml(acresStr)} ac</span>`
            : null;
        const sizeHtml = acresSpan ? `Size: ${acresSpan}` : 'Size: —';
        const statsParts = [sizeHtml];
        const discoveredStr = formatWildFireUpdated(f.discovered);
        if (discoveredStr) {
            statsParts.push(`Discovered: ${escapeHtml(discoveredStr)}`);
        }
        const costStr = typeof formatWildFireCost === 'function'
            ? formatWildFireCost(f.estimatedCost, f.estimatedFinalCost)
            : null;
        if (costStr) {
            const costClass = typeof getWildFireCostClass === 'function'
                ? getWildFireCostClass(f.estimatedCost, f.estimatedFinalCost)
                : '';
            statsParts.push(`<span class="${costClass}">Cost: ${escapeHtml(costStr)}</span>`);
        }
        if (f.contained != null && Number.isFinite(Number(f.contained))) {
            const contPct = Math.round(Number(f.contained));
            const contPart = `Contained: ${contPct}%`;
            let contClass = '';
            if (contPct >= 100) contClass = 'wildfire-contained-full';
            else if (contPct === 0) contClass = 'wildfire-warn';
            statsParts.push(`<span class="${contClass}">${escapeHtml(contPart)}</span>`);
        }
        if (f.behavior) {
            const behPart = f.behaviorDetail
                ? `Behavior: ${f.behavior} (${f.behaviorDetail})`
                : `Behavior: ${f.behavior}`;
            let behClass = '';
            if (/extreme/i.test(f.behavior)) behClass = 'wildfire-behavior-extreme';
            else if (/critical/i.test(f.behavior)) behClass = 'wildfire-behavior-critical';
            else if (/active/i.test(f.behavior)) behClass = 'wildfire-warn';
            statsParts.push(`<span class="${behClass}">${escapeHtml(behPart)}</span>`);
        }
        html += `<div class="wildfire-stats">${statsParts.join(' · ')}</div>`;

        const line3 = [];
        if (f.cause) line3.push(`Cause: ${f.cause}`);
        const place = [];
        if (f.county) place.push(f.county);
        if (f.state) {
            let st = String(f.state).trim().toUpperCase();
            if (st.startsWith('US-') && st.length >= 5) st = st.slice(3, 5);
            place.push(st);
        }
        if (place.length) line3.push(place.join(', '));
        if (line3.length) {
            html += `<div class="wildfire-meta">${escapeHtml(line3.join(' · '))}</div>`;
        }
        if (f.shortDesc) {
            html += `<div class="wildfire-desc">${escapeHtml(f.shortDesc)}</div>`;
        }
        const lossesStr = typeof formatWildFireLosses === 'function' ? formatWildFireLosses(f) : null;
        if (lossesStr) {
            const hasFatalities = Number(f.fatalities) > 0;
            const lossesClass = hasFatalities
                ? 'wildfire-behavior-critical'
                : (Number(f.injuries) > 0 ? 'wildfire-warn' : '');
            html += `<div class="wildfire-losses${lossesClass ? ` ${lossesClass}` : ''}">Losses: ${escapeHtml(lossesStr)}</div>`;
        }
        const updatedStr = formatWildFireUpdated(f.updated);
        if (updatedStr) {
            html += `<div class="wildfire-updated">Updated: ${escapeHtml(updatedStr)}</div>`;
        }

        html += '<div class="wildfire-links">InciWeb: ';
        const links = [];
        if (f.inciwebUrl) {
            links.push(`<a href="${f.inciwebUrl}" target="_blank" rel="noopener" class="location-info-link">${escapeHtml(f.name)}</a>`);
        }
        if (f.stateMapUrl) {
            const slug = typeof getInciWebStateSlug === 'function' ? getInciWebStateSlug(f.state) : null;
            links.push(`<a href="${f.stateMapUrl}" target="_blank" rel="noopener" class="location-info-link">State Map: ${escapeHtml(titleCaseStateSlug(slug))}</a>`);
        }
        html += links.length ? links.join(' <span class="wildfire-link-sep">|</span> ') : '—';
        html += '</div></div>';
    });

    html += '</div>';
    return html;
}

// Display location information
function displayLocationInfo(location, noaaStation = null, sectionAnchorId) {
    let html = '<div class="location-info">';
    html += renderSectionHeader('Location Information', sectionAnchorId);
    
    const utcOffsetStr = getUtcOffsetString(location.timeZone);
    html += `<div class="location-info-item">Time Zone: ${location.timeZone}${utcOffsetStr}</div>`;
    html += `<div class="location-info-item">Coordinates: ${location.lat}, ${location.lon}</div>`;
    html += `<div class="location-info-item">Elevation: ${formatElevation(location.elevationFeet)}</div>`;
    
    html += '<div class="location-info-item">NWS Resources: ';
    const forecastUrl = `https://forecast.weather.gov/MapClick.php?lat=${location.lat}&lon=${location.lon}`;
    const graphUrl = `https://forecast.weather.gov/MapClick.php?lat=${location.lat}&lon=${location.lon}&unit=0&lg=english&FcstType=graphical`;
    const radarUrl = `https://radar.weather.gov/ridge/standard/${location.radarStation}_loop.gif`;
    
    html += `<a href="${forecastUrl}" target="_blank" class="location-info-link">Forecast</a>`;
    html += `<a href="${graphUrl}" target="_blank" class="location-info-link">Graph</a>`;
    html += `<a href="${radarUrl}" target="_blank" class="location-info-link">Radar</a>`;
    html += '</div>';
    
    // Display NOAA Station and Resources if a tide station is found within 100 miles
    if (noaaStation) {
        // Display NOAA Station information first with clickable station ID
        html += '<div class="location-info-item">';
        const stationHomeUrl = `https://tidesandcurrents.noaa.gov/stationhome.html?id=${noaaStation.stationId}`;
        
        // Calculate bearing and cardinal direction from location to station
        const bearing = calculateBearing(location.lat, location.lon, noaaStation.lat, noaaStation.lon);
        const cardinalDir = getCardinalDirection(bearing);
        const distanceStr = formatDistance(noaaStation.distance);
        
        html += `NOAA Station: <span class="noaa-station-name">${noaaStation.name} (<a href="${stationHomeUrl}" target="_blank" class="location-info-link no-margin">${noaaStation.stationId}</a>)</span> ${distanceStr} ${cardinalDir}`;
        html += '</div>';
        
        // Display NOAA Resources
        html += '<div class="location-info-item">NOAA Resources: ';
        const tideUrl = `https://tidesandcurrents.noaa.gov/noaatidepredictions.html?id=${noaaStation.stationId}`;
        const datumsUrl = `https://tidesandcurrents.noaa.gov/datums.html?id=${noaaStation.stationId}`;
        
        html += `<a href="${tideUrl}" target="_blank" class="location-info-link">Tide Prediction</a>`;
        html += `<a href="${datumsUrl}" target="_blank" class="location-info-link">Datums</a>`;
        
        if (noaaStation.supportsWaterLevels) {
            const waterLevelsUrl = `https://tidesandcurrents.noaa.gov/waterlevels.html?id=${noaaStation.stationId}`;
            html += `<a href="${waterLevelsUrl}" target="_blank" class="location-info-link">Levels</a>`;
        }
        html += '</div>';
        
        // Display tide predictions if available
        if (noaaStation.tideData) {
            const lastTide = noaaStation.tideData.lastTide;
            const nextTide = noaaStation.tideData.nextTide;
            
            html += '<div class="location-info-item">';
            html += '<span class="location-info-label">Tides: </span>';
            html += '<span class="noaa-tide-info">';
            
            const timeZone = location.timeZone || Intl.DateTimeFormat().resolvedOptions().timeZone;
            const tightTime = (s) => {
                s = (s || '').replace(/\s+([AP]M)$/i, '$1'); // 3:13 AM -> 3:13AM
                if (typeof appState !== 'undefined' && appState.use24h) s = s.replace(':', ''); // 03:13 -> 0313
                return s;
            };
            // Display last tide if available
            if (lastTide) {
                const lastHeight = formatTideHeight(lastTide.height);
                const lastTimeStr = tightTime(typeof formatTimeForDisplay === 'function' ? formatTimeForDisplay(lastTide.time, timeZone) : lastTide.time.toLocaleTimeString());
                const lastArrow = lastTide.type === 'L' ? '↓' : '↑';
                html += `Last${lastArrow}: ${lastHeight}@${lastTimeStr}`;
            }
            
            // Add space between last and next if both are present
            if (lastTide && nextTide) {
                html += ' ';
            }
            
            // Display next tide if available
            if (nextTide) {
                const nextHeight = formatTideHeight(nextTide.height);
                const nextTimeStr = tightTime(typeof formatTimeForDisplay === 'function' ? formatTimeForDisplay(nextTide.time, timeZone) : nextTide.time.toLocaleTimeString());
                const nextArrow = nextTide.type === 'H' ? '↑' : '↓';
                html += `Next${nextArrow}: ${nextHeight}@${nextTimeStr}`;
            }
            
            html += '</span>';
            html += '</div>';
        }
    }
    
    html += '</div>';
    
    return html;
}

/** NWS ridge loop GIF (same URL as NWS Resources → Radar). Shown in Full mode when setting enabled. */
function displayRadarSection(location, sectionAnchorId) {
    if (!location || !location.radarStation) return '';
    if (typeof localStorage !== 'undefined' && localStorage.getItem('forecastShowRadar') !== 'true') return '';
    const radarUrl = `https://radar.weather.gov/ridge/standard/${location.radarStation}_loop.gif`;
    const bust = (typeof appState !== 'undefined' && appState.radarGifBust != null) ? appState.radarGifBust : Date.now();
    const imgSrc = `${radarUrl}?_=${bust}`;
    let html = '<div class="radar-section">';
    html += renderSectionHeader('Radar', sectionAnchorId);
    html += `<a href="${radarUrl}" target="_blank" rel="noopener noreferrer" class="radar-section-link" aria-label="Open NWS radar loop in new tab">`;
    html += `<img src="${imgSrc}" alt="NWS radar loop for ${location.radarStation}" class="radar-section-img" loading="eager">`;
    html += '</a>';
    html += '</div>';
    return html;
}

// Display full weather report
// optionalLocationDisplayName: when provided (e.g. favorite custom name), used for Current Conditions header
function displayFullWeatherReport(weather, location, optionalLocationDisplayName) {
    let html = '';
    html += '<div id="forecast-anchor-top" class="forecast-section-anchor forecast-section-anchor-top" tabindex="-1" aria-hidden="true"></div>';
    html += displayCurrentConditions(weather, location, optionalLocationDisplayName, 'forecast-anchor-current');
    html += displayForecastText(weather.forecast.today.name, weather.forecast.today.text, 'forecast-anchor-today');
    if (weather.forecast.tomorrow.text) {
        html += displayForecastText(weather.forecast.tomorrow.name, weather.forecast.tomorrow.text, 'forecast-anchor-tomorrow');
    }
    html += displayRadarSection(location, 'forecast-anchor-radar');
    html += displayHourlyForecast(weather, location, 0, 12, false, 'forecast-anchor-hourly');
    html += displaySevenDayForecast(weather, location, false, 'forecast-anchor-daily');
    html += displayWeatherAlerts(weather.alerts, true, location.timeZone, 'forecast-anchor-alerts');
    if (typeof appState === 'undefined' || appState.enableWildfire) {
        html += displayWildFireInfo(weather.wildFires, 'forecast-anchor-wildfire');
    }
    html += displayLocationInfo(location, weather.noaaStation, 'forecast-anchor-location');
    return html;
}

// Display observations (history) mode
function displayObservations(observationsData, location) {
    if (!observationsData || observationsData.length === 0) {
        return '<div class="error-message">No historical observations available.</div>';
    }
    
    const cityName = truncateCityName(location.city, 20);
    let html = renderSectionHeader(`${cityName} Observations`, 'forecast-anchor-history-header');
    
    // Reverse the array so most recent observations appear first
    const reversedData = [...observationsData].reverse();
    
    reversedData.forEach((dayData, dayIndex) => {
        // Parse the date string (format: "yyyy-MM-dd") which represents a date in the location's timezone
        const [year, month, day] = dayData.date.split('-').map(Number);
        const dateStr = `${String(month).padStart(2, '0')}/${String(day).padStart(2, '0')}`;
        
        // Get day name in the location's timezone (not the user's timezone)
        // The date string "yyyy-MM-dd" represents a date in the location's timezone
        let dayName;
        let date; // Date object for moon phase and sunrise/sunset calculations
        if (location.timeZone) {
            // Find the UTC time that represents noon on the target date in the location's timezone
            // Start with a UTC date at noon on the target date
            const utcNoon = new Date(Date.UTC(year, month - 1, day, 12, 0, 0));
            
            // Use Intl.DateTimeFormat to check what date this represents in the location's timezone
            const dateFormatter = new Intl.DateTimeFormat('en-US', {
                timeZone: location.timeZone,
                year: 'numeric',
                month: '2-digit',
                day: '2-digit',
                hour: '2-digit',
                minute: '2-digit',
                hour12: false
            });
            
            // Search around noon UTC (±12 hours) to find the UTC time that represents
            // the target date in the location's timezone
            let foundDate = null;
            for (let offsetHours = -12; offsetHours <= 12; offsetHours++) {
                const testDate = new Date(utcNoon.getTime() + offsetHours * 60 * 60 * 1000);
                const parts = dateFormatter.formatToParts(testDate);
                const testYear = parseInt(parts.find(p => p.type === 'year').value);
                const testMonth = parseInt(parts.find(p => p.type === 'month').value) - 1;
                const testDay = parseInt(parts.find(p => p.type === 'day').value);
                
                if (testYear === year && testMonth === month - 1 && testDay === day) {
                    foundDate = testDate;
                    break;
                }
            }
            
            // Use the found date, or fall back to UTC noon
            date = foundDate || utcNoon;
            
            // Get day name in the location's timezone
            const dayFormatter = new Intl.DateTimeFormat('en-US', {
                timeZone: location.timeZone,
                weekday: 'long'
            });
            dayName = dayFormatter.format(date);
        } else {
            // No timezone, use local date
            date = new Date(year, month - 1, day);
            dayName = getDayName(date, false);
        }
        
        // Calculate moon phase for this day
        const moonPhaseInfo = calculateMoonPhase(date);
        const moonEmoji = moonPhaseInfo.emoji;
        
        html += `<div class="daily-item forecast-section-anchor" id="forecast-anchor-history-${dayIndex}" tabindex="-1">`;
        html += `<div class="daily-header">${dayName} (${dateStr}):</div>`;
        
        // Calculate sunrise/sunset for this specific observation date (use date only, not time)
        let sunriseStr = "";
        let sunsetStr = "";
        let dayLengthStr = "";
        if (location.lat && location.lon && location.timeZone) {
        // Use the location's date (not viewer local) for accurate sunrise/sunset calculation
        const dateLocal = location.timeZone ? convertToTimeZone(date, location.timeZone) : date;
        const dayDate = new Date(dateLocal.getFullYear(), dateLocal.getMonth(), dateLocal.getDate());
            const daySunTimes = calculateSunriseSunset(
                location.lat,
                location.lon,
                dayDate,
                location.timeZone
            );
            if (daySunTimes.sunrise) {
                // Format sunrise: date/time (MM/dd HH:mm) if polar night/day, otherwise time (24-hour format)
                // During polar night: shows next sunrise; during polar day: shows last sunrise
                sunriseStr = (daySunTimes.isPolarNight || daySunTimes.isPolarDay) ? formatSunriseDateForDisplay(daySunTimes.sunrise, location.timeZone) : formatTimeForDisplay(daySunTimes.sunrise, location.timeZone);
                // Show sunset if available (during polar night: last sunset; during polar day: next sunset)
                if (daySunTimes.sunset) {
                    sunsetStr = (daySunTimes.isPolarNight || daySunTimes.isPolarDay) ? formatSunriseDateForDisplay(daySunTimes.sunset, location.timeZone) : formatTimeForDisplay(daySunTimes.sunset, location.timeZone);
                    // Only show day length if not polar night/day (normal day)
                    if (!daySunTimes.isPolarNight && !daySunTimes.isPolarDay) {
                        dayLengthStr = formatDayLength(daySunTimes.sunrise, daySunTimes.sunset);
                    }
                }
            }
        }
        
        // Display sunrise/sunset/day length if available
        if (sunriseStr) {
            if (sunsetStr) {
                if (dayLengthStr) {
                    // Normal case: show sunrise, sunset, and day length
                    html += `<div class="condition-row"> Sunrise: <span class="forecast-text">${sunriseStr}</span> Sunset: <span class="forecast-text">${sunsetStr}</span> Day Length: <span class="forecast-text">${dayLengthStr}</span></div>`;
                } else {
                    // Polar night/day: show sunrise and sunset (with date/time), no day length
                    html += `<div class="condition-row"> Sunrise: <span class="forecast-text">${sunriseStr}</span> Sunset: <span class="forecast-text">${sunsetStr}</span></div>`;
                }
            } else {
                // Only sunrise available
                html += `<div class="condition-row"> Sunrise: <span class="forecast-text">${sunriseStr}</span></div>`;
            }
            html += '<div></div>'; // Line feed after day length (or sunrise/sunset)
        }
        
        // Temp line: H:{high}°F L:{low}°F with windchill/heat index if applicable
        html += '<div class="condition-row">';
        html += ' <span class="condition-label">Temp:</span>';
        
        if (dayData.highTemp !== null) {
            html += `<span class="condition-value ${getTempColor(dayData.highTemp)}">H:${formatTemp(dayData.highTemp)}</span>`;
        } else {
            html += '<span class="condition-value">H:N/A</span>';
        }
        
        // Calculate windchill, optional estimated WBGT, or heat index
        let windChill = null;
        let heatIndex = null;
        let wbgtVal = null;
        if (dayData.highTemp !== null && dayData.avgWindSpeed !== null) {
            const tempNum = dayData.highTemp;
            const windSpeedNum = dayData.avgWindSpeed;
            
            if (tempNum <= 50) {
                windChill = calculateWindChill(tempNum, windSpeedNum);
                if (windChill && Math.abs(tempNum - windChill) <= 1) {
                    windChill = null; // Only show if difference > 1°F
                }
            } else if (wbgtFeelsLikeEnabled() && dayData.avgHumidity !== null) {
                wbgtVal = calculateEstimatedWBGT(
                    tempNum,
                    dayData.avgHumidity,
                    windSpeedNum,
                    location.lat,
                    location.lon,
                    date,
                    true,
                    dayData.conditions
                );
                if (!shouldShowEstimatedWBGTBracket(tempNum, wbgtVal)) {
                    wbgtVal = null;
                }
            } else if (tempNum >= 80 && dayData.avgHumidity !== null) {
                heatIndex = calculateHeatIndex(tempNum, dayData.avgHumidity);
                if (heatIndex && Math.abs(heatIndex - tempNum) <= 1) {
                    heatIndex = null; // Only show if difference > 1°F
                }
            }
        }
        
        if (windChill) {
            html += ` <span class="condition-value">Windchill[<span class="temp-cold">${formatTemp(windChill)}</span>]</span>`;
        } else if (wbgtVal != null) {
            html += ` <span class="condition-value ${wbgtDisplayColorClass(wbgtVal)}">WBGT[${formatTemp(wbgtVal)}]</span>`;
        } else if (heatIndex) {
            html += ` <span class="condition-value">HeatIndex[<span class="${getTempColor(heatIndex)}">${formatTemp(heatIndex)}</span>]</span>`;
        }
        
        if (dayData.lowTemp !== null) {
            html += ` <span class="condition-value ${getTempColor(dayData.lowTemp)}">L:${formatTemp(dayData.lowTemp)}</span>`;
        } else {
            html += ' <span class="condition-value">L:N/A</span>';
        }
        
        html += '</div>';
        
        // Wind line: Color code avg and gust separately
        html += '<div class="condition-row">';
        html += '<span class="condition-label">Wind:</span>';
        
        const windDir = dayData.windDirection !== null ? getCardinalDirection(dayData.windDirection) : '';
        
        if (dayData.avgWindSpeed !== null) {
            const avgWindSpeedNum = Math.round(dayData.avgWindSpeed);
            const avgWindColor = getWindColor(avgWindSpeedNum);
            
            // Build wind display with separate color coding for avg and gust
            if (dayData.maxWindGust !== null) {
                // Show average with gust (preferred - most accurate)
                const maxWindGustNum = Math.round(dayData.maxWindGust);
                const gustWindColor = getWindColor(maxWindGustNum);
                html += `<span class="condition-value ${avgWindColor}">avg ${formatWindSpeed(dayData.avgWindSpeed)}</span>`;
                html += ` <span class="condition-value ${gustWindColor}">gust ${formatWindSpeed(dayData.maxWindGust)}</span>`;
                if (windDir) {
                    html += ` <span class="condition-value">${windDir}</span>`;
                }
            } else if (dayData.maxWindSpeed !== null) {
                // Show average with max sustained wind (fallback if no gust data)
                const maxWindSpeedNum = Math.round(dayData.maxWindSpeed);
                if (Math.abs(dayData.maxWindSpeed - dayData.avgWindSpeed) > 1) {
                    // Only show max if it differs significantly from avg
                    const maxWindColor = getWindColor(maxWindSpeedNum);
                    html += `<span class="condition-value ${avgWindColor}">avg ${formatWindSpeed(dayData.avgWindSpeed)}</span>`;
                    html += ` <span class="condition-value ${maxWindColor}">max ${formatWindSpeed(dayData.maxWindSpeed)}</span>`;
                    if (windDir) {
                        html += ` <span class="condition-value">${windDir}</span>`;
                    }
                } else {
                    // If max and avg are similar, just show avg
                    html += `<span class="condition-value ${avgWindColor}">avg ${formatWindSpeed(dayData.avgWindSpeed)}</span>`;
                    if (windDir) {
                        html += ` <span class="condition-value">${windDir}</span>`;
                    }
                }
            } else {
                // Just show average if no max/gust data
                html += `<span class="condition-value ${avgWindColor}">avg ${formatWindSpeed(dayData.avgWindSpeed)}</span>`;
                if (windDir) {
                    html += ` <span class="condition-value">${windDir}</span>`;
                }
            }
        } else if (dayData.maxWindSpeed !== null) {
            // Fallback to max if avg not available
            const maxWindSpeedNum = Math.round(dayData.maxWindSpeed);
            const maxWindColor = getWindColor(maxWindSpeedNum);
            html += `<span class="condition-value ${maxWindColor}">max ${formatWindSpeed(dayData.maxWindSpeed)}</span>`;
            if (windDir) {
                html += ` <span class="condition-value">${windDir}</span>`;
            }
        } else if (dayData.maxWindGust !== null) {
            // Fallback to gust if available
            const maxWindGustNum = Math.round(dayData.maxWindGust);
            const gustWindColor = getWindColor(maxWindGustNum);
            html += `<span class="condition-value ${gustWindColor}">gust ${formatWindSpeed(dayData.maxWindGust)}</span>`;
            if (windDir) {
                html += ` <span class="condition-value">${windDir}</span>`;
            }
        } else {
            html += '<span class="condition-value">N/A</span>';
        }
        
        html += '</div>';
        
        // Pressure line (only when data available; no row when missing)
        if (dayData.pressure != null) {
            html += '<div class="condition-row">';
            html += '<span class="condition-label">Pressure:</span>';
            html += `<span class="condition-value ${getPressureColor(dayData.pressure)}">${formatPressure(dayData.pressure)}</span>`;
            html += '</div>';
        }
        
        // Precipitation line: Precip: {total}" or mm if metric
        if (dayData.totalPrecipitation > 0) {
            html += '<div class="condition-row">';
            html += '<span class="condition-label">Precip:</span>';
            html += `<span class="condition-value ${getPrecipColor(dayData.totalPrecipitation * 100)}">${formatPrecipInches(dayData.totalPrecipitation)}</span>`;
            html += '</div>';
        }
        
        // Humidity line: Humidity: {avg}% RH
        if (dayData.avgHumidity !== null) {
            html += '<div class="condition-row">';
            html += '<span class="condition-label">Humidity:</span>';
            html += `<span class="condition-value ${getHumidityColor(dayData.avgHumidity)}">${Math.round(dayData.avgHumidity)}% RH</span>`;
            html += '</div>';
        }
        
        // Conditions line (Clouds on same line when available): Conditions: {description} Clouds: {summary}
        html += '<div></div>'; // Line feed before moon phase icon
        html += '<div class="condition-row">';
        html += `<span class="condition-label">${moonEmoji} Conditions:</span>`;
        html += `<span class="condition-value forecast-text">${dayData.conditions}</span>`;
        if (dayData.cloudSummary != null && (typeof dayData.cloudSummary === 'object' ? dayData.cloudSummary.amount : String(dayData.cloudSummary).trim())) {
            html += ' <span class="condition-label">Clouds:</span>';
            html += ` <span class="condition-value forecast-text">${formatCloudSummary(dayData.cloudSummary)}</span>`;
        }
        html += '</div>';
        
        html += '</div>';
    });
    
    return html;
}

