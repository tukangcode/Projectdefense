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
