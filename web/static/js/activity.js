(function () {
  'use strict';
  const badge = document.getElementById('notice-count');
  if (!badge) return;
  const refresh = document.getElementById('inbox-refresh');
  const base = window.KCD_BASE || '';
  let busy = false;
  async function check() {
    if (busy || document.hidden) return;
    busy = true;
    try {
      const response = await fetch(base + '/api/notifikasi', {cache: 'no-store', redirect: 'error'});
      if (!response.ok) return;
      const {unread} = await response.json();
      badge.hidden = !unread;
      badge.textContent = unread > 99 ? '99+' : String(unread);
      badge.parentNode.setAttribute('aria-label', 'Notifikasi, ' + unread + ' belum dibaca');
      if (refresh) refresh.hidden = unread === Number(refresh.dataset.count);
    } catch (_) {
      // Retry when the page is visible and connected again.
    } finally { busy = false; }
  }
  check();
  setInterval(check, 30000);
  document.addEventListener('visibilitychange', check);
  window.addEventListener('online', check);
})();

(function () {
  'use strict';
  const settings = document.getElementById('push-settings');
  if (!settings) return;
  const base = window.KCD_BASE || '';
  const button = document.getElementById('push-toggle');
  const result = document.getElementById('push-result');
  if (!window.isSecureContext || !('serviceWorker' in navigator) ||
      !('PushManager' in window) || !('Notification' in window)) {
    result.textContent = 'Gunakan HTTPS dan peramban yang mendukung Web Push.';
    return;
  }
  let active = settings.dataset.enabled === 'yes';
  function paint() {
    button.hidden = false;
    button.textContent = active ? 'Matikan di perangkat ini' : 'Aktifkan di perangkat ini';
  }
  paint();
  button.addEventListener('click', async function () {
    button.disabled = true;
    result.textContent = 'Memproses…';
    try {
      if (!active && (await Notification.requestPermission()) !== 'granted') {
        result.textContent = 'Izin belum diberikan. Periksa pengaturan peramban.';
        return;
      }
      await navigator.serviceWorker.register(base + '/komodos-sw.js', {scope: base + '/'});
      const worker = await navigator.serviceWorker.ready;
      let sub = await worker.pushManager.getSubscription();
      if (!active) {
        const key = settings.dataset.key.replace(/-/g, '+').replace(/_/g, '/');
        const bytes = Uint8Array.from(atob(key), char => char.charCodeAt(0));
        if (sub && String(new Uint8Array(sub.options.applicationServerKey)) !== String(bytes)) {
          await sub.unsubscribe();
          sub = null;
        }
        if (!sub) sub = await worker.pushManager.subscribe({userVisibleOnly: true, applicationServerKey: bytes});
      }
      if (sub) {
        const response = await fetch(base + '/api/notifikasi/perangkat', {
          method: 'POST', redirect: 'error',
          body: new URLSearchParams({csrf_token: settings.dataset.token, endpoint: sub.endpoint,
                                     action: active ? 'disable' : 'enable'})
        });
        if (response.status !== 204) {
          result.textContent = response.status === 400 ? 'Layanan push perangkat ini belum didukung.' :
            'Gagal memperbarui. Periksa sesi dan jumlah perangkat.';
          return;
        }
        if (active) await sub.unsubscribe();
      }
      active = !active;
      paint();
      result.textContent = active ? 'Pemberitahuan aktif.' : 'Pemberitahuan dimatikan.';
    } catch (_) {
      result.textContent = 'Tidak dapat mengubah pemberitahuan. Coba muat ulang halaman.';
    } finally {
      button.disabled = false;
    }
  });
})();
