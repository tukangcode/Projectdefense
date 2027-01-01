function initMapPicker(latInput, lngInput, mapId, opts) {
  opts = opts || {};
  var DEFAULT_LAT = -0.4029, DEFAULT_LNG = 116.9909;
  var latEl = document.getElementById(latInput);
  var lngEl = document.getElementById(lngInput);
  // Parse without truthiness so lat/lng 0 stays valid.
  var lat = parseFloat(latEl.value);
  var lng = parseFloat(lngEl.value);
  if (isNaN(lat)) lat = DEFAULT_LAT;
  if (isNaN(lng)) lng = DEFAULT_LNG;
  var map = L.map(mapId).setView([lat, lng], 12);
  var osm = L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>' }).addTo(map);
  var sat = L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}', {
    attribution: 'Esri', maxZoom: 19
  });
  var usingSat = false;
  var marker = L.marker([lat, lng], {
    draggable: true, title: 'Pin lokasi', alt: 'Pin lokasi',
    icon: L.divIcon({
      html: '<div class="custom-marker kcd-detail-marker"><i class="bi bi-geo-alt-fill"></i></div>',
      className: '', iconSize: [44, 44], iconAnchor: [22, 40]
    })
  }).addTo(map);
  function sync(ll) {
    latEl.value = ll.lat.toFixed(6);
    lngEl.value = ll.lng.toFixed(6);
  }
  marker.on('dragend', function (e) { sync(e.target.getLatLng()); });
  map.on('click', function (e) { marker.setLatLng(e.latlng); sync(e.latlng); });

  // Manual coordinate edits move the pin too. Validate finite values and
  // ranges explicitly — no truthiness tricks that break 0.
  function readCoord(el, min, max) {
    var v = parseFloat(el.value);
    if (isNaN(v) || !isFinite(v) || v < min || v > max) return null;
    return v;
  }
  function applyManual() {
    var la = readCoord(latEl, -90, 90);
    var ln = readCoord(lngEl, -180, 180);
    if (la === null || ln === null) return;
    var ll = L.latLng(la, ln);
    marker.setLatLng(ll);
    map.panTo(ll);
  }
  latEl.addEventListener('change', applyManual);
  lngEl.addEventListener('change', applyManual);

  if (opts.satBtn) {
    var satBtn = document.getElementById(opts.satBtn);
    if (satBtn) {
      satBtn.addEventListener('click', function () {
        usingSat = !usingSat;
        if (usingSat) {
          map.removeLayer(osm);
          sat.addTo(map);
        } else {
          map.removeLayer(sat);
          osm.addTo(map);
        }
        satBtn.classList.toggle('active', usingSat);
        satBtn.setAttribute('aria-pressed', usingSat ? 'true' : 'false');
      });
    }
  }
  if (opts.locateBtn) {
    var locBtn = document.getElementById(opts.locateBtn);
    var geoStatus = opts.geoStatus ? document.getElementById(opts.geoStatus) : null;
    function geoMsg(text, isError) {
      if (!geoStatus) return;
      geoStatus.textContent = text;
      geoStatus.classList.toggle('d-none', !text);
      geoStatus.classList.toggle('text-danger', !!isError);
    }
    function setBusy(busy) {
      if (!locBtn) return;
      locBtn.disabled = busy;
      locBtn.classList.toggle('kcd-locating', busy);
      if (busy) locBtn.setAttribute('aria-busy', 'true');
      else locBtn.removeAttribute('aria-busy');
    }
    if (locBtn) {
      locBtn.addEventListener('click', function () {
        if (!navigator.geolocation) {
          geoMsg('Browser Anda tidak mendukung GPS. Tandai lokasi manual di peta.', true);
          return;
        }
        setBusy(true);
        geoMsg('Mencari lokasi GPS Anda…');
        navigator.geolocation.getCurrentPosition(function (pos) {
          setBusy(false);
          var ll = L.latLng(pos.coords.latitude, pos.coords.longitude);
          marker.setLatLng(ll);
          sync(ll);
          map.setView(ll, 15);
          geoMsg('Pin dipindah ke lokasi GPS Anda. Geser pin bila perlu dikoreksi.');
        }, function (err) {
          setBusy(false);
          var msgs = {
            1: 'Izin lokasi ditolak. Izinkan akses GPS di browser, atau tandai lokasi manual.',
            2: 'Lokasi tidak tersedia (sinyal GPS lemah). Coba lagi atau tandai manual.',
            3: 'Waktu pencarian lokasi habis. Coba lagi atau tandai manual.'
          };
          geoMsg(msgs[err && err.code] || 'Gagal mendapatkan lokasi. Tandai manual di peta.', true);
        }, { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 });
      });
    }
  }
  return map;
}

// Forms can request an explicit destructive-action confirmation without
// interpolating untrusted item titles into inline JavaScript.
document.addEventListener('submit', function (event) {
  var form = event.target;
  if (form.matches && form.matches('form[data-confirm]') && !window.confirm(form.getAttribute('data-confirm'))) {
    event.preventDefault();
  }
});

// Searchable <select data-searchable>: native selects have no search UI, and
// the wilayah list is now long enough that scrolling is painful. The filter
// rebuilds the option list from a snapshot, so typing never loses data.
(function () {
  var PLACEHOLDER = 'Cari wilayah…';

  function enhance(select) {
    if (select.dataset.searchableReady === '1') return;
    select.dataset.searchableReady = '1';

    var snapshot = Array.prototype.map.call(select.options, function (o) {
      return { value: o.value, text: o.textContent, disabled: o.disabled };
    });
    if (snapshot.length < 8) return; // short lists do not need a filter

    var input = document.createElement('input');
    input.type = 'search';
    input.className = 'form-control form-control-sm mb-1 kcd-select-search';
    input.placeholder = select.dataset.searchPlaceholder || PLACEHOLDER;
    input.setAttribute('aria-label', input.placeholder);
    input.autocomplete = 'off';
    select.parentNode.insertBefore(input, select);

    function render() {
      var q = input.value.trim().toLowerCase();
      var current = select.value;
      var frag = document.createDocumentFragment();
      var shown = 0;

      snapshot.forEach(function (item) {
        var matches = !q || item.text.toLowerCase().indexOf(q) !== -1;
        // The empty "all" row and the current choice stay visible so a filter
        // can never silently drop what the user already picked.
        if (!matches && item.value !== '' && item.value !== current) return;
        var opt = document.createElement('option');
        opt.value = item.value;
        opt.textContent = item.text;
        if (item.disabled) opt.disabled = true;
        frag.appendChild(opt);
        shown++;
      });

      while (select.firstChild) select.removeChild(select.firstChild);
      select.appendChild(frag);
      if (current) select.value = current;
      select.classList.toggle('kcd-select-no-match', shown <= 1 && !!q);
    }

    input.addEventListener('input', render);
    input.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { input.value = ''; render(); }
    });
  }

  function scan() {
    var list = document.querySelectorAll('select[data-searchable]');
    for (var i = 0; i < list.length; i++) enhance(list[i]);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', scan);
  } else {
    scan();
  }
})();

// Amber alert: the search radius only makes sense for a missing child. Any
// <select data-radius-target="elementId"> reveals that block when the chosen
// category's data-slug is "amber-alert", and clears the value when hidden so a
// stale radius is never submitted for an unrelated event.
(function () {
  var AMBER_SLUG = 'amber-alert';

  function bind(select) {
    if (select.dataset.radiusBound === '1') return;
    select.dataset.radiusBound = '1';
    var wrap = document.getElementById(select.dataset.radiusTarget);
    if (!wrap) return;
    var field = wrap.querySelector('select, input');

    function sync() {
      var opt = select.options[select.selectedIndex];
      var show = !!opt && opt.dataset.slug === AMBER_SLUG;
      wrap.classList.toggle('d-none', !show);
      if (field) {
        field.required = show;
        if (!show) field.value = '';
      }
    }

    select.addEventListener('change', sync);
    sync();
  }

  function scan() {
    var list = document.querySelectorAll('select[data-radius-target]');
    for (var i = 0; i < list.length; i++) bind(list[i]);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', scan);
  } else {
    scan();
  }
})();

// Night mode: toggle via navbar button, persist in localStorage.
// The head_common bootstrap script already applies data-theme before paint
// so this only keeps the button label/icon in sync and handles clicks.
(function () {
  var KEY = 'kcd-theme';
  function isDark() {
    return document.documentElement.getAttribute('data-theme') === 'dark';
  }
  function apply(dark) {
    if (dark) document.documentElement.setAttribute('data-theme', 'dark');
    else document.documentElement.removeAttribute('data-theme');
    try { localStorage.setItem(KEY, dark ? 'dark' : 'light'); } catch (e) {}
    var btn = document.getElementById('kcdThemeToggle');
    if (!btn) return;
    btn.setAttribute('aria-pressed', dark ? 'true' : 'false');
    btn.setAttribute('aria-label', dark ? 'Aktifkan mode siang' : 'Aktifkan mode malam');
    btn.title = dark ? 'Mode siang' : 'Mode malam';
    var icon = btn.querySelector('i');
    if (icon) icon.className = dark ? 'bi bi-sun' : 'bi bi-moon-stars';
    var label = btn.querySelector('span');
    if (label) label.textContent = dark ? 'Siang' : 'Malam';
  }
  document.addEventListener('DOMContentLoaded', function () {
    apply(isDark());
    var btn = document.getElementById('kcdThemeToggle');
    if (btn) {
      btn.addEventListener('click', function () { apply(!isDark()); });
    }
  });
})();
