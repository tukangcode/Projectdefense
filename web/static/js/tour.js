/* KCD guided tour — Sprint C.22.
 *
 * A dependency-free coach-mark tour that runs once per page type (home, map,
 * lapor, admin) and can always be restarted from the "Tur halaman" button in
 * the nav / footer / admin sidebar, so nothing is lost if someone skips it.
 *
 * Auto-start honors prefers-reduced-motion. Steps whose selector does not
 * exist on the current page are skipped silently, so one definition works
 * across slightly different pages.
 */
(function () {
  'use strict';

  var DONE_KEY = 'kcd-tour-done-';

  function pageKey() {
    var p = location.pathname;
    var base = window.KCD_BASE || '';
    if (base && (p === base || p.indexOf(base + '/') === 0)) p = p.slice(base.length);
    if (p === '/' || p === '') return 'home';
    if (p === '/map') return 'map';
    if (p.indexOf('/lapor') === 0) return 'lapor';
    if (p.indexOf('/admin') === 0) return 'admin';
    return null;
  }

  var STEPS = {
    home: [
      { sel: '.modern-hero-copy', title: 'Selamat datang', body: 'Pantau kejadian di Kutai Kartanegara: laporan warga diperiksa petugas sebelum dipublikasikan.' },
      { sel: '.modern-map-card', title: 'Peta operasional', body: 'Pratinjau langsung peta kejadian. Klik untuk membuka peta penuh dengan filter wilayah dan kategori.' },
      { sel: '.modern-hero-side', title: 'Nilai kami', body: 'Harapan, ketangguhan, martabat, dan tanggung jawab — dasar setiap laporan yang kami terima.' },
      { sel: '.modern-recent', title: 'Laporan terbaru', body: 'Hanya data yang sudah diverifikasi petugas yang tampil di sini.' },
      { sel: '.modern-process', title: 'Alur moderasi', body: 'Laporan masuk antrean pemeriksaan, lalu dipublikasikan atau ditolak. Tidak ada data liar.' }
    ],
    map: [
      { sel: '#mapFilterForm', title: 'Filter peta', body: 'Saring berdasarkan wilayah, kategori, status, zona, dan rentang waktu. Klik Terapkan filter untuk memperbarui peta.' },
      { sel: '#mapPublic', title: 'Peta interaktif', body: 'Klik penanda untuk membuka detail laporan atau fasilitas. Peta diperbarui otomatis saat ada data baru.' },
      { sel: '#btnLocate', title: 'Lokasi saya', body: 'Gunakan tombol ini untuk memusatkan peta pada posisi Anda (izin browser diminta).' },
      { sel: '.map-sidebar-foot', title: 'Data langsung', body: 'Waktu pembaruan terakhir tampil di sini — peta menyegarkan sendiri saat ada laporan baru.' },
      { sel: 'a[href="' + (window.KCD_BASE||'') + '/lapor"]', title: 'Lapor kejadian', body: 'Melihat sesuatu di lapangan? Kirim laporan dari halaman Lapor.' }
    ],
    lapor: [
      { sel: '#laporTitle', title: 'Judul laporan', body: 'Ringkas kejadian dalam satu baris yang jelas.' },
      { sel: '#laporCategory', title: 'Kategori', body: 'Pilih kategori yang paling sesuai; petugas bisa memperbaikinya saat moderasi.' },
      { sel: '#laporPhoto', title: 'Bukti foto', body: 'Foto opsional. EXIF dihapus otomatis dan gambar disandikan ulang saat diunggah.' },
      { sel: '#laporMap', title: 'Lokasi kejadian', body: 'Klik peta atau geser penanda untuk menunjuk lokasi — koordinat terisi otomatis.' },
      { sel: '#laporForm', title: 'Kirim', body: 'Laporan masuk antrean moderasi dan tampil publik setelah diverifikasi petugas.' }
    ],
    admin: [
      { sel: '#adminSidebar', title: 'Menu admin', body: 'Semua pekerjaan petugas ada di sini: laporan, kategori, fasilitas, geografi, dan sistem.' },
      { sel: 'main#konten', title: 'Dasbor', body: 'Ringkasan operasional hari ini. Angka pending di menu Laporan adalah antrean moderasi Anda.' },
      { sel: 'a[href="' + (window.KCD_BASE||'') + '/admin/reports"]', title: 'Antrean moderasi', body: 'Verifikasi, tolak, atau sunting laporan warga. Laporan belum terverifikasi tidak pernah tampil publik.' },
      { sel: 'a[href="' + (window.KCD_BASE||'') + '/admin/facilities"]', title: 'Fasilitas & kontak', body: 'Kelola lokasi fasilitas dan nomor darurat yang tampil di peta publik.' }
    ]
  };

  // ---------- plumbing ----------

  var overlay, card, target, idx, steps, key;

  function build() {
    if (card) return;
    overlay = document.createElement('div');
    overlay.className = 'kcd-tour-overlay';
    overlay.addEventListener('click', function () { finish(true); });

    card = document.createElement('div');
    card.className = 'kcd-tour-card';
    card.setAttribute('role', 'dialog');
    card.setAttribute('aria-label', 'Panduan halaman');
    card.innerHTML =
      '<p class="kcd-tour-progress" aria-live="polite"></p>' +
      '<h2 class="kcd-tour-title"></h2>' +
      '<p class="kcd-tour-body"></p>' +
      '<div class="kcd-tour-actions">' +
      '<button type="button" class="kcd-tour-skip">Lewati</button>' +
      '<span class="kcd-tour-spacer"></span>' +
      '<button type="button" class="kcd-tour-prev">Sebelumnya</button>' +
      '<button type="button" class="kcd-tour-next">Lanjut</button>' +
      '</div>';
    document.body.appendChild(overlay);
    document.body.appendChild(card);
    card.querySelector('.kcd-tour-skip').addEventListener('click', function () { finish(true); });
    card.querySelector('.kcd-tour-prev').addEventListener('click', function () { show(idx - 1); });
    card.querySelector('.kcd-tour-next').addEventListener('click', function () {
      if (idx >= steps.length - 1) finish(false); else show(idx + 1);
    });
    document.addEventListener('keydown', function (e) {
      if (!card || card.hidden) return;
      if (e.key === 'Escape') finish(true);
      if (e.key === 'ArrowRight') card.querySelector('.kcd-tour-next').click();
      if (e.key === 'ArrowLeft') card.querySelector('.kcd-tour-prev').click();
    });
    window.addEventListener('resize', function () { if (card && !card.hidden) place(); });
  }

  function activeSteps() {
    var all = STEPS[pageKey()] || [];
    return all.filter(function (s) { return document.querySelector(s.sel); });
  }

  function start(force) {
    key = pageKey();
    if (!key) return;
    steps = activeSteps();
    if (!steps.length) return;
    if (!force && localStorage.getItem(DONE_KEY + key)) return;
    build();
    overlay.hidden = false;
    card.hidden = false;
    show(0);
  }

  function show(i) {
    if (target) target.classList.remove('kcd-tour-target');
    idx = Math.max(0, Math.min(i, steps.length - 1));
    var s = steps[idx];
    target = document.querySelector(s.sel);
    target.classList.add('kcd-tour-target');
    card.querySelector('.kcd-tour-progress').textContent = (idx + 1) + ' / ' + steps.length;
    card.querySelector('.kcd-tour-title').textContent = s.title;
    card.querySelector('.kcd-tour-body').textContent = s.body;
    card.querySelector('.kcd-tour-prev').disabled = idx === 0;
    card.querySelector('.kcd-tour-next').textContent =
      idx >= steps.length - 1 ? 'Selesai' : 'Lanjut';
    place();
    try { target.scrollIntoView({ block: 'center', behavior: 'smooth' }); } catch (e) { /* older browsers */ }
    setTimeout(place, 350); // reposition after smooth scroll settles
  }

  function place() {
    if (!target) return;
    var r = target.getBoundingClientRect();
    card.style.visibility = 'hidden';
    card.style.top = 'auto';
    card.style.left = '0px';
    // measure at top-left, then clamp below/above the target
    card.style.visibility = 'visible';
    var cw = card.offsetWidth, ch = card.offsetHeight;
    var top = r.bottom + 12;
    if (top + ch > window.innerHeight - 12) top = Math.max(12, r.top - ch - 12);
    var left = r.left + r.width / 2 - cw / 2;
    left = Math.max(12, Math.min(left, window.innerWidth - cw - 12));
    card.style.top = top + 'px';
    card.style.left = left + 'px';
  }

  function finish(skipped) {
    if (target) target.classList.remove('kcd-tour-target');
    if (card) card.hidden = true;
    if (overlay) overlay.hidden = true;
    if (key) localStorage.setItem(DONE_KEY + key, '1');
    target = null;
  }

  // ---------- boot ----------

  document.addEventListener('DOMContentLoaded', function () {
    // restart buttons: anywhere with the class, works for nav, footer, sidebar
    document.querySelectorAll('.kcd-tour-start').forEach(function (btn) {
      btn.addEventListener('click', function () {
        if (key) localStorage.removeItem(DONE_KEY + key);
        start(true);
      });
    });
    var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (!reduce) start(false);
  });
})();
