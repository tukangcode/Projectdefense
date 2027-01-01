(function () {
  var status = document.getElementById('homeMapStatus');
  var map = L.map('homeMapPreview', {
    center: [-0.45, 117.0], zoom: 11, minZoom: 9, maxZoom: 17,
    zoomControl: false, scrollWheelZoom: false
  });
  L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
    maxZoom: 19,
    attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>'
  }).addTo(map);
  L.control.zoom({ position: 'bottomright' }).addTo(map);
  window.kcdHomeMap = map;

  // Leaflet creates tile images dynamically. Explicit dimensions avoid layout
  // instability and keep the real-browser performance gate meaningful.
  function dimensionTiles() {
    document.querySelectorAll('#homeMapPreview img.leaflet-tile:not([width])').forEach(function (img) {
      img.setAttribute('width', '256');
      img.setAttribute('height', '256');
    });
  }
  dimensionTiles();
  new MutationObserver(dimensionTiles).observe(document.getElementById('homeMapPreview'), { childList: true, subtree: true });

  function escapeHtml(text) {
    var d = document.createElement('div');
    d.textContent = text || '';
    return d.innerHTML;
  }
  function validPoint(item) {
    var lat = Number(item.latitude), lng = Number(item.longitude);
    return Number.isFinite(lat) && Number.isFinite(lng) && Math.abs(lat) <= 90 && Math.abs(lng) <= 180;
  }
  var customIcons = { report:1, power:1, water:1, fire:1, crash:1, riot:1, police:1, aparat:1, road:1, alert:1, theft:1, question:1, 'economic-activity':1, demonstration:1, raid:1, gunfire:1, amber:1, robbery:1, 'mental-health':1, refugee:1, airstrike:1, infantry:1, 'military-vehicle':1 };
  function eventIcon(name) {
    name = String(name || 'report').replace(/^bi-/, '');
    return customIcons[name] ? '<svg class="kcd-svg-icon" aria-hidden="true"><use href="' + (window.KCD_BASE||'') + '/static/img/kcd-icons.svg#' + name + '"></use></svg>' : '<i class="bi bi-geo-alt-fill"></i>';
  }
  function loadPreview() {
    if (status) status.textContent = 'Memuat peta…';
    fetch((window.KCD_BASE||'')+'/api/map?event_window=24h', { headers: { Accept: 'application/json' } })
      .then(function (response) {
        if (!response.ok) throw new Error('HTTP ' + response.status);
        return response.json();
      })
      .then(function (data) {
        var bounds = [];
        (data.reports || []).forEach(function (report) {
          if (!validPoint(report)) return;
          var lat = Number(report.latitude), lng = Number(report.longitude);
          var color = escapeHtml(report.color || '#06525c');
          var marker = L.marker([lat, lng], {
            title: report.title || 'Laporan kejadian',
            alt: report.title || 'Laporan kejadian',
            icon: L.divIcon({
               html: '<div class="custom-marker" style="--kcd-marker-color:' + color + '">' + eventIcon(report.icon) + '</div>',
              className: '', iconSize: [44, 44], iconAnchor: [22, 40]
            })
          });
          marker.bindPopup('<strong>' + escapeHtml(report.title) + '</strong><br><a href="' + (window.KCD_BASE||'') + '/report/' + Number(report.id) + '">Lihat detail laporan</a>');
          marker.addTo(map);
          bounds.push([lat, lng]);
        });
        var count = document.getElementById('homeMapReportCount');
        if (count) count.textContent = bounds.length;
        if (bounds.length) map.fitBounds(bounds, { padding: [28, 28], maxZoom: 12 });
        if (status) status.textContent = 'Data peta aktif';
      })
      .catch(function () {
        if (status) status.innerHTML = 'Peta belum termuat. <button type="button" class="modern-retry" id="homeMapRetry">Coba lagi</button>';
        var retry = document.getElementById('homeMapRetry');
        if (retry) retry.addEventListener('click', loadPreview, { once: true });
      });
  }
  loadPreview();
})();
