// Utility functions for weather calculations and formatting

const DATA_STALE_THRESHOLD_MS = 5 * 60 * 1000; // 5 minutes
/** Skip re-fetching 7-day observation history while fresher than this (weather still uses DATA_STALE_THRESHOLD_MS). */
const OBSERVATIONS_STALE_MS = 60 * 60 * 1000; // 1 hour
/** Max hourly periods retained in processed weather (rain/wind outlooks use up to 96). */
const RETAINED_HOURLY_PERIODS = 96;

// Unit conversion helpers for metric display (data remains in US units internally)
function tempFtoC(f) {
    if (f == null || isNaN(f)) return null;
    return Math.round((f - 32) * 5 / 9 * 10) / 10;
}
function mphToMps(mph) {
    if (mph == null || isNaN(mph)) return null;
    return Math.round(mph * 0.44704 * 10) / 10;
}
function inHgToHpa(inHg) {
    if (inHg == null || isNaN(inHg)) return null;
    return Math.round(inHg * 33.8639);
}
function ftToM(ft) {
    if (ft == null || isNaN(ft)) return null;
    return Math.round(ft * 0.3048);
}
function miToKm(mi) {
    if (mi == null || isNaN(mi)) return null;
    return Math.round(mi * 1.60934 * 100) / 100;
}
function inToMm(inches) {
    if (inches == null || isNaN(inches)) return null;
    return Math.round(inches * 25.4 * 10) / 10;
}

// Convert degrees to radians
function toRadians(deg) {
    return Math.PI * deg / 180.0;
}

// Convert radians to degrees
function toDegrees(rad) {
    return 180.0 * rad / Math.PI;
}

// Calculate sunrise and sunset times using NOAA astronomical algorithms
function calculateSunriseSunset(latitude, longitude, date, timeZoneId) {
    const zenithDegrees = 90.833; // Includes standard atmospheric refraction
    
    const latRad = toRadians(latitude);
    const dayOfYear = getDayOfYear(date);
    
    // Fractional year (radians) for day N at 12:00
    const gamma = 2.0 * Math.PI * (dayOfYear - 1) / 365.0;
    
    // Equation of time (minutes) - NOAA approximation
    const equationOfTime = 229.18 * (
        0.000075 + 
        0.001868 * Math.cos(gamma) - 
        0.032077 * Math.sin(gamma) - 
        0.014615 * Math.cos(2 * gamma) - 
        0.040849 * Math.sin(2 * gamma)
    );
    
    // Solar declination (radians) - NOAA series
    const declination = 0.006918 - 
        0.399912 * Math.cos(gamma) + 
        0.070257 * Math.sin(gamma) - 
        0.006758 * Math.cos(2 * gamma) + 
        0.000907 * Math.sin(2 * gamma) - 
        0.002697 * Math.cos(3 * gamma) + 
        0.00148 * Math.sin(3 * gamma);
    
    // Hour angle for the sun at sunrise/sunset
    const cosH = (Math.cos(toRadians(zenithDegrees)) - Math.sin(latRad) * Math.sin(declination)) / 
                 (Math.cos(latRad) * Math.cos(declination));
    
    if (cosH > 1) {
        // Polar night - no sunrise today, find next sunrise and last sunset
        let nextSunrise = null;
        let lastSunset = null;
        const maxDaysToCheck = 180; // Check up to 6 months ahead/back
        
        // Find next sunrise (forward)
        for (let dayOffset = 1; dayOffset <= maxDaysToCheck; dayOffset++) {
            const checkDate = new Date(date);
            checkDate.setDate(checkDate.getDate() + dayOffset);
            const checkDayOfYear = getDayOfYear(checkDate);
            const checkGamma = 2.0 * Math.PI * (checkDayOfYear - 1) / 365.0;
            const checkDeclination = 0.006918 - 
                0.399912 * Math.cos(checkGamma) + 
                0.070257 * Math.sin(checkGamma) - 
                0.006758 * Math.cos(2 * checkGamma) + 
                0.000907 * Math.sin(2 * checkGamma) - 
                0.002697 * Math.cos(3 * checkGamma) + 
                0.00148 * Math.sin(3 * checkGamma);
            const checkCosH = (Math.cos(toRadians(zenithDegrees)) - Math.sin(latRad) * Math.sin(checkDeclination)) / 
                             (Math.cos(latRad) * Math.cos(checkDeclination));
            
            if (checkCosH <= 1) {
                // Found a day with sunrise
                const checkH = Math.acos(Math.min(1.0, Math.max(-1.0, checkCosH)));
                const checkHdeg = toDegrees(checkH);
                const checkEquationOfTime = 229.18 * (
                    0.000075 + 
                    0.001868 * Math.cos(checkGamma) - 
                    0.032077 * Math.sin(checkGamma) - 
                    0.014615 * Math.cos(2 * checkGamma) - 
                    0.040849 * Math.sin(2 * checkGamma)
                );
                const checkSolarNoonUtcMin = 720.0 - 4.0 * longitude - checkEquationOfTime;
                let checkSunriseUtcMin = checkSolarNoonUtcMin - 4.0 * checkHdeg;
                
                while (checkSunriseUtcMin < 0) checkSunriseUtcMin += 1440;
                while (checkSunriseUtcMin >= 1440) checkSunriseUtcMin -= 1440;
                
                const checkUtcMidnight = new Date(Date.UTC(checkDate.getUTCFullYear(), checkDate.getUTCMonth(), checkDate.getUTCDate(), 0, 0, 0));
                const checkSunriseUtc = new Date(checkUtcMidnight.getTime() + checkSunriseUtcMin * 60000);
                // Keep as UTC; display helpers format with the target timeZone
                nextSunrise = checkSunriseUtc;
                break;
            }
        }
        
        // Find last sunset (backward)
        for (let dayOffset = -1; dayOffset >= -maxDaysToCheck; dayOffset--) {
            const checkDate = new Date(date);
            checkDate.setDate(checkDate.getDate() + dayOffset);
            const checkDayOfYear = getDayOfYear(checkDate);
            const checkGamma = 2.0 * Math.PI * (checkDayOfYear - 1) / 365.0;
            const checkDeclination = 0.006918 - 
                0.399912 * Math.cos(checkGamma) + 
                0.070257 * Math.sin(checkGamma) - 
                0.006758 * Math.cos(2 * checkGamma) + 
                0.000907 * Math.sin(2 * checkGamma) - 
                0.002697 * Math.cos(3 * checkGamma) + 
                0.00148 * Math.sin(3 * checkGamma);
            const checkCosH = (Math.cos(toRadians(zenithDegrees)) - Math.sin(latRad) * Math.sin(checkDeclination)) / 
                             (Math.cos(latRad) * Math.cos(checkDeclination));
            
            if (checkCosH <= 1) {
                // Found a day with sunset
                const checkH = Math.acos(Math.min(1.0, Math.max(-1.0, checkCosH)));
                const checkHdeg = toDegrees(checkH);
                const checkEquationOfTime = 229.18 * (
                    0.000075 + 
                    0.001868 * Math.cos(checkGamma) - 
                    0.032077 * Math.sin(checkGamma) - 
                    0.014615 * Math.cos(2 * checkGamma) - 
                    0.040849 * Math.sin(2 * checkGamma)
                );
                const checkSolarNoonUtcMin = 720.0 - 4.0 * longitude - checkEquationOfTime;
                let checkSunsetUtcMin = checkSolarNoonUtcMin + 4.0 * checkHdeg;
                
                while (checkSunsetUtcMin < 0) checkSunsetUtcMin += 1440;
                while (checkSunsetUtcMin >= 1440) checkSunsetUtcMin -= 1440;
                
                const checkUtcMidnight = new Date(Date.UTC(checkDate.getUTCFullYear(), checkDate.getUTCMonth(), checkDate.getUTCDate(), 0, 0, 0));
                const checkSunsetUtc = new Date(checkUtcMidnight.getTime() + checkSunsetUtcMin * 60000);
                // Keep as UTC; display helpers format with the target timeZone
                lastSunset = checkSunsetUtc;
                break;
            }
        }
        
        return { sunrise: nextSunrise, sunset: lastSunset, isPolarNight: true, isPolarDay: false };
    }
    if (cosH < -1) {
        // Polar day - no sunset today, find next sunset and last sunrise
        let nextSunset = null;
        let lastSunrise = null;
        const maxDaysToCheck = 180; // Check up to 6 months ahead/back
        
        // Find next sunset (forward)
        for (let dayOffset = 1; dayOffset <= maxDaysToCheck; dayOffset++) {
            const checkDate = new Date(date);
            checkDate.setDate(checkDate.getDate() + dayOffset);
            const checkDayOfYear = getDayOfYear(checkDate);
            const checkGamma = 2.0 * Math.PI * (checkDayOfYear - 1) / 365.0;
            const checkDeclination = 0.006918 - 
                0.399912 * Math.cos(checkGamma) + 
                0.070257 * Math.sin(checkGamma) - 
                0.006758 * Math.cos(2 * checkGamma) + 
                0.000907 * Math.sin(2 * checkGamma) - 
                0.002697 * Math.cos(3 * checkGamma) + 
                0.00148 * Math.sin(3 * checkGamma);
            const checkCosH = (Math.cos(toRadians(zenithDegrees)) - Math.sin(latRad) * Math.sin(checkDeclination)) / 
                             (Math.cos(latRad) * Math.cos(checkDeclination));
            
            if (checkCosH <= 1) {
                // Found a day with sunset
                const checkH = Math.acos(Math.min(1.0, Math.max(-1.0, checkCosH)));
                const checkHdeg = toDegrees(checkH);
                const checkEquationOfTime = 229.18 * (
                    0.000075 + 
                    0.001868 * Math.cos(checkGamma) - 
                    0.032077 * Math.sin(checkGamma) - 
                    0.014615 * Math.cos(2 * checkGamma) - 
                    0.040849 * Math.sin(2 * checkGamma)
                );
                const checkSolarNoonUtcMin = 720.0 - 4.0 * longitude - checkEquationOfTime;
                let checkSunsetUtcMin = checkSolarNoonUtcMin + 4.0 * checkHdeg;
                
                while (checkSunsetUtcMin < 0) checkSunsetUtcMin += 1440;
                while (checkSunsetUtcMin >= 1440) checkSunsetUtcMin -= 1440;
                
                const checkUtcMidnight = new Date(Date.UTC(checkDate.getUTCFullYear(), checkDate.getUTCMonth(), checkDate.getUTCDate(), 0, 0, 0));
                const checkSunsetUtc = new Date(checkUtcMidnight.getTime() + checkSunsetUtcMin * 60000);
                // Keep as UTC; display helpers format with the target timeZone
                nextSunset = checkSunsetUtc;
                break;
            }
        }
        
        // Find last sunrise (backward)
        for (let dayOffset = -1; dayOffset >= -maxDaysToCheck; dayOffset--) {
            const checkDate = new Date(date);
            checkDate.setDate(checkDate.getDate() + dayOffset);
            const checkDayOfYear = getDayOfYear(checkDate);
            const checkGamma = 2.0 * Math.PI * (checkDayOfYear - 1) / 365.0;
            const checkDeclination = 0.006918 - 
                0.399912 * Math.cos(checkGamma) + 
                0.070257 * Math.sin(checkGamma) - 
                0.006758 * Math.cos(2 * checkGamma) + 
                0.000907 * Math.sin(2 * checkGamma) - 
                0.002697 * Math.cos(3 * checkGamma) + 
                0.00148 * Math.sin(3 * checkGamma);
            const checkCosH = (Math.cos(toRadians(zenithDegrees)) - Math.sin(latRad) * Math.sin(checkDeclination)) / 
                             (Math.cos(latRad) * Math.cos(checkDeclination));
            
            if (checkCosH <= 1) {
                // Found a day with sunrise
                const checkH = Math.acos(Math.min(1.0, Math.max(-1.0, checkCosH)));
                const checkHdeg = toDegrees(checkH);
                const checkEquationOfTime = 229.18 * (
                    0.000075 + 
                    0.001868 * Math.cos(checkGamma) - 
                    0.032077 * Math.sin(checkGamma) - 
                    0.014615 * Math.cos(2 * checkGamma) - 
                    0.040849 * Math.sin(2 * checkGamma)
                );
                const checkSolarNoonUtcMin = 720.0 - 4.0 * longitude - checkEquationOfTime;
                let checkSunriseUtcMin = checkSolarNoonUtcMin - 4.0 * checkHdeg;
                
                while (checkSunriseUtcMin < 0) checkSunriseUtcMin += 1440;
                while (checkSunriseUtcMin >= 1440) checkSunriseUtcMin -= 1440;
                
                const checkUtcMidnight = new Date(Date.UTC(checkDate.getUTCFullYear(), checkDate.getUTCMonth(), checkDate.getUTCDate(), 0, 0, 0));
                const checkSunriseUtc = new Date(checkUtcMidnight.getTime() + checkSunriseUtcMin * 60000);
                // Keep as UTC; display helpers format with the target timeZone
                lastSunrise = checkSunriseUtc;
                break;
            }
        }
        
        return { sunrise: lastSunrise, sunset: nextSunset, isPolarNight: false, isPolarDay: true };
    }
    
    const H = Math.acos(Math.min(1.0, Math.max(-1.0, cosH)));
    const Hdeg = toDegrees(H);
    
    // Solar noon in minutes from UTC midnight
    const solarNoonUtcMin = 720.0 - 4.0 * longitude - equationOfTime;
    
    // Sunrise/Sunset in minutes from UTC midnight
    const sunriseUtcMin = solarNoonUtcMin - 4.0 * Hdeg;
    const sunsetUtcMin = solarNoonUtcMin + 4.0 * Hdeg;
    
    // Normalize to 0..1440 range
    let sunriseMin = sunriseUtcMin;
    let sunsetMin = sunsetUtcMin;
    while (sunriseMin < 0) sunriseMin += 1440;
    while (sunriseMin >= 1440) sunriseMin -= 1440;
    while (sunsetMin < 0) sunsetMin += 1440;
    while (sunsetMin >= 1440) sunsetMin -= 1440;
    
    // Build UTC DateTimes
    // Use UTC methods to ensure consistent calculation regardless of input date timezone
    const utcMidnight = new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate(), 0, 0, 0));
    const sunriseUtc = new Date(utcMidnight.getTime() + sunriseMin * 60000);
    const sunsetUtc = new Date(utcMidnight.getTime() + sunsetMin * 60000);
    
    return {
        // Keep as UTC; downstream formatters apply the correct timeZone for display
        sunrise: sunriseUtc,
        sunset: sunsetUtc,
        isPolarDay: false,
        isPolarNight: false
    };
}

// Get day of year (1-365/366)
// Works correctly with both UTC and local dates
function getDayOfYear(date) {
    // Use UTC methods to ensure consistent calculation regardless of timezone
    const year = date.getUTCFullYear();
    const start = new Date(Date.UTC(year, 0, 0));
    const diff = date - start;
    return Math.floor(diff / (1000 * 60 * 60 * 24));
}

// Calculate clear-sky solar irradiance (GHI) in W/m² at a given time and location (NOAA-based)
function getSolarIrradiance(latitude, longitude, date) {
    const latRad = toRadians(latitude);
    const utcNow = new Date(date.getTime());
    const dateOnly = new Date(Date.UTC(utcNow.getUTCFullYear(), utcNow.getUTCMonth(), utcNow.getUTCDate(), 0, 0, 0));
    const dayOfYear = getDayOfYear(dateOnly);
    const gamma = 2.0 * Math.PI * (dayOfYear - 1) / 365.0;
    const equationOfTime = 229.18 * (0.000075 + 0.001868 * Math.cos(gamma) - 0.032077 * Math.sin(gamma) - 0.014615 * Math.cos(2 * gamma) - 0.040849 * Math.sin(2 * gamma));
    const declination = 0.006918 - 0.399912 * Math.cos(gamma) + 0.070257 * Math.sin(gamma) - 0.006758 * Math.cos(2 * gamma) + 0.000907 * Math.sin(2 * gamma) - 0.002697 * Math.cos(3 * gamma) + 0.00148 * Math.sin(3 * gamma);
    const solarNoonUtcMin = 720.0 - 4.0 * longitude - equationOfTime;
    const utcMinutesFromMidnight = utcNow.getUTCHours() * 60 + utcNow.getUTCMinutes() + utcNow.getUTCSeconds() / 60.0;
    const hourAngleDeg = (utcMinutesFromMidnight - solarNoonUtcMin) / 4.0;
    const hourAngleRad = toRadians(hourAngleDeg);
    const cosZenith = Math.sin(latRad) * Math.sin(declination) + Math.cos(latRad) * Math.cos(declination) * Math.cos(hourAngleRad);
    if (cosZenith <= 0) return 0;
    const ghi = 1000.0 * cosZenith;
    return Math.round(ghi);
}

// Returns solar noon in UTC for a given date (same NOAA math as getSolarIrradiance)
function getSolarNoonForDate(latitude, longitude, date) {
    const dateOnly = new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate(), 0, 0, 0));
    const dayOfYear = getDayOfYear(dateOnly);
    const gamma = 2.0 * Math.PI * (dayOfYear - 1) / 365.0;
    const equationOfTime = 229.18 * (0.000075 + 0.001868 * Math.cos(gamma) - 0.032077 * Math.sin(gamma) - 0.014615 * Math.cos(2 * gamma) - 0.040849 * Math.sin(2 * gamma));
    const solarNoonUtcMin = 720.0 - 4.0 * longitude - equationOfTime;
    const solarNoonUtc = new Date(dateOnly.getTime() + solarNoonUtcMin * 60000);
    return solarNoonUtc;
}

// Build formatted solar irradiance summary (current + peak at solar noon)
function getSolarIrradianceSummary(latitude, longitude, currentTimeDateTime, timeZoneId) {
    if ((latitude === 0 && longitude === 0) || !timeZoneId || !currentTimeDateTime) return null;
    try {
        const solarWm2 = getSolarIrradiance(latitude, longitude, currentTimeDateTime);
        const solarNoonUtc = getSolarNoonForDate(latitude, longitude, currentTimeDateTime);
        const peakWm2 = getSolarIrradiance(latitude, longitude, solarNoonUtc);
        const solarNoonLocalStr = formatTimeForDisplay(solarNoonUtc, timeZoneId);
        return `${solarWm2}W/m² [${peakWm2}W/m² @ ${solarNoonLocalStr}]`;
    } catch (e) {
        return null;
    }
}

// Solar elevation angle (degrees) at a given time/location (NOAA approximation)
function getSolarElevationDegrees(latitude, longitude, date) {
    const latRad = toRadians(latitude);
    const utcNow = new Date(date.getTime());
    const dateOnly = new Date(Date.UTC(utcNow.getUTCFullYear(), utcNow.getUTCMonth(), utcNow.getUTCDate(), 0, 0, 0));
    const dayOfYear = getDayOfYear(dateOnly);
    const gamma = 2.0 * Math.PI * (dayOfYear - 1) / 365.0;
    const equationOfTime = 229.18 * (
        0.000075 +
        0.001868 * Math.cos(gamma) -
        0.032077 * Math.sin(gamma) -
        0.014615 * Math.cos(2 * gamma) -
        0.040849 * Math.sin(2 * gamma)
    );
    const declination = 0.006918 -
        0.399912 * Math.cos(gamma) +
        0.070257 * Math.sin(gamma) -
        0.006758 * Math.cos(2 * gamma) +
        0.000907 * Math.sin(2 * gamma) -
        0.002697 * Math.cos(3 * gamma) +
        0.00148 * Math.sin(3 * gamma);
    const solarNoonUtcMin = 720.0 - 4.0 * longitude - equationOfTime;
    const utcMinutesFromMidnight = utcNow.getUTCHours() * 60 + utcNow.getUTCMinutes() + utcNow.getUTCSeconds() / 60.0;
    const hourAngleDeg = (utcMinutesFromMidnight - solarNoonUtcMin) / 4.0;
    const hourAngleRad = toRadians(hourAngleDeg);
    const sinElevation = Math.sin(latRad) * Math.sin(declination) +
        Math.cos(latRad) * Math.cos(declination) * Math.cos(hourAngleRad);
    return toDegrees(Math.asin(Math.max(-1, Math.min(1, sinElevation))));
}

function isElevationWithinBand(elevationDeg, minDeg, maxDeg) {
    return elevationDeg >= minDeg && elevationDeg <= maxDeg;
}

function refineBandBoundary(latitude, longitude, insideTime, outsideTime, minDeg, maxDeg) {
    let inside = new Date(insideTime.getTime());
    let outside = new Date(outsideTime.getTime());
    for (let i = 0; i < 16; i++) {
        const mid = new Date((inside.getTime() + outside.getTime()) / 2);
        const midElev = getSolarElevationDegrees(latitude, longitude, mid);
        if (isElevationWithinBand(midElev, minDeg, maxDeg)) {
            inside = mid;
        } else {
            outside = mid;
        }
    }
    return outside;
}

function getSunElevationBandState(latitude, longitude, nowDateTime, minDeg, maxDeg, lookAheadHours = 240) {
    const now = new Date(nowDateTime.getTime());
    const stepMs = 5 * 60 * 1000;
    const limit = now.getTime() + (lookAheadHours * 60 * 60 * 1000);
    const nowElev = getSolarElevationDegrees(latitude, longitude, now);
    const activeNow = isElevationWithinBand(nowElev, minDeg, maxDeg);
    const result = {
        isActive: activeNow,
        activeUntil: null,
        nextStart: null,
        nextEnd: null
    };

    if (activeNow) {
        let prev = now;
        for (let t = now.getTime() + stepMs; t <= limit; t += stepMs) {
            const probe = new Date(t);
            const elev = getSolarElevationDegrees(latitude, longitude, probe);
            if (!isElevationWithinBand(elev, minDeg, maxDeg)) {
                result.activeUntil = refineBandBoundary(latitude, longitude, prev, probe, minDeg, maxDeg);
                break;
            }
            prev = probe;
        }
        return result;
    }

    // Find next start, then end.
    let prev = now;
    let prevInBand = false;
    for (let t = now.getTime() + stepMs; t <= limit; t += stepMs) {
        const probe = new Date(t);
        const elev = getSolarElevationDegrees(latitude, longitude, probe);
        const inBand = isElevationWithinBand(elev, minDeg, maxDeg);
        if (!prevInBand && inBand) {
            result.nextStart = refineBandBoundary(latitude, longitude, probe, prev, minDeg, maxDeg);
            break;
        }
        prevInBand = inBand;
        prev = probe;
    }

    if (!result.nextStart) {
        return result;
    }

    prev = result.nextStart;
    for (let t = result.nextStart.getTime() + stepMs; t <= limit; t += stepMs) {
        const probe = new Date(t);
        const elev = getSolarElevationDegrees(latitude, longitude, probe);
        if (!isElevationWithinBand(elev, minDeg, maxDeg)) {
            result.nextEnd = refineBandBoundary(latitude, longitude, prev, probe, minDeg, maxDeg);
            break;
        }
        prev = probe;
    }

    return result;
}

// Golden hour: +6 to -4 degrees; Blue hour: -4 to -8 degrees
function getMagicHoursSummary(latitude, longitude, nowDateTime) {
    if (latitude == null || longitude == null || !nowDateTime) return null;
    const lat = Number(latitude);
    const lon = Number(longitude);
    if (isNaN(lat) || isNaN(lon)) return null;

    return {
        golden: getSunElevationBandState(lat, lon, nowDateTime, -4, 6),
        blue: getSunElevationBandState(lat, lon, nowDateTime, -8, -4)
    };
}

// Convert UTC date to timezone (simplified - uses Intl.DateTimeFormat)
function convertToTimeZone(date, timeZoneId) {
    if (!timeZoneId) return date;
    
    try {
        const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            year: 'numeric',
            month: '2-digit',
            day: '2-digit',
            hour: '2-digit',
            minute: '2-digit',
            second: '2-digit',
            hour12: false
        });
        
        const parts = formatter.formatToParts(date);
        const year = parseInt(parts.find(p => p.type === 'year').value);
        const month = parseInt(parts.find(p => p.type === 'month').value) - 1;
        const day = parseInt(parts.find(p => p.type === 'day').value);
        const hour = parseInt(parts.find(p => p.type === 'hour').value);
        const minute = parseInt(parts.find(p => p.type === 'minute').value);
        const second = parseInt(parts.find(p => p.type === 'second').value);
        
        return new Date(year, month, day, hour, minute, second);
    } catch (error) {
        return date;
    }
}

// Calculate moon phase using astronomical method
function calculateMoonPhase(date) {
    const knownNewMoon = new Date(Date.UTC(2000, 0, 6, 18, 14, 0));
    const lunarCycle = 29.53058867;
    
    // Calculate phase (0-1 range)
    const daysSince = (date.getTime() - knownNewMoon.getTime()) / (1000 * 60 * 60 * 24);
    const currentCycle = daysSince % lunarCycle;
    const phase = currentCycle / lunarCycle;
    
    // Determine phase name and emoji
    let phaseName = "";
    let emoji = "";
    
    if (phase < 0.125) {
        phaseName = "New Moon";
        emoji = "🌑";
    } else if (phase < 0.25) {
        phaseName = "Waxing Crescent";
        emoji = "🌒";
    } else if (phase < 0.375) {
        phaseName = "First Quarter";
        emoji = "🌓";
    } else if (phase < 0.48) {
        phaseName = "Waxing Gibbous";
        emoji = "🌔";
    } else if (phase < 0.52) {
        phaseName = "Full Moon";
        emoji = "🌕";
    } else if (phase < 0.75) {
        phaseName = "Waning Gibbous";
        emoji = "🌖";
    } else if (phase < 0.875) {
        phaseName = "Last Quarter";
        emoji = "🌗";
    } else {
        phaseName = "Waning Crescent";
        emoji = "🌘";
    }
    
    // Calculate next full moon
    const daysUntilNextFullMoon = (14.77 - currentCycle) % lunarCycle;
    const nextFullMoonDays = daysUntilNextFullMoon <= 0 ? daysUntilNextFullMoon + lunarCycle : daysUntilNextFullMoon;
    const nextFullMoonDate = new Date(date.getTime() + nextFullMoonDays * 24 * 60 * 60 * 1000);
    
    // Calculate next new moon
    const daysUntilNextNewMoon = lunarCycle - currentCycle;
    const nextNewMoonDate = new Date(date.getTime() + daysUntilNextNewMoon * 24 * 60 * 60 * 1000);
    
    return {
        name: phaseName,
        emoji: emoji,
        isFullMoon: phase >= 0.48 && phase < 0.52,
        isNewMoon: phase < 0.125,
        showNextFullMoon: phase < 0.48,
        showNextNewMoon: phase >= 0.52,
        nextFullMoon: formatDate(nextFullMoonDate),
        nextNewMoon: formatDate(nextNewMoonDate)
    };
}

// Format date as MM/dd/yyyy
function formatDate(date) {
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    const year = date.getFullYear();
    return `${month}/${day}/${year}`;
}

function formatOrdinalDayOfMonth(day) {
    const n = parseInt(day, 10);
    if (isNaN(n)) return String(day);
    const mod100 = n % 100;
    if (mod100 >= 11 && mod100 <= 13) return `${n}th`;
    switch (n % 10) {
        case 1: return `${n}st`;
        case 2: return `${n}nd`;
        case 3: return `${n}rd`;
        default: return `${n}th`;
    }
}

function formatHourlyTimeColumnHeader(periods, startIndex, endIndex, timeZoneId) {
    if (!periods?.length || startIndex >= endIndex) return 'Time';
    const dayOrdinals = [];
    const seen = new Set();
    for (let i = startIndex; i < endIndex; i++) {
        const periodTime = new Date(periods[i].startTime);
        let dayKey;
        let dayNum;
        if (timeZoneId) {
            dayKey = new Intl.DateTimeFormat('en-CA', {
                timeZone: timeZoneId,
                year: 'numeric',
                month: '2-digit',
                day: '2-digit',
            }).format(periodTime);
            dayNum = parseInt(dayKey.split('-')[2], 10);
        } else {
            dayKey = `${periodTime.getFullYear()}-${periodTime.getMonth()}-${periodTime.getDate()}`;
            dayNum = periodTime.getDate();
        }
        if (!seen.has(dayKey)) {
            seen.add(dayKey);
            dayOrdinals.push(formatOrdinalDayOfMonth(dayNum));
        }
    }
    if (!dayOrdinals.length) return 'Time';
    if (dayOrdinals.length === 1) return `Time (${dayOrdinals[0]})`;
    return `Time (${dayOrdinals.join('-')})`;
}

// Extract numeric wind speed from wind speed string
function getWindSpeed(windString) {
    if (!windString) return 0;
    const match = windString.match(/(\d+)/);
    return match ? parseInt(match[1]) : 0;
}

// Calculate wind chill using NWS formula
function calculateWindChill(tempF, windSpeedMph) {
    // Wind chill only applies when temp <= 50°F and wind speed >= 3 mph
    if (tempF > 50 || windSpeedMph < 3) {
        return null;
    }
    
    // NWS Wind Chill Formula
    const windChill = 35.74 + 
        (0.6215 * tempF) - 
        (35.75 * Math.pow(windSpeedMph, 0.16)) + 
        (0.4275 * tempF * Math.pow(windSpeedMph, 0.16));
    
    return Math.round(windChill);
}

/**
 * Phase-1 heuristic: map NWS shortForecast / observation text to clear-sky transmittance (0–1).
 * Not meteorological truth — rough categories for estimated outdoor WBGT solar term only.
 */
function solarTransmittanceFromForecastText(shortForecastOrText, isDaytime) {
    if (!isDaytime) return 0;
    const raw = (shortForecastOrText == null ? '' : String(shortForecastOrText)).toLowerCase();
    if (!raw.trim()) return 0.75;
    const s = raw;
    if (/\b(tornado|hurricane|blizzard)\b/.test(s)) return 0.12;
    if (/\b(thunder|t-storm|tstorm|lightning)\b/.test(s)) return 0.18;
    if (/\b(snow|sleet|hail|ice|freezing|wintry)\b/.test(s)) return 0.2;
    if (/\b(shower|rain|drizzle|precip|storm)\b/.test(s)) return 0.22;
    if (/\b(fog|mist|haze|smoke|dust)\b/.test(s)) return 0.35;
    if (/\bovercast\b/.test(s)) return 0.28;
    if (/\bcloudy\b/.test(s) && !/\bpartly\b/.test(s) && !/\bmostly\b/.test(s)) return 0.32;
    if (/\bmostly\s+cloudy\b/.test(s)) return 0.48;
    if (/\bpartly\s+(cloudy|sunny)\b/.test(s) || /\bpartly\s+cloud\b/.test(s)) return 0.72;
    if (/\bscattered\b|\bbroken\b/.test(s)) return 0.72;
    if (/\bmostly\s+sunny\b|\bfew\b/.test(s)) return 0.88;
    if (/\bclear\b|\bfair\b|\bsunny\b/.test(s)) return 1;
    return 0.75;
}

/**
 * Estimated outdoor WBGT (°F): Stull wet-bulb (Bull. AMS 2011, eq. 1) + simplified globe term from
 * clear-sky GHI × forecast-text transmittance and wind. Not instrumented WBGT.
 */
function calculateEstimatedWBGT(tempF, humidityPct, windMph, lat, lon, atDate, isDaytime, skyText) {
    if (tempF == null || !Number.isFinite(tempF) || tempF <= 50) return null;
    let rh = Number(humidityPct);
    if (!Number.isFinite(rh)) return null;
    rh = Math.min(100, Math.max(1, rh));
    const at = atDate instanceof Date ? atDate : (atDate ? new Date(atDate) : new Date());
    const TaC = (tempF - 32) * (5 / 9);
    const RH = rh;
    const TwC =
        TaC * Math.atan(0.151977 * Math.sqrt(RH + 8.313659)) +
        Math.atan(TaC + RH) -
        Math.atan(RH - 1.676331) +
        0.00391838 * Math.pow(RH, 1.5) * Math.atan(0.023101 * RH) -
        4.686035;
    if (!Number.isFinite(TwC)) return null;
    let effectiveSolar = 0;
    if (lat != null && lon != null && Number.isFinite(lat) && Number.isFinite(lon)) {
        const clearGhi = getSolarIrradiance(lat, lon, at);
        const f = solarTransmittanceFromForecastText(skyText, !!isDaytime);
        effectiveSolar = clearGhi * f;
    }
    const vMps = Math.max(0, (windMph || 0) * 0.44704);
    const globeExcess =
        effectiveSolar > 0
            ? Math.min(14, effectiveSolar / 85 / (0.55 + 0.35 * Math.sqrt(vMps + 0.5)))
            : 0;
    const TgC = TaC + globeExcess;
    const wbgtC = 0.7 * TwC + 0.2 * TgC + 0.1 * TaC;
    const wbgtF = wbgtC * (9 / 5) + 32;
    return Math.round(wbgtF * 10) / 10;
}

/** Bracket WBGT when it differs enough from dry bulb or in warm band (parallel to heat-index display intent). */
function shouldShowEstimatedWBGTBracket(tempF, wbgtF) {
    if (wbgtF == null || !Number.isFinite(wbgtF) || !Number.isFinite(tempF)) return false;
    return Math.abs(wbgtF - tempF) > 1 || tempF >= 75;
}

// Calculate heat index using NWS Rothfusz regression
function calculateHeatIndex(tempF, humidity) {
    // Heat index only applies when temp >= 80°F
    if (tempF < 80) {
        return null;
    }
    
    const T = tempF;
    const RH = humidity;
    
    // Simple formula for initial estimate
    let HI = 0.5 * (T + 61.0 + ((T - 68.0) * 1.2) + (RH * 0.094));
    
    // If >= 80°F, use full Rothfusz regression
    if (HI >= 80) {
        HI = -42.379 + 
            (2.04901523 * T) + 
            (10.14333127 * RH) - 
            (0.22475541 * T * RH) - 
            (0.00683783 * T * T) - 
            (0.05481717 * RH * RH) + 
            (0.00122874 * T * T * RH) + 
            (0.00085282 * T * RH * RH) - 
            (0.00000199 * T * T * RH * RH);
        
        // Adjustments for low/high RH
        if (RH < 13 && T >= 80 && T <= 112) {
            HI = HI - ((13 - RH) / 4) * Math.sqrt((17 - Math.abs(T - 95)) / 17);
        } else if (RH > 85 && T >= 80 && T <= 87) {
            HI = HI + ((RH - 85) / 10) * ((87 - T) / 5);
        }
    }
    
    return Math.round(HI);
}

function getIsDaytimeFromIconUrl(iconUrl) {
    if (!iconUrl) return null;
    const match = iconUrl.match(/\/land\/(day|night)\//);
    if (!match) return null;
    return match[1] === 'day';
}

function resolveIsDaytimeForIcon(iconUrl, hourlyPeriods, referenceTime) {
    const fromIcon = getIsDaytimeFromIconUrl(iconUrl);
    if (fromIcon !== null) return fromIcon;

    const periods = hourlyPeriods || [];
    const index = referenceTime ? findHourlyPeriodIndexForTime(periods, referenceTime) : 0;
    const period = periods[index];
    if (period?.isDaytime !== undefined) return period.isDaytime;
    return new Date().getHours() >= 6 && new Date().getHours() < 18;
}

// Get weather icon emoji from NWS icon URL
function getWeatherIcon(iconUrl, isDaytime = true, precipProb = 0) {
    if (!iconUrl) return "";
    
    // Extract weather condition from NWS icon URL
    const match = iconUrl.match(/\/([^/]+)\?/);
    if (!match) return isDaytime ? "☁️" : "🌙";
    
    const condition = match[1];
    
    // Prioritize precipitation-related conditions
    if (condition.match(/tsra/)) return "⛈️";  // Thunderstorm
    if (condition.match(/rain/) && precipProb >= 50) return "🌧️";  // Rain
    if (condition.match(/snow/)) return "❄️";  // Snow
    if (condition.match(/fzra/)) return "🧊";  // Freezing rain
    
    // Other weather conditions
    if (condition.match(/fog|haze/)) return "🌫️";  // Fog/Haze
    if (condition.match(/smoke|dust|wind/)) return "💨";  // Smoke/Dust/Wind
    
    // Cloud conditions
    if (condition.match(/ovc/)) return "☁️";  // Overcast
    if (condition.match(/bkn/)) return "☁️";  // Broken clouds
    if (condition.match(/sct/)) return isDaytime ? "⛅" : "☁️";  // Scattered clouds
    if (condition.match(/few/)) return isDaytime ? "🌤️" : "🌙";  // Few clouds
    if (condition.match(/skc/)) return isDaytime ? "☀️" : "🌙";  // Clear
    
    // Generic fallbacks
    if (condition.match(/cloud|shower|drizzle/)) return "☁️";
    
    // Default fallback
    return isDaytime ? "☁️" : "🌙";
}

// Get rain sparkline character and color
function getRainSparkline(rainPercent) {
    if (rainPercent === 0) return { char: " ", color: "white" };
    if (rainPercent <= 10) return { char: "▁", color: "white" };
    if (rainPercent <= 33) return { char: "▂", color: "cyan" };
    if (rainPercent <= 44) return { char: "▃", color: "green" };
    if (rainPercent <= 66) return { char: "▄", color: "yellow" };
    if (rainPercent <= 80) return { char: "▅", color: "yellow" };
    return { char: "▇", color: "red" };
}

// Get background color for rain block based on percentage
function getRainBlockColor(rainPercent) {
    if (rainPercent === 0) return "transparent";
    if (rainPercent <= 10) return "#ffffff"; // white
    if (rainPercent <= 33) return "#00ffff"; // cyan
    if (rainPercent <= 44) return "#00ff00"; // green
    if (rainPercent <= 80) return "#ffff00"; // yellow
    return "#ff0000"; // red
}

// Get Rain-page color class for peak precipitation percentage
function getRainPeakColorClass(percent) {
    if (percent <= 10) return "precip-low";
    if (percent <= 33) return "humidity-low";
    if (percent <= 44) return "humidity-normal";
    if (percent <= 80) return "precip-medium";
    return "precip-high";
}

// Project the next 12 hours of precipitation probability into segmented cells
function getPrecipOutlook12h(hourlyPeriods, timeZoneId, nowDate = new Date()) {
    if (!Array.isArray(hourlyPeriods) || hourlyPeriods.length === 0) {
        return null;
    }

    const now = nowDate instanceof Date && !isNaN(nowDate.getTime()) ? nowDate : new Date();
    const nowMs = now.getTime();

    let startIdx = hourlyPeriods.findIndex((p) => {
        if (!p || !p.endTime) return false;
        const endMs = new Date(p.endTime).getTime();
        return !isNaN(endMs) && endMs > nowMs;
    });
    if (startIdx < 0) startIdx = 0;

    const slice = hourlyPeriods.slice(startIdx, startIdx + 12);
    const hours = slice.map((p) => {
        const rawVal = Number(p?.probabilityOfPrecipitation?.value ?? 0);
        const percent = Number.isFinite(rawVal) ? Math.max(0, Math.min(100, Math.round(rawVal))) : 0;
        const color = percent === 0 ? null : getRainBlockColor(percent);
        let label = '';
        if (p?.startTime && typeof formatTimeForDisplay === 'function') {
            const dt = new Date(p.startTime);
            if (!isNaN(dt.getTime())) {
                label = formatTimeForDisplay(dt, timeZoneId);
            }
        }
        return { percent, color, label };
    });

    while (hours.length < 12) {
        hours.push({ percent: 0, color: null, label: '' });
    }

    const maxPercent = Math.max(0, ...hours.map((h) => h.percent));
    const maxColorClass = getRainPeakColorClass(maxPercent);

    return {
        hours,
        maxPercent,
        maxColorClass
    };
}

// Get wind direction glyph and color
function getWindGlyph(windDirection, windSpeed) {
    const directionMap = {
        "N": 0, "NNE": 0, "NNW": 7,
        "NE": 1, "ENE": 1,
        "E": 2, "ESE": 2,
        "SE": 3, "SSE": 3,
        "S": 4, "SSW": 4,
        "SW": 5, "WSW": 5,
        "W": 6, "WNW": 6,
        "NW": 7
    };
    
    const dirIndex = directionMap[windDirection] || 0;
    
    // Choose glyph set based on wind speed
    const glyphs = windSpeed < 7 
        ? ["▽", "◺", "◁", "◸", "△", "◹", "▷", "◿"]
        : ["▼", "◣", "◀", "◤", "▲", "◥", "▶", "◢"];
    
    const glyph = glyphs[dirIndex];
    
    // Get color based on wind speed
    let color = "white";
    if (windSpeed > 14) color = "magenta";
    else if (windSpeed > 9) color = "red";
    else if (windSpeed > 5) color = "yellow";
    
    return { char: glyph, color: color };
}

// Normalize NWS alert text into paragraphs, joining soft-wrapped lines while preserving blank-line breaks and bullet sections
function normalizeAlertParagraphs(text) {
    if (text == null) return [];
    const normalized = String(text).replace(/\r\n?/g, '\n').trim();
    if (!normalized) return [];

    const blocks = normalized.split(/\n[ \t]*\n+/);
    const paragraphs = [];

    blocks.forEach((block) => {
        const rawLines = block.split('\n');
        let current = '';

        rawLines.forEach((rawLine) => {
            const line = rawLine.replace(/\s+/g, ' ').trim();
            if (!line) return;

            const startsNewSubBlock = /^([*\-•]\s|[A-Z0-9][A-Z0-9 /&-]{2,}\.\.\.)/.test(line);
            if (startsNewSubBlock && current) {
                paragraphs.push(current);
                current = line;
            } else {
                current = current ? `${current} ${line}` : line;
            }
        });

        if (current) {
            paragraphs.push(current);
        }
    });

    return paragraphs;
}

// Wrap text to specified width
function wrapText(text, width) {
    const words = text.split(/\s+/);
    const lines = [];
    let currentLine = '';
    
    words.forEach(word => {
        if (currentLine.length === 0) {
            currentLine = word;
        } else if (currentLine.length + 1 + word.length <= width) {
            currentLine += ' ' + word;
        } else {
            lines.push(currentLine);
            currentLine = word;
        }
    });
    
    if (currentLine) {
        lines.push(currentLine);
    }
    
    return lines;
}

// Format time in location timezone
// Helper function to format day length as "Xh Ym"
function formatDayLength(sunrise, sunset) {
    if (!sunrise || !sunset) {
        return "N/A";
    }
    
    // Calculate day length: simply subtract sunrise from sunset
    // If sunset is earlier than sunrise, add 24 hours (sunset is next day)
    let durationMs = sunset.getTime() - sunrise.getTime();
    if (durationMs < 0) {
        // Sunset is next day, add 24 hours
        durationMs += 24 * 60 * 60 * 1000;
    }
    
    const totalMinutes = Math.round(durationMs / (1000 * 60));
    const hours = Math.floor(totalMinutes / 60);
    const minutes = totalMinutes % 60;
    
    return `${hours}h ${minutes}m`;
}

// Format a non-negative duration in ms as "Xh Ym" (or "Ym" under 1 hour)
function formatDayTrackingDuration(remainingMs) {
    const totalMinutes = Math.max(0, Math.round((remainingMs || 0) / (1000 * 60)));
    const hours = Math.floor(totalMinutes / 60);
    const minutes = totalMinutes % 60;
    return hours > 0 ? `${hours}h ${minutes}m` : `${minutes}m`;
}

// Compute single-line day/night tracking state (day: sunrise -> sunset; night: sunset -> next sunrise)
function getDayTrackingState(sunrise, sunset, location, nowDate = new Date()) {
    const sr = sunrise instanceof Date ? sunrise : (sunrise ? new Date(sunrise) : null);
    const ss = sunset instanceof Date ? sunset : (sunset ? new Date(sunset) : null);
    if (!sr || isNaN(sr.getTime()) || !ss || isNaN(ss.getTime())) {
        return null;
    }

    if (location?.isPolarDay || location?.isPolarNight) {
        return {
            isPolar: true,
            isPolarDay: !!location.isPolarDay,
            isPolarNight: !!location.isPolarNight,
            sunrise: sr,
            sunset: ss
        };
    }

    const now = nowDate instanceof Date && !isNaN(nowDate.getTime()) ? nowDate : new Date();
    const tz = location?.timeZone || null;
    const toLocalWall = (d) => (tz ? convertToTimeZone(d, tz) : d);
    const toMinOfDay = (d) => {
        const l = toLocalWall(d);
        return l.getHours() * 60 + l.getMinutes() + l.getSeconds() / 60;
    };

    const srMin = toMinOfDay(sr);
    const ssMin = toMinOfDay(ss);
    const nowLocal = toLocalWall(now);
    const nowMin = nowLocal.getHours() * 60 + nowLocal.getMinutes() + nowLocal.getSeconds() / 60;

    let isDay = false;
    let startTime = sr;
    let endTime = ss;
    let totalMin = 0;
    let elapsedMin = 0;
    let remainingMin = 0;

    if (nowMin >= srMin && nowMin < ssMin) {
        isDay = true;
        startTime = sr;
        endTime = ss;
        totalMin = ssMin - srMin;
        elapsedMin = nowMin - srMin;
        remainingMin = ssMin - nowMin;
    } else {
        isDay = false;
        const canCalcAdjacent =
            location?.lat != null &&
            location?.lon != null &&
            typeof calculateSunriseSunset === 'function';

        if (nowMin < srMin) {
            let prevSs = ss;
            let prevSsMin = ssMin;
            if (canCalcAdjacent) {
                const prevSun = calculateSunriseSunset(
                    location.lat,
                    location.lon,
                    new Date(Date.UTC(nowLocal.getFullYear(), nowLocal.getMonth(), nowLocal.getDate() - 1)),
                    tz
                );
                if (prevSun?.sunset && !isNaN(prevSun.sunset.getTime())) {
                    prevSs = prevSun.sunset;
                    prevSsMin = toMinOfDay(prevSs);
                }
            }
            startTime = prevSs;
            endTime = sr;
            totalMin = (1440 - prevSsMin) + srMin;
            elapsedMin = (1440 - prevSsMin) + nowMin;
            remainingMin = srMin - nowMin;
        } else {
            let nextSr = sr;
            let nextSrMin = srMin;
            if (canCalcAdjacent) {
                const nextSun = calculateSunriseSunset(
                    location.lat,
                    location.lon,
                    new Date(Date.UTC(nowLocal.getFullYear(), nowLocal.getMonth(), nowLocal.getDate() + 1)),
                    tz
                );
                if (nextSun?.sunrise && !isNaN(nextSun.sunrise.getTime())) {
                    nextSr = nextSun.sunrise;
                    nextSrMin = toMinOfDay(nextSr);
                }
            }
            startTime = ss;
            endTime = nextSr;
            totalMin = (1440 - ssMin) + nextSrMin;
            elapsedMin = nowMin - ssMin;
            remainingMin = (1440 - nowMin) + nextSrMin;
        }
    }

    const progress = totalMin > 0 ? Math.max(0, Math.min(1, elapsedMin / totalMin)) : 0;
    const percent = Math.round(progress * 100);
    const remainingMs = Math.max(0, remainingMin * 60 * 1000);

    return {
        isPolar: false,
        isDay,
        startTime,
        endTime,
        progress,
        percent,
        remainingMs,
        remainingText: formatDayTrackingDuration(remainingMs)
    };
}

function formatTime(date, timeZoneId) {
    if (!date) return "";
    
    try {
        const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            hour: 'numeric',
            minute: '2-digit',
            hour12: true
        });
        return formatter.format(date);
    } catch (error) {
        // Fallback: format manually using timezone conversion
        if (timeZoneId) {
            try {
                const converted = convertToTimeZone(date, timeZoneId);
                return converted.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit', hour12: true });
            } catch (e) {
                // If conversion fails, fall through to local time
            }
        }
        // Final fallback: use local time (not ideal, but better than error)
        return date.toLocaleTimeString();
    }
}

// Format time according to user preference (AM/PM or 24H)
function formatTimeForDisplay(date, timeZoneId) {
    const use24h = typeof appState !== 'undefined' && appState.use24h;
    return use24h ? formatTime24(date, timeZoneId) : formatTime(date, timeZoneId);
}

// Observation time when station data drives current conditions (for NWS suffix).
function getObservationDisplayTime() {
    if (typeof appState === 'undefined') return null;
    const current = appState.weatherData?.current;
    if (!current?.usesObservation || !current.observationTime) return null;
    const t = current.observationTime instanceof Date
        ? current.observationTime
        : new Date(current.observationTime);
    return isNaN(t.getTime()) ? null : t;
}

function buildUpdatedConditionsHtml() {
    if (typeof appState === 'undefined' || !appState.lastFetchTime) {
        return '';
    }
    const fetchTime = appState.lastFetchTime instanceof Date
        ? appState.lastFetchTime
        : new Date(appState.lastFetchTime);
    const fetchAgo = getTimeAgo(fetchTime);
    const isStale = (Date.now() - fetchTime) > DATA_STALE_THRESHOLD_MS;
    const staleClass = isStale ? 'stale-data' : '';

    let html = `<span class="updated-fetch-time ${staleClass}">${fetchAgo}</span>`;
    const obsTime = getObservationDisplayTime();
    if (obsTime) {
        html += ` <span class="updated-nws-time">[NWS: ${getTimeAgo(obsTime)}]</span>`;
    }
    return html;
}

// Format date+time according to user preference (AM/PM or 24H)
function formatDateTimeForDisplay(date, timeZoneId) {
    const use24h = typeof appState !== 'undefined' && appState.use24h;
    return use24h ? formatDateTime24(date, timeZoneId) : formatDateTime(date, timeZoneId);
}

// Format time in 24-hour format (HH:mm)
function formatTime24(date, timeZoneId) {
    if (!date) return "";
    
    try {
        const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            hour: '2-digit',
            minute: '2-digit',
            hour12: false
        });
        return formatter.format(date);
    } catch (error) {
        // Fallback: format manually using timezone conversion
        if (timeZoneId) {
            try {
                const converted = convertToTimeZone(date, timeZoneId);
                const hours = converted.getHours().toString().padStart(2, '0');
                const minutes = converted.getMinutes().toString().padStart(2, '0');
                return `${hours}:${minutes}`;
            } catch (e) {
                // If conversion fails, fall through to local time
            }
        }
        // Final fallback: use local time (not ideal, but better than error)
        const hours = date.getHours().toString().padStart(2, '0');
        const minutes = date.getMinutes().toString().padStart(2, '0');
        return `${hours}:${minutes}`;
    }
}

// Format date/time in specified timezone (or viewer's local timezone if timeZoneId is null/undefined)
function formatDateTime(date, timeZoneId) {
    if (!date) return "";
    
    try {
        const options = {
            month: '2-digit',
            day: '2-digit',
            year: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
            hour12: true
        };
        
        // Only set timeZone if provided (null/undefined means use viewer's local timezone)
        if (timeZoneId) {
            options.timeZone = timeZoneId;
        }
        
        const formatter = new Intl.DateTimeFormat('en-US', options);
        return formatter.format(date);
    } catch (error) {
        return date.toLocaleString();
    }
}

// Format date/time in location timezone (24-hour format: MM/dd/yyyy HH:mm)
function formatDateTime24(date, timeZoneId) {
    if (!date) return "";
    
    try {
        if (!timeZoneId) {
            // If no timezone specified, use browser's local timezone
            timeZoneId = Intl.DateTimeFormat().resolvedOptions().timeZone;
        }
        
        const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            month: '2-digit',
            day: '2-digit',
            year: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
            hour12: false
        });
        
        // Format to match PowerShell format: MM/dd/yyyy HH:mm
        const parts = formatter.formatToParts(date);
        const month = parts.find(p => p.type === 'month').value;
        const day = parts.find(p => p.type === 'day').value;
        const year = parts.find(p => p.type === 'year').value;
        const hour = parts.find(p => p.type === 'hour').value;
        const minute = parts.find(p => p.type === 'minute').value;
        
        return `${month}/${day}/${year} ${hour}:${minute}`;
    } catch (error) {
        // Fallback: convert to timezone manually if possible, otherwise use local time
        try {
            if (timeZoneId) {
                const converted = convertToTimeZone(date, timeZoneId);
                const month = String(converted.getMonth() + 1).padStart(2, '0');
                const day = String(converted.getDate()).padStart(2, '0');
                const year = converted.getFullYear();
                const hour = String(converted.getHours()).padStart(2, '0');
                const min = String(converted.getMinutes()).padStart(2, '0');
                return `${month}/${day}/${year} ${hour}:${min}`;
            }
        } catch (e) {
            // If conversion fails, fall through to local time
        }
        // Final fallback: format manually using local time
        const d = new Date(date);
        const month = String(d.getMonth() + 1).padStart(2, '0');
        const day = String(d.getDate()).padStart(2, '0');
        const year = d.getFullYear();
        const hour = String(d.getHours()).padStart(2, '0');
        const min = String(d.getMinutes()).padStart(2, '0');
        return `${month}/${day}/${year} ${hour}:${min}`;
    }
}

// Format sunrise date/time for polar night - respects user AM/PM vs 24H preference
function formatSunriseDateForDisplay(date, timeZoneId) {
    const use24h = typeof appState !== 'undefined' && appState.use24h;
    return use24h ? formatSunriseDate(date, timeZoneId) : formatSunriseDateAMPM(date, timeZoneId);
}

// Format sunrise date/time for polar night (24h: MM/dd HH:mm)
function formatSunriseDate(date, timeZoneId) {
    if (!date) return "";
    
    try {
        if (!timeZoneId) {
            timeZoneId = Intl.DateTimeFormat().resolvedOptions().timeZone;
        }
        
        const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            month: '2-digit',
            day: '2-digit',
            hour: '2-digit',
            minute: '2-digit',
            hour12: false
        });
        
        const parts = formatter.formatToParts(date);
        const month = parts.find(p => p.type === 'month').value;
        const day = parts.find(p => p.type === 'day').value;
        const hour = parts.find(p => p.type === 'hour').value;
        const minute = parts.find(p => p.type === 'minute').value;
        
        return `${month}/${day} ${hour}:${minute}`;
    } catch (error) {
        // Fallback: convert to timezone manually if possible, otherwise use local time
        try {
            if (timeZoneId) {
                const converted = convertToTimeZone(date, timeZoneId);
                const month = String(converted.getMonth() + 1).padStart(2, '0');
                const day = String(converted.getDate()).padStart(2, '0');
                const hour = String(converted.getHours()).padStart(2, '0');
                const min = String(converted.getMinutes()).padStart(2, '0');
                return `${month}/${day} ${hour}:${min}`;
            }
        } catch (e) {
            // If conversion fails, fall through to local time
        }
        // Final fallback: format manually using local time
        const d = new Date(date);
        const month = String(d.getMonth() + 1).padStart(2, '0');
        const day = String(d.getDate()).padStart(2, '0');
        const hour = String(d.getHours()).padStart(2, '0');
        const min = String(d.getMinutes()).padStart(2, '0');
        return `${month}/${day} ${hour}:${min}`;
    }
}

// Format sunrise date/time in AM/PM (for polar night/day when user prefers AM/PM)
function formatSunriseDateAMPM(date, timeZoneId) {
    if (!date) return "";
    try {
        if (!timeZoneId) {
            timeZoneId = Intl.DateTimeFormat().resolvedOptions().timeZone;
        }
        const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timeZoneId,
            month: '2-digit',
            day: '2-digit',
            hour: 'numeric',
            minute: '2-digit',
            hour12: true
        });
        return formatter.format(date);
    } catch (error) {
        try {
            if (timeZoneId) {
                const converted = convertToTimeZone(date, timeZoneId);
                return converted.toLocaleTimeString('en-US', { month: '2-digit', day: '2-digit', hour: 'numeric', minute: '2-digit', hour12: true });
            }
        } catch (e) {}
        return date.toLocaleString();
    }
}

// Get temperature color class (dry-bulb °F thresholds; pass numeric °F even when displaying °C)
function getTempColor(temp) {
    const t = Number(temp);
    if (!Number.isFinite(t)) return "temp-normal";
    if (t < 33) return "temp-cold";
    if (t > 89) return "temp-hot";
    return "temp-normal";
}

// Get wind color class
function getWindColor(windSpeed) {
    if (windSpeed > 14) return "wind-strong";
    if (windSpeed > 9) return "wind-moderate";
    if (windSpeed > 5) return "wind-light";
    return "wind-calm";
}

// Get precipitation color class
function getPrecipColor(precipProb) {
    if (precipProb > 50) return "precip-high";
    if (precipProb > 20) return "precip-medium";
    return "precip-low";
}

// Get humidity color class
function getHumidityColor(humidity) {
    if (humidity > 70) return "humidity-high";
    if (humidity > 60) return "humidity-elevated";
    if (humidity < 30) return "humidity-low";
    return "humidity-normal";
}

// Get pressure color class (inHg; for History observations)
function getPressureColor(inHg) {
    if (inHg < 29.0 || inHg > 30.5) return "pressure-extreme";
    if (inHg < 29.50) return "pressure-low";
    if (inHg <= 30.20) return "pressure-normal";
    return "pressure-high";
}

// Get dew point color class
function getDewPointColor(dewPointF) {
    if (dewPointF >= 65) return "dewpoint-oppressive";
    if (dewPointF >= 55) return "dewpoint-sticky";
    if (dewPointF < 40) return "dewpoint-low";
    return "dewpoint-normal";
}

// Check if hour midpoint is during daytime
// Returns true if the majority of the hour (HH:30) falls between sunrise and sunset
function isHourMidpointDaytime(periodTime, sunrise, sunset, timeZone) {
    if (!sunrise || !sunset) {
        // Fallback to simple time-based heuristic if sunrise/sunset unavailable
        const hour = periodTime.getHours();
        return hour >= 6 && hour < 18;
    }
    
    // Ensure sunrise and sunset are Date objects
    const sunriseDate = sunrise instanceof Date ? sunrise : new Date(sunrise);
    const sunsetDate = sunset instanceof Date ? sunset : new Date(sunset);
    
    // Calculate hour midpoint (HH:30) - use the period's date but set to HH:30
    const hourMidpoint = new Date(periodTime);
    hourMidpoint.setMinutes(30, 0, 0);
    
    // Normalize sunrise/sunset to the same date as the period for accurate comparison
    // This ensures we're comparing times on the same day
    const periodDate = new Date(periodTime.getFullYear(), periodTime.getMonth(), periodTime.getDate());
    const normalizedSunrise = new Date(periodDate);
    normalizedSunrise.setHours(sunriseDate.getHours(), sunriseDate.getMinutes(), sunriseDate.getSeconds(), sunriseDate.getMilliseconds());
    const normalizedSunset = new Date(periodDate);
    normalizedSunset.setHours(sunsetDate.getHours(), sunsetDate.getMinutes(), sunsetDate.getSeconds(), sunsetDate.getMilliseconds());
    
    // Extract time-of-day portions for comparison (minutes since midnight)
    const hourMidpointTime = hourMidpoint.getHours() * 60 + hourMidpoint.getMinutes();
    const sunriseTime = normalizedSunrise.getHours() * 60 + normalizedSunrise.getMinutes();
    const sunsetTime = normalizedSunset.getHours() * 60 + normalizedSunset.getMinutes();
    
    // Handle cases where sunset is the next day (after midnight)
    if (sunsetTime < sunriseTime) {
        // Sunset is the next day, so daytime is from sunrise to midnight OR midnight to sunset
        return (hourMidpointTime >= sunriseTime) || (hourMidpointTime < sunsetTime);
    } else {
        // Normal case: sunset is same day as sunrise
        // Check if hour midpoint is between sunrise and sunset (exclusive of sunset)
        return hourMidpointTime >= sunriseTime && hourMidpointTime < sunsetTime;
    }
}

// Day/night for hourly icons: day from the hour sunrise occurs through the hour that contains sunset;
// night from the first full hour after sunset until the hour before sunrise.
// Returns true if the period should use the daytime icon.
function isHourDaytimeForIcon(periodTime, sunrise, sunset, timeZone) {
    if (!sunrise || !sunset) {
        const hour = periodTime.getHours();
        return hour >= 6 && hour < 18;
    }
    const sunriseDate = sunrise instanceof Date ? sunrise : new Date(sunrise);
    const sunsetDate = sunset instanceof Date ? sunset : new Date(sunset);
    const periodDate = new Date(periodTime.getFullYear(), periodTime.getMonth(), periodTime.getDate());
    const normalizedSunrise = new Date(periodDate);
    normalizedSunrise.setHours(sunriseDate.getHours(), sunriseDate.getMinutes(), sunriseDate.getSeconds(), sunriseDate.getMilliseconds());
    const normalizedSunset = new Date(periodDate);
    normalizedSunset.setHours(sunsetDate.getHours(), sunsetDate.getMinutes(), sunsetDate.getSeconds(), sunsetDate.getMilliseconds());
    const periodStart = periodTime.getHours() * 60 + periodTime.getMinutes();
    const sunriseTime = normalizedSunrise.getHours() * 60 + normalizedSunrise.getMinutes();
    const sunsetTime = normalizedSunset.getHours() * 60 + normalizedSunset.getMinutes();
    const sunriseHourStart = Math.floor(sunriseTime / 60) * 60;
    const firstFullHourAfterSunset = Math.floor(sunsetTime / 60) * 60 + 60;
    if (sunsetTime < sunriseTime) {
        return periodStart >= sunriseHourStart || periodStart < firstFullHourAfterSunset;
    }
    return periodStart >= sunriseHourStart && periodStart < firstFullHourAfterSunset;
}

// Get hour label color class
function getHourLabelColor(periodTime, sunrise, sunset, timeZone) {
    if (isHourMidpointDaytime(periodTime, sunrise, sunset, timeZone)) {
        return "hour-label-daytime";
    }
    return "hour-label-nighttime";
}

const TEMP_TREND_THRESHOLD_F = 1;
const TEMP_GRID_DIVERGENCE_F = 2;

function findHourlyPeriodIndexForTime(periods, referenceTime) {
    if (!periods || periods.length === 0) return 0;
    const ref = referenceTime instanceof Date ? referenceTime.getTime() : new Date(referenceTime).getTime();
    if (isNaN(ref)) return 0;

    for (let i = 0; i < periods.length; i++) {
        const start = new Date(periods[i].startTime).getTime();
        if (isNaN(start)) continue;
        let end;
        if (periods[i].endTime) {
            end = new Date(periods[i].endTime).getTime();
        } else if (i + 1 < periods.length) {
            end = new Date(periods[i + 1].startTime).getTime();
        } else {
            end = start + 3600000;
        }
        if (!isNaN(end) && ref >= start && ref < end) return i;
    }

    let lastBefore = 0;
    for (let i = 0; i < periods.length; i++) {
        const start = new Date(periods[i].startTime).getTime();
        if (!isNaN(start) && start <= ref) lastBefore = i;
    }
    return lastBefore;
}

function trendFromTempDiff(tempDiff, apiTemperatureTrend) {
    if (tempDiff >= TEMP_TREND_THRESHOLD_F) return 'rising';
    if (tempDiff <= -TEMP_TREND_THRESHOLD_F) return 'falling';
    if (apiTemperatureTrend === 'rising' || apiTemperatureTrend === 'falling') {
        return apiTemperatureTrend;
    }
    return 'steady';
}

function resolveTemperatureTrend({
    currentTemp,
    hourlyPeriods,
    referenceTime,
    usesObservation = false,
    apiTemperatureTrend = null
}) {
    if (!hourlyPeriods || hourlyPeriods.length === 0) return 'steady';

    const current = parseFloat(currentTemp);
    if (isNaN(current)) return 'steady';

    const refTime = referenceTime instanceof Date ? referenceTime : new Date(referenceTime);
    const i = findHourlyPeriodIndexForTime(hourlyPeriods, refTime);
    const next = i + 1;
    if (next >= hourlyPeriods.length) return 'steady';

    const gridNow = parseFloat(hourlyPeriods[i].temperature);
    const gridNext = parseFloat(hourlyPeriods[next].temperature);
    if (isNaN(gridNow) || isNaN(gridNext)) return 'steady';

    const periodTrend = hourlyPeriods[i].temperatureTrend || apiTemperatureTrend;
    const diverged = usesObservation && Math.abs(current - gridNow) >= TEMP_GRID_DIVERGENCE_F;
    const fromTemp = diverged ? gridNow : current;
    return trendFromTempDiff(gridNext - fromTemp, periodTrend);
}

// Calculate temperature trend (simple two-value comparison; prefer resolveTemperatureTrend)
function calculateTemperatureTrend(currentTemp, nextHourTemp) {
    const current = parseFloat(currentTemp);
    const next = parseFloat(nextHourTemp);
    if (isNaN(current) || isNaN(next)) return 'steady';
    return trendFromTempDiff(next - current, null);
}

// Get trend icon
function getTrendIcon(trend) {
    switch (trend) {
        case "rising": return "↗️";
        case "falling": return "↘️";
        case "steady": return "→";
        default: return "";
    }
}

// Truncate city name to fit within max length
function truncateCityName(cityName, maxLength = 20) {
    if (!cityName || cityName.length <= maxLength) return cityName;
    
    const words = cityName.split(' ');
    let result = words[0];
    
    if (result.length > maxLength) return result;
    
    for (let i = 1; i < words.length; i++) {
        const nextWord = words[i];
        const potentialLength = result.length + 1 + nextWord.length;
        
        if (potentialLength <= maxLength) {
            result += " " + nextWord;
        } else {
            break;
        }
    }
    
    return result;
}

// Format location display name - removes ", US" and formats as "City, ST"
function formatLocationDisplayName(city, state) {
    if (!city) return '';
    
    // If state is "US" or empty, just return city name
    if (!state || state.toUpperCase() === 'US') {
        return city;
    }
    
    // Return "City, ST" format
    return `${city}, ${state}`;
}

// Calculate bearing (direction) from point 1 to point 2 in degrees (0-360)
function calculateBearing(lat1, lon1, lat2, lon2) {
    const lat1Rad = toRadians(lat1);
    const lat2Rad = toRadians(lat2);
    const dLon = toRadians(lon2 - lon1);
    
    const y = Math.sin(dLon) * Math.cos(lat2Rad);
    const x = Math.cos(lat1Rad) * Math.sin(lat2Rad) - 
              Math.sin(lat1Rad) * Math.cos(lat2Rad) * Math.cos(dLon);
    
    let bearing = Math.atan2(y, x);
    bearing = toDegrees(bearing);
    bearing = (bearing + 360) % 360; // Normalize to 0-360
    
    return bearing;
}

