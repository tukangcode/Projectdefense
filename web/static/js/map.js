(function () {
  function escapeHtml(text) {
    if (!text) return '';
    var d = document.createElement('div');
    d.textContent = text;
    return d.innerHTML;
  }
  function formatDate(datetime) {
    var d = new Date(datetime);
    if (isNaN(d.getTime())) return datetime || '';
    return d.toLocaleString('id-ID', { day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  }
  function biIcon(icon) {
    icon = (icon || 'exclamation-circle').replace(/^bi-?/i, '');
    return icon || 'exclamation-circle';
  }

  var customIcons = { gang:1, risk:1, eco:1, fish:1, market:1, supermarket:1, tumpah:1, distributor:1, producer:1, 'shield-heart':1, report:1, power:1, water:1, fire:1, crash:1, riot:1, police:1, aparat:1, road:1, alert:1, theft:1, question:1, 'economic-activity':1, demonstration:1, raid:1, gunfire:1, amber:1, robbery:1, 'mental-health':1, refugee:1, airstrike:1, infantry:1, 'military-vehicle':1 };
  function markerIcon(icon, fallback) {
    var name = biIcon(icon);
    var body = customIcons[name]
      ? '<svg class="kcd-svg-icon" aria-hidden="true"><use href="' + (window.KCD_BASE||'') + '/static/img/kcd-icons.svg#' + name + '"></use></svg>'
      : '<i class="bi bi-' + (name && /^[a-z0-9-]+$/.test(name) ? name : fallback) + '"></i>';
    return body || '<i class="bi bi-' + fallback + '"></i>';
  }

  function markerColor(color, fallback) {
    return /^#[0-9a-f]{3,8}$/i.test(String(color || '')) ? color : fallback;
  }

  function validCoordinates(latitude, longitude) {
    var lat = parseFloat(latitude), lng = parseFloat(longitude);
    return isFinite(lat) && isFinite(lng) && Math.abs(lat) <= 90 && Math.abs(lng) <= 180;
  }

  // minZoom 7 lets OSM/satellite zoom out to the whole region (was 10 — too tight).
  var map = L.map('mapPublic', { center: [-0.45, 117.0], zoom: 11, minZoom: 7, maxZoom: 18 });
  var osm = L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
    attribution: '&copy; OpenStreetMap', maxZoom: 19
  }).addTo(map);
  var sat = L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}', {
    attribution: 'Esri', maxZoom: 19
  });
  L.control.layers({ OpenStreetMap: osm, 'Satelit': sat }, null, { position: 'topright' }).addTo(map);
  // Handy for debugging from the console and for automated checks.
  window.kcdMap = map;

  function dimensionTiles() {
    document.querySelectorAll('#mapPublic img.leaflet-tile:not([width])').forEach(function (img) {
      img.setAttribute('width', '256');
      img.setAttribute('height', '256');
    });
  }
  dimensionTiles();
  new MutationObserver(dimensionTiles).observe(document.getElementById('mapPublic'), { childList: true, subtree: true });

  // ---- Layers ------------------------------------------------------------
  // LiveUAMap-style: every report/facility keeps its own icon at every zoom.
  // No MarkerCluster "number bubbles" — users can read the event type without
  // clicking a stack first.
  var STATUS_RANK = { selesai: 0, belum_diverifikasi: 1, diverifikasi: 2, berlangsung: 3 };
  function cssToken(name) {
    return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  }
  var STATUS_COLOR = {
    selesai: cssToken('--kcd-status-done'),
    belum_diverifikasi: cssToken('--kcd-status-pending'),
    diverifikasi: cssToken('--kcd-status-verified'),
    berlangsung: cssToken('--kcd-status-ongoing')
  };

  var reportLayer = L.layerGroup().addTo(map);
  var facilityLayer = L.layerGroup().addTo(map);

  var zoneLayer = L.layerGroup().addTo(map);
  var quakeLayer = L.layerGroup().addTo(map);
  var hotspotLayer = L.layerGroup().addTo(map);
  // Wilayah outlines start hidden (off) — admin boundaries are context, not the main view.
  var regionLayer = L.layerGroup();
  var gangLayer = L.layerGroup();
  var riskLayer = L.layerGroup();
  var ecoLayer = L.layerGroup();
  L.control.layers(null, {
    Laporan: reportLayer, Fasilitas: facilityLayer,
    'Gempa (BMKG/USGS)': quakeLayer, 'Hotspot Karhutla': hotspotLayer,
    Zona: zoneLayer, Wilayah: regionLayer,
    Geng: gangLayer, Risiko: riskLayer, Ekonomi: ecoLayer
  }, { collapsed: true, position: 'topright' }).addTo(map);
  map.on('layeradd layerremove', function () { updateEmptyState(); });

  var facilityColors = {
    lapangan: '#28a745', puskesmas: '#0d6efd', station_pemadam: '#dc3545', rumah_sakit: '#0d6efd',
    klinik: '#20c997', markas_tentara: '#6f42c1', brigade_volunter: '#fd7e14', ambulan_lokal: '#198754',
    pasar: '#ffc107', posban: '#6610f2', kantor_polis: '#007bff', distributor_pangan: '#198754',
    toko_besar: '#6c757d', minimarket: '#17a2b8', lainnya: '#343a40'
  };

  var statusLabels = {
    belum_diverifikasi: 'Belum Diverifikasi',
    diverifikasi: 'Diverifikasi',
    berlangsung: 'Berlangsung',
    selesai: 'Selesai'
  };
  var statusClasses = {
    belum_diverifikasi: 'kcd-status--pending',
    diverifikasi: 'kcd-status--verified',
    berlangsung: 'kcd-status--ongoing',
    selesai: 'kcd-status--done'
  };

  var lastVersion = 0;
  var fittedOnce = false;
  var lastUpdatedAt = 0;
  var seenReports = null;   // null until the first render completes
  var inflight = null;
  var requestGeneration = 0;
  var reloadTimer = null;
  var sseConnected = false;
  var fetchUpdating = false;
  var lastData = null;
  var lastReportCount = 0;
  var lastLiveState = '';
  var userLocationMarker = null;
  var selectedAreaSlug = new URLSearchParams(window.MAP_INITIAL_QS || '').get('area');
  var selectedAreaFocused = false;

  // ---- LiveUAMap-style event feed ---------------------------------------
  var feedList = document.getElementById('eventFeed');
  var feedEmpty = document.getElementById('feedEmpty');
  var reportMarkers = {};
  var activeFeedId = null;

  function feedTime(datetime) {
    var t = new Date(datetime).getTime();
    if (!isFinite(t)) return datetime || '';
    return humanAgo(Date.now() - t);
  }

  function renderFeed(data) {
    if (!feedList) return;
    var reports = (data.reports || []).filter(function (r) {
      return validCoordinates(r.latitude, r.longitude);
    });
    reports.sort(function (a, b) {
      return new Date(b.incident_time || 0) - new Date(a.incident_time || 0);
    });
    var html = '';
    // Newest first, capped at 120 — older events drop off and can be found
    // again through the map filters.
    reports.slice(0, 120).forEach(function (r) {
      var color = markerColor(r.color, '#dc3545');
      var id = String(r.id);
      html += '<li class="event' + (id === activeFeedId ? ' is-active' : '') + '" style="--kcd-event-color:' + color + '">' +
        '<button type="button" class="event-open" data-report-id="' + escapeHtml(id) + '" aria-label="Tampilkan di peta: ' + escapeHtml(r.title || 'laporan') + '">' +
          '<span class="top-info"><span class="event-icon" aria-hidden="true">' + markerIcon(r.icon, 'geo-alt-fill') + '</span>' +
          '<span class="date_add">' + escapeHtml(feedTime(r.incident_time)) + '</span>' +
          (r.category_name ? '<span class="top-right event-cat">' + escapeHtml(r.category_name) + '</span>' : '') +
        '</span>' +
        '<span class="title">' + escapeHtml(r.title || 'Laporan kejadian') + '</span>' +
        '<span class="event-meta">' +
          '<span class="event-status ' + (statusClasses[r.status] || statusClasses.belum_diverifikasi) + '">' + escapeHtml(statusLabels[r.status] || r.status) + '</span>' +
          (r.region ? '<span>' + escapeHtml(r.region) + '</span>' : '') +
          (r.location_name ? '<span class="event-loc">' + escapeHtml(r.location_name) + '</span>' : '') +
        '</span>' +
      '</button></li>';
    });
    feedList.innerHTML = html;
    feedList.hidden = reports.length === 0;
    if (feedEmpty) feedEmpty.hidden = reports.length > 0;
  }

  function highlightFeed(id) {
    activeFeedId = id ? String(id) : null;
    if (!feedList) return;
    feedList.querySelectorAll('.event').forEach(function (li) {
      var btn = li.querySelector('.event-open');
      var match = !!(btn && activeFeedId && btn.getAttribute('data-report-id') === activeFeedId);
      li.classList.toggle('is-active', match);
      if (match && li.scrollIntoView) {
        li.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      }
    });
  }

  function focusReport(id, fromMarker) {
    var m = reportMarkers[String(id)];
    if (!m || !m.getLatLng) return;
    highlightFeed(id);
    // Mild focus — enough to see the neighbourhood, not street-level.
    var targetZoom = Math.max(map.getZoom(), fromMarker ? 13 : 14);
    if (targetZoom > 14) targetZoom = 14;
    map.flyTo(m.getLatLng(), targetZoom, { duration: 0.5 });
    setTimeout(function () {
      if (m.openPopup) m.openPopup();
    }, fromMarker ? 300 : 550);
  }

  if (feedList) {
    feedList.addEventListener('click', function (e) {
      var btn = e.target.closest && e.target.closest('.event-open');
      if (!btn) return;
      focusReport(btn.getAttribute('data-report-id'), false);
    });
  }

  // Soft spiral offset so overlapping reports stay readable (LiveUAMap-style),
  // without collapsing them into a number bubble.
  function softOffset(lat, lng, slot) {
    if (!slot) return [lat, lng];
    var angle = (slot * 137.508) * Math.PI / 180;
    var ring = Math.ceil(slot / 6);
    var radius = 0.00011 * ring; // ~12m per ring
    return [lat + Math.cos(angle) * radius, lng + Math.sin(angle) * radius];
  }


  function currentQuery() {
    var form = document.getElementById('mapFilterForm');
    var fd = new FormData(form);
    var params = new URLSearchParams();
    fd.forEach(function (v, k) {
      if (v !== '' && v !== null) params.set(k, v);
    });
    if (!form.show_completed.checked) params.delete('show_completed');
    else params.set('show_completed', '1');
    if (form.status.value === 'selesai') params.set('show_completed', '1');
    return params.toString();
  }

  function hasActiveFilters() {
    var form = document.getElementById('mapFilterForm');
    return !!(form.region.value || (form.category && form.category.value !== '0') ||
      form.status.value || form.zone.value || form.facility_type.value ||
      form.incident_date.value || form.show_completed.checked);
  }

  function syncCompletedFilter() {
    var form = document.getElementById('mapFilterForm');
    var isCompleted = form.status.value === 'selesai';
    if (isCompleted) form.show_completed.checked = true;
    var hint = document.getElementById('statusHint');
    if (hint) hint.hidden = !isCompleted;
  }

  // ---- Live indicator ---------------------------------------------------
  var liveStates = {
    live: { text: 'live', cls: '' },
    updating: { text: 'memperbarui…', cls: 'is-warn' },
    updated: { text: 'diperbarui', cls: '' },
    reconnect: { text: 'menyambung ulang…', cls: 'is-warn' },
    offline: { text: 'offline', cls: 'is-off' },
    'no-sse': { text: 'tanpa live', cls: 'is-warn' }
  };

  function announce(text) {
    var el = document.getElementById('mapAnnouncer');
    if (el) el.textContent = text;
  }

  function setLive(state) {
    var st = liveStates[state] || liveStates.live;
    var el = document.getElementById('liveStatus');
    if (el) el.textContent = st.text;
    var dot = document.getElementById('liveDot');
    if (dot) dot.className = 'live-dot ' + st.cls;
    if (state !== lastLiveState) {
      announce('Status peta: ' + st.text);
      lastLiveState = state;
    }
  }

  // ---- Last-updated stamp ----------------------------------------------
  function humanAgo(ms) {
    var s = Math.round(ms / 1000);
    if (s < 5) return 'baru saja';
    if (s < 60) return s + ' detik lalu';
    var m = Math.floor(s / 60);
    if (m < 60) return m + ' menit lalu';
    var h = Math.floor(m / 60);
    if (h < 24) return h + ' jam lalu';
    return Math.floor(h / 24) + ' hari lalu';
  }

  function renderUpdated() {
    var el = document.getElementById('lastUpdated');
    if (!el) return;
    if (!lastUpdatedAt) { el.textContent = '—'; return; }
    el.textContent = humanAgo(Date.now() - lastUpdatedAt);
  }
  setInterval(renderUpdated, 15000);

  // ---- Toast ------------------------------------------------------------
  var toastTimer = null;
  function showToast(text) {
    var el = document.getElementById('mapToast');
    if (!el) return;
    el.textContent = text;
    el.classList.add('is-visible');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.classList.remove('is-visible'); }, 4000);
  }

  function setMapError(show, message) {
    var el = document.getElementById('mapError');
    if (el) el.hidden = !show;
    if (message) document.getElementById('mapErrorText').textContent = message;
  }

  function updateEmptyState() {
    var el = document.getElementById('mapEmpty');
    if (!el || !lastData) return;
    var text = '';
    if (lastReportCount === 0) {
      text = hasActiveFilters()
        ? 'Tidak ada laporan yang cocok dengan filter aktif. Ubah atau reset filter.'
        : 'Belum ada laporan pada rentang waktu ini.';
      if (!map.hasLayer(reportLayer)) text += ' Layer Laporan sedang disembunyikan.';
    } else if (!map.hasLayer(reportLayer)) {
      text = lastReportCount + ' laporan ditemukan, tetapi layer Laporan sedang disembunyikan.';
    }
    document.getElementById('mapEmptyText').textContent = text;
    el.hidden = !text;
  }

  function render(data, markNew) {
    reportMarkers = {};
    reportLayer.clearLayers();
    facilityLayer.clearLayers();
    zoneLayer.clearLayers();
    regionLayer.clearLayers();
    gangLayer.clearLayers();
    riskLayer.clearLayers();
    ecoLayer.clearLayers();
    var markers = [];
    var pulse = [];

    // Draw larger zones first so smaller enclaves paint on top
    var zonesSorted = (data.zones || []).slice().sort(function (a, b) {
      function roughArea(z) {
        try {
          var g = typeof z.geojson === 'string' ? JSON.parse(z.geojson) : z.geojson;
          var ring = (g.coordinates && g.coordinates[0]) ||
            (g.geometry && g.geometry.coordinates && g.geometry.coordinates[0]);
          if (!ring || ring.length < 3) return 0;
          var minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
          ring.forEach(function (p) {
            if (p[0] < minX) minX = p[0]; if (p[0] > maxX) maxX = p[0];
            if (p[1] < minY) minY = p[1]; if (p[1] > maxY) maxY = p[1];
          });
          return Math.abs((maxX - minX) * (maxY - minY));
        } catch (e) { return 0; }
      }
      return roughArea(b) - roughArea(a);
    });
    zonesSorted.forEach(function (z) {
      try {
        var gj = typeof z.geojson === 'string' ? JSON.parse(z.geojson) : z.geojson;
        var layer = L.geoJSON(gj, {
          style: { color: z.color || '#0d6efd', weight: 2, fillOpacity: 0.12 }
        });
        layer.bindPopup('<strong>' + escapeHtml(z.name) + '</strong>');
        zoneLayer.addLayer(layer);
      } catch (e) { /* ignore bad geojson */ }
    });

    // Wilayah outlines (administrative). Click → fitBounds + filter by that region.
    (data.regions || []).forEach(function (reg) {
      if (!reg.geojson) return;
      try {
        var rgj = typeof reg.geojson === 'string' ? JSON.parse(reg.geojson) : reg.geojson;
        var rLayer = L.geoJSON(rgj, {
          style: {
            color: reg.color || '#6c757d', weight: 2, dashArray: '8 5',
            fillColor: reg.color || '#6c757d', fillOpacity: 0.05
          }
        });
        rLayer.bindPopup(
          '<strong>' + escapeHtml(reg.name) + '</strong><br>' +
          '<button type="button" class="btn btn-sm btn-dark mt-2 js-region-filter" data-region="' +
          escapeHtml(reg.name) + '">Lihat wilayah ini</button>'
        );
        rLayer.on('click', function () {
          if (rLayer.getBounds) map.fitBounds(rLayer.getBounds().pad(0.15));
        });
        regionLayer.addLayer(rLayer);
      } catch (e) { /* ignore bad geojson */ }
    });

    // Special areas (GANG / Risk / ECO) — one toggle per type.
    var specialLayers = { gang: gangLayer, risk: riskLayer, eco: ecoLayer };
    var specialLabels = { gang: 'Geng', risk: 'Risiko', eco: 'Ekonomi' };
    (data.special_areas || []).forEach(function (a) {
      if (!a.geojson) return;
      var layer = specialLayers[a.type];
      if (!layer) return;
      try {
        var agj = typeof a.geojson === 'string' ? JSON.parse(a.geojson) : a.geojson;
        var aLayer = L.geoJSON(agj, {
          style: {
            color: a.color || '#dc3545', weight: 2,
            fillColor: a.color || '#dc3545', fillOpacity: 0.18
          }
        });
        aLayer.bindPopup(
          '<div style="min-width:200px">' +
          '<span class="badge kcd-category-badge mb-1" style="--kcd-category-color:' + escapeHtml(a.color || '#dc3545') + '"><span class="kcd-color-dot" aria-hidden="true"></span>' +
          escapeHtml(specialLabels[a.type] || a.type) + '</span>' +
          '<h6 class="fw-bold mb-1">' + escapeHtml(a.name) + '</h6>' +
          (a.title ? '<p class="small text-muted mb-2">' + escapeHtml(a.title) + '</p>' : '') +
          '<a href="' + (window.KCD_BASE||'') + '/' + escapeHtml(a.type) + '/' + escapeHtml(a.slug) + '" class="btn btn-sm btn-dark w-100">Detail</a>' +
          '</div>'
        );
        aLayer.on('click', function () {
          if (aLayer.getBounds) map.fitBounds(aLayer.getBounds().pad(0.2));
        });
        layer.addLayer(aLayer);
        if (selectedAreaSlug && !selectedAreaFocused && a.slug === selectedAreaSlug) {
          if (!map.hasLayer(layer)) layer.addTo(map);
          if (aLayer.getBounds) map.fitBounds(aLayer.getBounds().pad(0.22));
          selectedAreaFocused = true;
          setTimeout(function () { aLayer.openPopup(); }, 250);
          announce('Area ' + (a.name || '') + ' ditampilkan di peta.');
        }
      } catch (e) { /* ignore bad geojson */ }
    });

    if (selectedAreaSlug && !selectedAreaFocused) {
      selectedAreaFocused = true;
      showToast('Area tidak ditemukan pada peta');
    }

    var nextSeen = {};
    var newCount = 0;
    var overlapSlots = {};
    (data.reports || []).forEach(function (r) {
      if (!validCoordinates(r.latitude, r.longitude)) return;
      nextSeen[r.id] = true;
      var isNew = markNew && seenReports !== null && !seenReports[r.id];
      if (isNew) newCount++;

      var lat = parseFloat(r.latitude);
      var lng = parseFloat(r.longitude);
      // Bucket ~11m cells so near-duplicates fan out a little.
      var cell = lat.toFixed(4) + ',' + lng.toFixed(4);
      var slot = overlapSlots[cell] || 0;
      overlapSlots[cell] = slot + 1;
      var pos = softOffset(lat, lng, slot);

      var color = markerColor(r.color, '#dc3545');
      var icon = L.divIcon({
        html: '<div class="custom-marker" style="--kcd-marker-color:' + color + '">' + markerIcon(r.icon, 'geo-alt-fill') + '</div>',
        className: '', iconSize: [44, 44], iconAnchor: [22, 40], popupAnchor: [0, -38]
      });
      var statusLabel = statusLabels[r.status] || r.status;
      var popup = '<div style="min-width:220px">' +
        '<h6 class="fw-bold mb-1">' + escapeHtml(r.title) + '</h6>' +
        '<span class="badge kcd-category-badge mb-2" style="--kcd-category-color:' + color + '"><span class="kcd-color-dot" aria-hidden="true"></span>' + escapeHtml(r.category_name) + '</span> ' +
        '<span class="badge bg-secondary">' + escapeHtml(r.region || "Belum dipetakan") + '</span> ' +
        '<span class="badge ' + (statusClasses[r.status] || statusClasses.belum_diverifikasi) + '">' + escapeHtml(statusLabel) + '</span>' +
        '<p class="small text-muted mb-1"><i class="bi bi-geo-alt"></i> ' + escapeHtml(r.location_name || 'Tidak diketahui') + '</p>' +
        '<p class="small text-muted mb-1"><i class="bi bi-clock"></i> ' + formatDate(r.incident_time) + '</p>' +
        '<p class="small mb-2">' + escapeHtml((r.description || '').substring(0, 100)) + '</p>' +
        '<a href="' + (window.KCD_BASE||'') + '/report/' + r.id + '" class="btn btn-sm btn-dark w-100">Lihat Detail</a></div>';

      var reportId = String(r.id);
      var m = L.marker(pos, {
        icon: icon,
        title: r.title || 'Laporan kejadian',
        alt: r.title || 'Laporan kejadian',
        kcdRank: STATUS_RANK[r.status] != null ? STATUS_RANK[r.status] : 1,
        kcdColor: STATUS_COLOR[r.status] || color
      }).bindPopup(popup);
      m.on('click', function () {
        focusReport(reportId, true);
      });
      reportLayer.addLayer(m);
      reportMarkers[reportId] = m;
      markers.push(m);
      if (isNew) pulse.push(m);
    });
    seenReports = nextSeen;
    renderFeed(data);

    (data.facilities || []).forEach(function (f) {
      if (!validCoordinates(f.latitude, f.longitude)) return;
       var color = markerColor(facilityColors[f.type], '#0d6efd');
      var icon = L.divIcon({
         html: '<div class="custom-marker is-facility" style="--kcd-marker-color:' + color + '">' + markerIcon(f.icon, 'building') + '</div>',
        className: '', iconSize: [44, 44], iconAnchor: [22, 22], popupAnchor: [0, -22]
      });
      var popup = '<div style="min-width:220px"><h6 class="fw-bold mb-1">' + escapeHtml(f.name) + '</h6>' +
        '<span class="badge kcd-category-badge mb-2" style="--kcd-category-color:' + color + '"><span class="kcd-color-dot" aria-hidden="true"></span>' + escapeHtml((f.type || '').replace(/_/g, ' ')) + '</span> ' +
        '<span class="badge bg-secondary">' + escapeHtml(f.region) + '</span>' +
        '<p class="small text-muted mb-1"><i class="bi bi-geo-alt"></i> ' + escapeHtml(f.address || 'Lokasi fasilitas') + '</p>' +
        '<p class="small text-muted mb-1"><i class="bi bi-telephone"></i> ' + escapeHtml(f.phone || '-') + '</p>' +
        '<a href="' + (window.KCD_BASE||'') + '/facility/' + f.id + '" class="btn btn-sm btn-dark w-100">Detail</a></div>';
      facilityLayer.addLayer(L.marker([parseFloat(f.latitude), parseFloat(f.longitude)], { icon: icon, title: f.name || 'Fasilitas', alt: f.name || 'Fasilitas' }).bindPopup(popup));
    });

    document.getElementById('reportCount').textContent = markers.length;
    document.querySelectorAll('[data-report-count]').forEach(function (el) {
      el.textContent = markers.length;
    });
    lastData = data;
    lastReportCount = markers.length;
    updateEmptyState();
    announce(markers.length + ' laporan ditampilkan di peta.');

    if (newCount > 0) {
      showToast('+' + newCount + ' laporan baru');
      if (pulse.length) {
        setTimeout(function () {
          pulse.forEach(function (m) {
            var el = m.getElement && m.getElement();
            var box = el && el.querySelector('.custom-marker');
            if (!box) return;
            box.classList.add('kcd-new');
            // Drop the class afterwards so a later update can pulse again.
            setTimeout(function () { box.classList.remove('kcd-new'); }, 3800);
          });
        }, 0);
      }
    }

    if (data.meta && data.meta.map_version) {
      lastVersion = data.meta.map_version;
    }
    if (data.meta && data.meta.region && markers.length && !fittedOnce) {
      var group = L.featureGroup(markers);
      map.fitBounds(group.getBounds().pad(0.2));
      if (map.getZoom() > 13) map.setZoom(13);
      fittedOnce = true;
    }
  }

  function loadMap(pushUrl) {
    var qs = currentQuery();
    if (pushUrl) {
      history.replaceState(null, '', (window.KCD_BASE||'') + '/map' + (qs ? '?' + qs : ''));
      fittedOnce = false;
    }
    var generation = ++requestGeneration;
    if (inflight) inflight.abort();
    var controller = (typeof AbortController !== 'undefined') ? new AbortController() : null;
    inflight = controller;

    fetchUpdating = true;
    setLive('updating');
    setMapError(false);
    return fetch((window.KCD_BASE||'')+'/api/map?' + qs, {
      headers: { Accept: 'application/json' },
      signal: controller ? controller.signal : undefined
    })
      .then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      })
      .then(function (data) {
        // Generation checks protect browsers without AbortController and any
        // response that still resolves after its request was superseded.
        if (generation !== requestGeneration) return;
        render(data, !pushUrl);
        lastUpdatedAt = Date.now();
        renderUpdated();
        fetchUpdating = false;
        inflight = null;
        setLive(sseConnected ? 'live' : (window.EventSource ? 'reconnect' : 'no-sse'));
      })
      .catch(function (e) {
        if (generation !== requestGeneration || (e && e.name === 'AbortError')) return;
        console.error('map load failed', e);
        fetchUpdating = false;
        inflight = null;
        setLive('offline');
        setMapError(true, lastData
          ? 'Pembaruan gagal. Data terakhir yang berhasil tetap ditampilkan.'
          : 'Data peta tidak dapat dimuat. Periksa koneksi lalu coba lagi.');
      });
  }

  // Coalesce bursts: a batch of SSE bumps should cause one refetch, not ten.
  function scheduleReload(delay) {
    clearTimeout(reloadTimer);
    reloadTimer = setTimeout(function () { loadMap(false); }, delay || 400);
  }

  document.getElementById('mapFilterForm').addEventListener('submit', function (e) {
    e.preventDefault();
    var dateInput = this.incident_date;
    document.getElementById('eventWindow').disabled = !!(dateInput && dateInput.value);
    syncCompletedFilter();
    loadMap(true);
  });
  document.getElementById('filterStatus').addEventListener('change', syncCompletedFilter);
  document.getElementById('mapRetry').addEventListener('click', function () { loadMap(false); });

  // "Lihat wilayah ini" from a wilayah polygon popup.
  document.addEventListener('click', function (e) {
    var btn = e.target.closest && e.target.closest('.js-region-filter');
    if (!btn) return;
    e.preventDefault();
    var form = document.getElementById('mapFilterForm');
    if (form.region) form.region.value = btn.getAttribute('data-region') || '';
    map.closePopup();
    loadMap(true);
  });

  function setLocationMessage(text, show) {
    var el = document.getElementById('mapLocationStatus');
    if (!el) return;
    el.textContent = text || '';
    el.hidden = !show;
  }
  function restoreLocateButtons() {
    document.querySelectorAll('.js-locate').forEach(function (btn) {
      btn.disabled = false;
      btn.classList.remove('is-loading');
    });
  }
  document.querySelectorAll('.js-locate').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (!navigator.geolocation) {
        setLocationMessage('Browser tidak mendukung GPS. Pilih lokasi dari peta.', true);
        return;
      }
      document.querySelectorAll('.js-locate').forEach(function (other) {
        other.disabled = true;
        other.classList.add('is-loading');
      });
      setLocationMessage('Mencari lokasi Anda…', true);
      navigator.geolocation.getCurrentPosition(function (pos) {
        var ll = [pos.coords.latitude, pos.coords.longitude];
        if (!userLocationMarker) {
          userLocationMarker = L.marker(ll, {
            icon: L.divIcon({
              html: '<div class="user-location-marker"><i class="bi bi-person-fill"></i></div>',
              className: '', iconSize: [32, 32], iconAnchor: [16, 16]
            })
          }).addTo(map).bindPopup('Lokasi Anda');
        } else {
          userLocationMarker.setLatLng(ll);
        }
        userLocationMarker.openPopup();
        map.setView(ll, 15);
        setLocationMessage('Lokasi ditemukan. Marker lokasi Anda diperbarui.', true);
        restoreLocateButtons();
      }, function (error) {
        var message = 'Lokasi tidak dapat diperoleh. Coba lagi atau pilih dari peta.';
        if (error && error.code === 1) message = 'Izin lokasi ditolak. Aktifkan izin lokasi browser atau pilih dari peta.';
        else if (error && error.code === 3) message = 'Pencarian lokasi melewati batas waktu. Coba lagi dari area dengan sinyal lebih baik.';
        setLocationMessage(message, true);
        restoreLocateButtons();
      }, { timeout: 10000, maximumAge: 60000, enableHighAccuracy: false });
    });
  });

  if (window.MAP_INITIAL_QS) {
    var params = new URLSearchParams(window.MAP_INITIAL_QS);
    var form = document.getElementById('mapFilterForm');
    params.forEach(function (v, k) {
      var el = form.elements[k];
      if (!el) return;
      if (el.type === 'checkbox') el.checked = v === '1' || v === 'on';
      else el.value = v;
    });
    document.getElementById('eventWindow').disabled = !!(form.incident_date && form.incident_date.value);
  }
  syncCompletedFilter();

  // ---- Live external hazard feeds (BMKG/USGS, Open-Meteo, NASA FIRMS) ----
  function aqiClassFor(aqi) {
    if (aqi == null) return 'is-good';
    if (aqi <= 50) return 'is-good';
    if (aqi <= 100) return 'is-mod';
    if (aqi <= 150) return 'is-sens';
    return 'is-bad';
  }

  function safeExternalURL(u) {
    if (!u) return '';
    return /^https?:\/\//i.test(String(u)) ? String(u) : '';
  }

  function renderHazards(data) {
    quakeLayer.clearLayers();
    hotspotLayer.clearLayers();

    var quakes = data.earthquakes || [];
    var hotspots = data.hotspots || [];
    var weather = data.weather || [];

    quakes.forEach(function (q) {
      if (!validCoordinates(q.latitude, q.longitude)) return;
      var lat = parseFloat(q.latitude), lng = parseFloat(q.longitude);
      var mag = q.magnitude != null ? Number(q.magnitude) : 0;
      var sevColor = q.severity === 'critical' ? '#c81e3f' : (q.severity === 'warning' ? '#d97706' : '#ca8a04');
      var radiusM = Math.max(12000, Math.min(180000, Math.pow(2, Math.max(1, mag - 2)) * 12000));
      L.circle([lat, lng], {
        radius: radiusM, color: sevColor, weight: 1.5, dashArray: '4 4',
        fillColor: sevColor, fillOpacity: 0.1
      }).addTo(quakeLayer);

      var badge = mag ? 'M' + mag.toFixed(1) : 'G';
      var icon = L.divIcon({
        html: '<div class="quake-marker is-' + escapeHtml(q.severity || 'advisory') + '">' + escapeHtml(badge) + '</div>',
        className: '', iconSize: [42, 42], iconAnchor: [21, 21], popupAnchor: [0, -20]
      });
      var ext = safeExternalURL(q.url);
      var popup = '<div style="min-width:220px">' +
        '<span class="badge bg-danger mb-1">' + escapeHtml(q.source || 'BMKG') + '</span> ' +
        '<h6 class="fw-bold mb-1">' + escapeHtml(q.title) + '</h6>' +
        '<p class="small mb-1">' + escapeHtml(q.summary || '') + '</p>' +
        '<p class="small text-muted mb-2"><i class="bi bi-clock"></i> ' + escapeHtml(formatDate(q.observed_at)) + '</p>' +
        (ext ? '<a href="' + escapeHtml(ext) + '" target="_blank" rel="noopener noreferrer" class="btn btn-sm btn-outline-dark w-100">Sumber resmi</a>' : '') +
        '</div>';
      L.marker([lat, lng], { icon: icon, title: q.title || 'Gempa', alt: q.title || 'Gempa' })
        .bindPopup(popup)
        .addTo(quakeLayer);
    });

    hotspots.forEach(function (h) {
      if (!validCoordinates(h.latitude, h.longitude)) return;
      var lat = parseFloat(h.latitude), lng = parseFloat(h.longitude);
      var frp = h.magnitude != null ? Number(h.magnitude) : 5;
      var col = h.severity === 'warning' ? '#dc2626' : '#ea580c';
      var rad = Math.max(5, Math.min(13, 4 + Math.sqrt(Math.max(1, frp))));
      var popup = '<div style="min-width:200px">' +
        '<span class="badge bg-warning text-dark mb-1">' + escapeHtml(h.source || 'NASA FIRMS') + '</span>' +
        '<h6 class="fw-bold mb-1">' + escapeHtml(h.title) + '</h6>' +
        '<p class="small mb-1">' + escapeHtml(h.summary || '') + '</p>' +
        '<p class="small text-muted mb-0"><i class="bi bi-clock"></i> ' + escapeHtml(formatDate(h.observed_at)) + '</p>' +
        '</div>';
      L.circleMarker([lat, lng], {
        radius: rad, color: '#fff', weight: 1.5, fillColor: col, fillOpacity: 0.85
      }).bindPopup(popup).addTo(hotspotLayer);
    });

    var bar = document.getElementById('hazardStatusBar');
    if (!bar) return;
    var feeds = (data.meta || {}).feeds || {};
    var messages = { pending: 'menunggu data', disabled: 'nonaktif', stale: 'data lama', error: 'gagal diperbarui' };
    function status(name) { return (feeds[name] || {}).status || 'error'; }
    function chip(name, label, count, icon) {
      var state = status(name);
      var text = state === 'ok' ? count + ' ' + label : label + ' · ' + (messages[state] || 'tidak tersedia');
      if (state !== 'ok' && count) text += ' (' + count + ' tersimpan)';
      return '<span class="hazard-chip"><i class="bi bi-' + icon + '"></i> ' + escapeHtml(text) + '</span>';
    }
    if (['weather', 'earthquakes', 'hotspots'].every(function (k) { return status(k) === 'disabled'; })) {
      bar.hidden = true;
      return;
    }
    var html = '';
    if (status('weather') !== 'ok') {
      html += '<div class="hazard-alert-note">Cuaca · ' + escapeHtml(messages[status('weather')] || 'tidak tersedia') + '</div>';
    }
    if (weather.length) {
      html += '<div class="hazard-weather-list">';
      weather.forEach(function (w) {
        var stamp = String(w.observed_at || '').replace('T', ' ');
        if (w.stale) {
          html += '<div class="hazard-alert-note">' + escapeHtml(w.station_name) +
            ' · Data cuaca kedaluwarsa' + (stamp ? ' · ' + escapeHtml(stamp) + ' WITA' : '') + '</div>';
          return;
        }
        var aqiHtml = w.us_aqi != null
          ? '<span class="hazard-aqi-pill ' + aqiClassFor(w.us_aqi) + '">AQI ' + escapeHtml(String(w.us_aqi)) + '</span>'
          : '';
        html += '<div class="hazard-weather-row">' +
          '<span class="hazard-station">' + escapeHtml(w.station_name) + '</span>' +
          '<span class="hazard-temp">' + Math.round(Number(w.temperature_c || 0)) + '°C · ' + escapeHtml(w.weather_label || '') + '</span>' +
          '<small>' + escapeHtml(stamp) + ' WITA</small>' + aqiHtml +
          '</div>';
        if (w.alert_text) {
          html += '<div class="hazard-alert-note is-' + escapeHtml(w.alert_level || 'advisory') + '"><i class="bi bi-exclamation-triangle" aria-hidden="true"></i> ' + escapeHtml(w.station_name) + ': ' + escapeHtml(w.alert_text) + '</div>';
        }
      });
      html += '</div>';
    }
    html += '<div class="hazard-counts">' +
      chip('earthquakes', 'gempa', quakes.length, 'activity') +
      chip('hotspots', 'hotspot', hotspots.length, 'fire') +
      '</div>';
    bar.innerHTML = html;
    bar.hidden = false;
  }

  var hazardRequest = 0;
  function loadHazards() {
    var request = ++hazardRequest;
    var controller = new AbortController();
    var timer = setTimeout(function () { controller.abort(); }, 20000);
    return fetch((window.KCD_BASE || '') + '/api/hazards', {
      headers: { Accept: 'application/json' }, signal: controller.signal
    }).then(function (r) {
      if (!r.ok) throw Error('hazards');
      return r.json();
    }).then(function (data) {
      if (request === hazardRequest) renderHazards(data);
    }).catch(function () {
      if (request !== hazardRequest) return;
      var bar = document.getElementById('hazardStatusBar');
      if (bar) {
        bar.textContent = 'Pantauan bahaya gagal diperbarui. Penanda yang tersisa berasal dari data terakhir.';
        bar.hidden = false;
      }
    }).finally(function () { clearTimeout(timer); });
  }

  loadMap(false);
  loadHazards();
  setInterval(loadHazards, 5 * 60 * 1000);

  // SSE: refetch only when data changes
  var sseRetry = 0;
  function connectSSE() {
    if (!window.EventSource) {
      sseConnected = false;
      setLive('no-sse');
      return;
    }
    var es = new EventSource((window.KCD_BASE||'')+'/api/events');
    es.onopen = function () {
      sseConnected = true;
      sseRetry = 0;
      if (!fetchUpdating) setLive('live');
    };
    es.addEventListener('hello', function (ev) {
      sseConnected = true;
      sseRetry = 0;
      try {
        var d = JSON.parse(ev.data);
        if (d.version && lastVersion && d.version > lastVersion) scheduleReload(150);
        lastVersion = d.version || lastVersion;
        setLive('live');
      } catch (e) {}
    });
    es.addEventListener('map_changed', function (ev) {
      sseConnected = true;
      var reason = '';
      try { reason = (JSON.parse(ev.data) || {}).reason || ''; } catch (e) {}
      if (reason.indexOf('hazards') === 0) {
        loadHazards();
        return;
      }
      scheduleReload(400);
      setLive('updated');
      setTimeout(function () {
        var el = document.getElementById('liveStatus');
        if (el && el.textContent === 'diperbarui') setLive('live');
      }, 2000);
    });
    es.addEventListener('ping', function (ev) {
      try {
        var d = JSON.parse(ev.data);
        if (d.version && lastVersion && d.version > lastVersion) scheduleReload(150);
        lastVersion = d.version || lastVersion;
      } catch (e) {}
    });
    es.onerror = function () {
      sseConnected = false;
      setLive('reconnect');
      es.close();
      // Back off up to 30s so a dead server isn't hammered by every open tab.
      sseRetry = Math.min(sseRetry + 1, 6);
      setTimeout(connectSSE, Math.min(3000 * sseRetry, 30000));
    };
  }
  connectSSE();

  // Poll only while SSE is disconnected. A successful fetch never changes this
  // connection flag, so fallback cannot be disabled accidentally by UI state.
  var fallbackSeconds = Number(window.MAP_POLL_SECONDS);
  if (!isFinite(fallbackSeconds) || fallbackSeconds < 30) fallbackSeconds = 60;
  setInterval(function () {
    if (!sseConnected && !fetchUpdating) loadMap(false);
  }, fallbackSeconds * 1000);
})();
