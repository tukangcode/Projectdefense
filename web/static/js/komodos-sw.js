'use strict';
// Never store private reports or put their contents on a lock screen.
self.addEventListener('push', event => {
  event.waitUntil(self.registration.showNotification('Komodos', {
    body: 'Ada pembaruan di kotak notifikasi Anda.',
    tag: 'komodos-inbox'
  }));
});
self.addEventListener('notificationclick', event => {
  event.notification.close();
  const url = new URL('notifikasi', self.registration.scope).href;
  event.waitUntil(self.clients.openWindow(url));
});
