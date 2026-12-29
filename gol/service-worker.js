const CACHE_NAME = 'gameoflife-cache-v5';
const MANIFEST_URL = './manifest.json';
const INDEX_URL = './index.html';
const UPDATE_TIMEOUT_MS = 4000;
const UPDATE_COOLDOWN_MS = 60 * 1000;

const URLS_TO_CACHE = [
  './',
  './index.html',
  './manifest.json',
  './icons/32x32.png',
  './icons/192x192.png',
  './icons/icon-192.png',
  './icons/icon-512.png'
];

let lastUpdateCheckAt = 0;
let updateCheckInFlight = null;

async function fetchWithTimeout(url, options = {}, timeoutMs = UPDATE_TIMEOUT_MS) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, { ...options, signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }
}

function isSameOriginBasicOk(response) {
  return Boolean(response && response.ok && response.status === 200 && response.type === 'basic');
}

function parseValidManifest(response, text) {
  if (!isSameOriginBasicOk(response)) {
    return null;
  }
  try {
    const data = JSON.parse(text);
    if (data && data.short_name === 'GOL' && typeof data.version === 'string') {
      return data;
    }
  } catch (_) {
    return null;
  }
  return null;
}

function isValidAppHtml(response, text) {
  if (!isSameOriginBasicOk(response)) {
    return false;
  }
  const contentType = (response.headers.get('content-type') || '').toLowerCase();
  if (!contentType.includes('text/html')) {
    return false;
  }
  return text.includes('<title>GameOfLife</title>') && text.includes('id="canvas"');
}

async function getCachedManifestVersion(cache) {
  const cached = await cache.match(MANIFEST_URL);
  if (!cached) {
    return null;
  }
  try {
    const data = await cached.json();
    return data && typeof data.version === 'string' ? data.version : null;
  } catch (_) {
    return null;
  }
}

async function notifyClientsOfUpdate() {
  const clients = await self.clients.matchAll({ type: 'window' });
  clients.forEach(client => {
    client.postMessage({
      type: 'UPDATE_AVAILABLE',
      message: 'A new version is available. Refresh to update.'
    });
  });
}

// Background update check: never blocks serving the cached local app,
// aborts quickly on dead/lie-fi connections, and ignores captive-portal HTML.
async function checkForUpdates() {
  const now = Date.now();
  if (updateCheckInFlight) {
    return updateCheckInFlight;
  }
  if (now - lastUpdateCheckAt < UPDATE_COOLDOWN_MS) {
    return;
  }
  lastUpdateCheckAt = now;

  updateCheckInFlight = (async () => {
    try {
      const manifestResp = await fetchWithTimeout(
        MANIFEST_URL + '?t=' + now,
        { cache: 'no-store' }
      );
      const manifestText = await manifestResp.text();
      const remoteManifest = parseValidManifest(manifestResp, manifestText);
      if (!remoteManifest) {
        return;
      }

      const cache = await caches.open(CACHE_NAME);
      const cachedVersion = await getCachedManifestVersion(cache);
      if (!cachedVersion || remoteManifest.version === cachedVersion) {
        return;
      }

      const htmlResp = await fetchWithTimeout(
        INDEX_URL + '?t=' + now,
        { cache: 'no-store' }
      );
      const htmlText = await htmlResp.text();
      if (!isValidAppHtml(htmlResp, htmlText)) {
        return;
      }

      const htmlHeaders = { 'Content-Type': 'text/html; charset=utf-8' };
      await Promise.all([
        cache.put(INDEX_URL, new Response(htmlText, { status: 200, headers: htmlHeaders })),
        cache.put('./', new Response(htmlText, { status: 200, headers: htmlHeaders })),
        cache.put(
          MANIFEST_URL,
          new Response(manifestText, {
            status: 200,
            headers: { 'Content-Type': 'application/manifest+json; charset=utf-8' }
          })
        )
      ]);

      await notifyClientsOfUpdate();
    } catch (_) {
      // Offline, timed out, or lie-fi: keep serving the local cached version silently.
    } finally {
      updateCheckInFlight = null;
    }
  })();

  return updateCheckInFlight;
}

self.addEventListener('install', event => {
  event.waitUntil(
    caches.open(CACHE_NAME).then(cache => cache.addAll(URLS_TO_CACHE))
  );
  self.skipWaiting();
});

self.addEventListener('activate', event => {
  event.waitUntil(
    caches.keys()
      .then(cacheNames =>
        Promise.all(
          cacheNames
            .filter(cacheName => cacheName !== CACHE_NAME)
            .map(cacheName => caches.delete(cacheName))
        )
      )
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', event => {
  if (event.request.method !== 'GET') {
    return;
  }

  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin) {
    return;
  }

  // Let the browser manage service-worker.js updates natively.
  if (url.pathname.endsWith('/service-worker.js')) {
    return;
  }

  // Navigation requests: serve local cached shell immediately, check for updates in background.
  if (event.request.mode === 'navigate') {
    event.respondWith(
      (async () => {
        const cache = await caches.open(CACHE_NAME);
        const cached =
          (await cache.match(event.request, { ignoreSearch: true })) ||
          (await cache.match(INDEX_URL)) ||
          (await cache.match('./'));

        if (cached) {
          event.waitUntil(checkForUpdates());
          return cached;
        }

        const networkResp = await fetch(event.request);
        const text = await networkResp.clone().text();
        if (isValidAppHtml(networkResp, text)) {
          await cache.put(INDEX_URL, networkResp.clone());
        }
        return networkResp;
      })()
    );
    return;
  }

  // Manifest requests: cache-first, with background update check.
  if (url.pathname.endsWith('/manifest.json')) {
    event.respondWith(
      (async () => {
        const cache = await caches.open(CACHE_NAME);
        const cached = await cache.match(MANIFEST_URL);
        if (cached) {
          event.waitUntil(checkForUpdates());
          return cached;
        }

        const networkResp = await fetch(event.request);
        const text = await networkResp.clone().text();
        if (parseValidManifest(networkResp, text)) {
          await cache.put(MANIFEST_URL, networkResp.clone());
        }
        return networkResp;
      })()
    );
    return;
  }

  // All other same-origin static assets: cache-first, guard against captive-portal HTML.
  event.respondWith(
    (async () => {
      const cache = await caches.open(CACHE_NAME);
      const cached = await cache.match(event.request, { ignoreSearch: true });
      if (cached) {
        return cached;
      }

      const networkResp = await fetch(event.request);
      const contentType = (networkResp.headers.get('content-type') || '').toLowerCase();
      const expectsNonHtml = /\.(png|ico|svg|jpg|jpeg|webp|json|js|css)$/i.test(url.pathname);
      if (isSameOriginBasicOk(networkResp) && !(expectsNonHtml && contentType.includes('text/html'))) {
        await cache.put(event.request, networkResp.clone());
      }
      return networkResp;
    })()
  );
});
