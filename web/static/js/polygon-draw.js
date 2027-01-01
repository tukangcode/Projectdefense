/*!
 * KCD Polygon Draw — shared click-dot polygon editor.
 *
 * Used by: /admin/zones, /admin/regions, /admin/special-areas
 * No build step, no dependencies beyond Leaflet. Exposes window.KCDPolygonDraw.
 *
 *   var drawer = KCDPolygonDraw.create({
 *     map: leafletMap,                    // or mapId: 'zoneDrawMap'
 *     geoField: '#geojsonField',          // hidden textarea (form value)
 *     geoVisible: '#geojsonVisible',      // optional raw-GeoJSON textarea
 *     hint: '#drawHint',                  // optional status text
 *     buttons: { close: '#btnClosePoly', hole: '#btnHole', undo: '#btnUndo',
 *                clear: '#btnClear', sat: '#btnSat' },
 *     form: '#zoneForm',                  // optional submit validation
 *     color: '#dc3545',                   // string or function() -> string
 *     allowHoles: true,
 *     props: function () { return { name: 'x' }; },
 *     context: { url: '/api/map?event_window=1y&show_completed=1',
 *                key: 'zones', excludeId: 3, color: '#999' }
 *   });
 *
 *   drawer.loadFromGeoJSON(gj)  // seed from saved geometry
 *   drawer.getGeoJSON()         // current value (null if incomplete)
 *   drawer.fitToContent()
 *   drawer.clear()
 *   drawer.isReady()
 */
(function (global) {
  'use strict';

  var CLOSE_PX = 18;

  function $(ref) {
    if (!ref) return null;
    return typeof ref === 'string' ? document.querySelector(ref) : ref;
  }

  function create(opts) {
    opts = opts || {};

    var colorSrc = opts.color;
    var colorFn = typeof colorSrc === 'function' ? colorSrc : function () { return colorSrc || '#dc3545'; };

    var map = opts.map || L.map(opts.mapId || 'zoneDrawMap').setView(
      opts.center || [-0.45, 117.0], opts.zoom || 11
    );

    var geoField = $(opts.geoField);
    var geoVisible = $(opts.geoVisible);
    var hintEl = $(opts.hint);
    var errorEl = $(opts.error);
    var formEl = $(opts.form);
    var allowHoles = opts.allowHoles !== false;
    var requireGeometry = opts.requireGeometry !== false;
    var minPoints = opts.minPoints || 3;
    var labels = opts.labels || {};

    var L10N = {
      first: labels.first || 'Klik peta untuk titik pertama perimeter luar…',
      tooFew: labels.tooFew || 'Titik luar: {n} — min {min}, lalu tutup.',
      canClose: labels.canClose || 'Titik luar: {n} — klik titik hijau / Tutup ring.',
      drawingHole: labels.drawingHole || 'Menggambar lubang #{i} ({n} titik). Tutup untuk memotong enclave.',
      ready: labels.ready || 'Siap simpan. Lubang: {holes}.',
      closedRing: labels.closedRing || 'Ring ini sudah tertutup. Pakai “Tambah lubang” atau drag titik.',
      invalidGeo: labels.invalidGeo || 'GeoJSON tidak valid',
      needOuter: labels.needOuter || 'Gambar perimeter luar dulu (min {min} titik + tutup).',
      finishOuter: labels.finishOuter || 'Selesaikan perimeter luar atau Undo sebelum menyimpan.',
      finishHole: labels.finishHole || 'Selesaikan atau Undo lubang yang sedang digambar.'
    };

    function msg(tpl, vars) {
      return String(tpl).replace(/\{(\w+)\}/g, function (m, k) {
        return vars && vars[k] !== undefined ? vars[k] : m;
      });
    }

    function clearError() {
      if (!errorEl) return;
      errorEl.textContent = '';
      errorEl.hidden = true;
    }

    function showError(text) {
      if (!errorEl) { alert(text); return; }
      errorEl.textContent = text;
      errorEl.hidden = false;
      if (typeof errorEl.focus === 'function') errorEl.focus();
    }

    // --- tile layers -------------------------------------------------------
    var osm = L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>' }).addTo(map);
    var sat = L.tileLayer('https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}', {
      attribution: 'Esri', maxZoom: 19
    });
    var usingSat = false;
    var contextLayer = L.layerGroup().addTo(map);

    // --- state -------------------------------------------------------------
    // rings[0] = outer perimeter, rings[1..] = holes.
    // Each ring = { pts: [{lat,lng}], closed: bool }
    var rings = [{ pts: [], closed: false }];
    var active = 0;
    var markers = [];
    var polyLine = null;
    var polyFill = null;

    var btn = {
      close: $(opts.buttons && opts.buttons.close),
      hole: $(opts.buttons && opts.buttons.hole),
      undo: $(opts.buttons && opts.buttons.undo),
      clear: $(opts.buttons && opts.buttons.clear),
      sat: $(opts.buttons && opts.buttons.sat)
    };

    function cur() { return rings[active]; }
    function hasOuter() { return rings[0].closed && rings[0].pts.length >= minPoints; }

    // --- serialisation -----------------------------------------------------
    function ringToLngLat(ring) {
      var out = ring.pts.map(function (p) { return [p.lng, p.lat]; });
      if (out.length && (out[0][0] !== out[out.length - 1][0] || out[0][1] !== out[out.length - 1][1])) {
        out.push([out[0][0], out[0][1]]);
      }
      return out;
    }

    function allClosedLatLngs() {
      if (!hasOuter()) return null;
      var arr = [rings[0].pts.map(function (p) { return [p.lat, p.lng]; })];
      for (var i = 1; i < rings.length; i++) {
        if (rings[i].closed && rings[i].pts.length >= minPoints) {
          arr.push(rings[i].pts.map(function (p) { return [p.lat, p.lng]; }));
        }
      }
      return arr;
    }

    function buildGeoJSON() {
      if (!hasOuter()) return null;
      var coords = [ringToLngLat(rings[0])];
      for (var i = 1; i < rings.length; i++) {
        if (rings[i].closed && rings[i].pts.length >= minPoints) coords.push(ringToLngLat(rings[i]));
      }
      return {
        type: 'Feature',
        properties: (typeof opts.props === 'function' ? opts.props() : {}) || {},
        geometry: { type: 'Polygon', coordinates: coords }
      };
    }

    function syncGeo() {
      if (!geoField) return;
      var gj = buildGeoJSON();
      var seeded = geoField.dataset.seeded === '1';
      if (!gj) {
        if (seeded && rings[0].pts.length === 0) return; // keep server value until user clears
        geoField.value = '';
        if (geoVisible) geoVisible.value = '';
        return;
      }
      var json = JSON.stringify(gj);
      geoField.value = json;
      if (geoVisible) geoVisible.value = JSON.stringify(gj, null, 2);
      geoField.dataset.seeded = '0';
      if (typeof opts.onChange === 'function') opts.onChange(gj);
    }

    // --- rendering ---------------------------------------------------------
    function clearDrawLayers() {
      markers.forEach(function (m) { map.removeLayer(m); });
      markers = [];
      if (polyLine) { map.removeLayer(polyLine); polyLine = null; }
      if (polyFill) { map.removeLayer(polyFill); polyFill = null; }
    }

    function drawFill() {
      var ll = allClosedLatLngs();
      if (!ll) return;
      polyFill = L.polygon(ll, {
        color: colorFn(), weight: 2, fillColor: colorFn(), fillOpacity: 0.22
      }).addTo(map);
    }

    function redraw() {
      clearDrawLayers();

      var outerLL = allClosedLatLngs();
      if (outerLL) {
        polyFill = L.polygon(outerLL, {
          color: colorFn(), weight: 2, fillColor: colorFn(), fillOpacity: 0.22
        }).addTo(map);
      }

      // dashed draft for the ring being drawn
      var r = cur();
      if (r.pts.length >= 2 && !r.closed) {
        polyLine = L.polyline(r.pts.map(function (p) { return [p.lat, p.lng]; }), {
          color: active === 0 ? colorFn() : '#0d6efd',
          weight: 3, dashArray: '6 6'
        }).addTo(map);
      }

      rings.forEach(function (ring, ri) {
        ring.pts.forEach(function (p, i) {
          var isFirst = i === 0;
          var isHole = ri > 0;
          var cls = 'kcd-vertex' + (isFirst ? ' first' : '') + (isHole ? ' hole' : '');
          var vcolor = isHole ? '#0d6efd' : colorFn();
          var icon = L.divIcon({
            className: '',
            html: '<div class="' + cls + '" style="--vcolor:' + vcolor + '"></div>',
            iconSize: [44, 44], iconAnchor: [22, 22]
          });
          var m = L.marker([p.lat, p.lng], {
            icon: icon, draggable: true, zIndexOffset: 1000 + ri,
            title: 'Titik ' + (i + 1) + (isHole ? ' lubang ' + ri : ' perimeter'),
            alt: 'Titik ' + (i + 1) + (isHole ? ' lubang ' + ri : ' perimeter')
          }).addTo(map);

          m.on('drag', function (e) {
            var ll = e.target.getLatLng();
            rings[ri].pts[i] = { lat: ll.lat, lng: ll.lng };
            if (polyFill) { map.removeLayer(polyFill); polyFill = null; }
            drawFill();
            syncGeo();
          });
          m.on('dragend', function () { redraw(); });

          if (ri === active && isFirst && !ring.closed && ring.pts.length >= minPoints) {
            m.on('click', function (e) {
              L.DomEvent.stopPropagation(e);
              closeRing();
            });
          }
          markers.push(m);
        });
      });

      syncGeo();
      updateUI();
    }

    function updateUI() {
      var r = cur();

      if (btn.undo) btn.undo.disabled = r.pts.length === 0 && active === 0 && rings.length === 1;
      if (btn.close) btn.close.disabled = r.pts.length < minPoints || r.closed;
      if (btn.hole) btn.hole.disabled = !allowHoles || !(hasOuter() && (active === 0 || r.closed));

      if (!hintEl) return;
      if (!rings[0].closed) {
        if (r.pts.length === 0) {
          hintEl.textContent = L10N.first;
          hintEl.className = 'kcd-hint text-muted';
        } else if (r.pts.length < minPoints) {
          hintEl.textContent = msg(L10N.tooFew, { n: r.pts.length, min: minPoints });
          hintEl.className = 'kcd-hint text-muted';
        } else {
          hintEl.textContent = msg(L10N.canClose, { n: r.pts.length });
          hintEl.className = 'kcd-hint text-primary';
        }
      } else if (active > 0 && !r.closed) {
        hintEl.textContent = msg(L10N.drawingHole, { i: active, n: r.pts.length });
        hintEl.className = 'kcd-hint text-info';
      } else {
        var holes = rings.filter(function (x, i) { return i > 0 && x.closed; }).length;
        hintEl.textContent = msg(L10N.ready, { holes: holes });
        hintEl.className = 'kcd-hint text-success';
      }
    }

    // --- interaction -------------------------------------------------------
    function closeRing() {
      var r = cur();
      if (r.pts.length < minPoints) return;
      r.closed = true;
      redraw();
    }

    function nearFirst(latlng) {
      var r = cur();
      if (r.pts.length < minPoints || r.closed) return false;
      var a = map.latLngToContainerPoint(L.latLng(r.pts[0].lat, r.pts[0].lng));
      var b = map.latLngToContainerPoint(latlng);
      var dx = a.x - b.x, dy = a.y - b.y;
      return (dx * dx + dy * dy) <= (CLOSE_PX * CLOSE_PX);
    }

    map.on('click', function (e) {
      var r = cur();
      if (r.closed) {
        if (hintEl) { hintEl.textContent = L10N.closedRing; hintEl.className = 'kcd-hint text-warning'; }
        return;
      }
      if (nearFirst(e.latlng)) { closeRing(); return; }
      r.pts.push({ lat: e.latlng.lat, lng: e.latlng.lng });
      redraw();
    });

    if (btn.close) btn.close.addEventListener('click', closeRing);

    if (btn.hole) btn.hole.addEventListener('click', function () {
      if (!allowHoles || !hasOuter()) return;
      if (active > 0 && !cur().closed) return; // finish or undo the current hole first
      rings.push({ pts: [], closed: false });
      active = rings.length - 1;
      redraw();
    });

    if (btn.undo) btn.undo.addEventListener('click', function () {
      var r = cur();
      if (r.pts.length) {
        if (r.closed) r.closed = false;
        r.pts.pop();
        redraw();
        return;
      }
      if (active > 0) {
        rings.pop();
        active = rings.length - 1;
        redraw();
      }
    });

    if (btn.clear) btn.clear.addEventListener('click', function () {
      rings = [{ pts: [], closed: false }];
      active = 0;
      if (geoField) geoField.dataset.seeded = '0';
      redraw();
    });

    if (btn.sat) btn.sat.addEventListener('click', function () {
      if (usingSat) {
        map.removeLayer(sat); osm.addTo(map);
        usingSat = false; btn.sat.classList.remove('active');
      } else {
        map.removeLayer(osm); sat.addTo(map);
        usingSat = true; btn.sat.classList.add('active');
      }
      btn.sat.setAttribute('aria-pressed', usingSat ? 'true' : 'false');
    });

    if (typeof colorSrc === 'function' && opts.colorEl) {
      var colorEl = $(opts.colorEl);
      if (colorEl) colorEl.addEventListener('input', redraw);
    }

    // --- import / export ---------------------------------------------------
    function dropCloseDup(coords) {
      var pts = coords.map(function (c) { return { lat: c[1], lng: c[0] }; });
      if (pts.length >= 2) {
        var a = pts[0], b = pts[pts.length - 1];
        if (a.lat === b.lat && a.lng === b.lng) pts.pop();
      }
      return pts;
    }

    function loadFromGeoJSON(gj) {
      if (!gj) return false;
      if (typeof gj === 'string') {
        try { gj = JSON.parse(gj); } catch (e) { return false; }
      }
      var geom = gj;
      if (gj.type === 'Feature' && gj.geometry) geom = gj.geometry;
      if (gj.type === 'FeatureCollection' && gj.features && gj.features.length === 1) {
        return loadFromGeoJSON(gj.features[0]);
      }
      if (!geom || geom.type !== 'Polygon' || !Array.isArray(geom.coordinates) || !geom.coordinates.length) return false;

      // Validate the complete candidate before touching the current drawing or
      // hidden form value. A failed raw import must leave both untouched.
      var candidate = [];
      for (var ri = 0; ri < geom.coordinates.length; ri++) {
        var coords = geom.coordinates[ri];
        if (!Array.isArray(coords)) return false;
        for (var ci = 0; ci < coords.length; ci++) {
          var pos = coords[ci];
          if (!Array.isArray(pos) || pos.length < 2 || typeof pos[0] !== 'number' || typeof pos[1] !== 'number' ||
              !isFinite(pos[0]) || !isFinite(pos[1]) || pos[0] < -180 || pos[0] > 180 || pos[1] < -90 || pos[1] > 90) return false;
        }
        var pts = dropCloseDup(coords);
        if (pts.length < minPoints) return false;
        candidate.push({ pts: pts, closed: true });
      }
      if (!candidate.length) return false;

      rings = candidate;
      active = 0;
      clearError();
      redraw();
      fitToContent();
      return true;
    }

    function fitToContent() {
      if (polyFill) map.fitBounds(polyFill.getBounds().pad(0.2));
    }

    function clear() {
      rings = [{ pts: [], closed: false }];
      active = 0;
      if (geoField) geoField.dataset.seeded = '0';
      redraw();
    }

    // --- raw GeoJSON textarea ---------------------------------------------
    if (geoVisible) {
      geoVisible.addEventListener('change', function () {
        try {
          var gj = JSON.parse(geoVisible.value);
          if (!loadFromGeoJSON(gj)) {
            showError(L10N.invalidGeo);
            return;
          }
          // loadFromGeoJSON redraws and syncs the canonical Feature/Polygon;
          // never copy unvalidated raw input into the submitted hidden field.
        } catch (err) { showError(L10N.invalidGeo); }
      });
    }

    // --- form validation ---------------------------------------------------
    if (formEl) {
      formEl.addEventListener('submit', function (e) {
        syncGeo();
        if (!requireGeometry) {
          // Geometry is optional for wilayah, but a nonempty unfinished outer
          // ring is still an editing state that must not be silently erased.
          if (active === 0 && !cur().closed && cur().pts.length) {
            e.preventDefault();
            showError(L10N.finishOuter);
            return false;
          }
          if (active > 0 && !cur().closed && cur().pts.length) {
            e.preventDefault();
            showError(L10N.finishHole);
            return false;
          }
          clearError();
          return true;
        }
        if (!geoField || !geoField.value || !hasOuter()) {
          e.preventDefault();
          showError(msg(L10N.needOuter, { min: minPoints }));
          return false;
        }
        if (active > 0 && !cur().closed && cur().pts.length) {
          e.preventDefault();
          showError(L10N.finishHole);
          return false;
        }
        clearError();
      });
    }

    // --- context polygons (other zones visible for overlap) ----------------
    if (opts.context && opts.context.url) {
      var ctx = opts.context;
      fetch(ctx.url)
        .then(function (r) { return r.json(); })
        .then(function (data) {
          (data[ctx.key || 'zones'] || []).forEach(function (z) {
            if (ctx.excludeId && z.id === ctx.excludeId) return;
            if (typeof ctx.filter === 'function' && !ctx.filter(z)) return;
            try {
              var gj = typeof z.geojson === 'string' ? JSON.parse(z.geojson) : z.geojson;
              L.geoJSON(gj, {
                style: {
                  color: z.color || ctx.color || '#999', weight: 1,
                  dashArray: '4 4', fillOpacity: 0.06, className: 'kcd-context'
                }
              }).bindTooltip(z.name, { sticky: true }).addTo(contextLayer);
            } catch (e) { /* skip malformed */ }
          });
        }).catch(function () {
          if (hintEl) {
            hintEl.textContent = 'Konteks area lain gagal dimuat. Gambar tetap bisa digunakan.';
            hintEl.className = 'kcd-hint text-warning';
          }
        });
    }

    // --- seed from server value -------------------------------------------
    if (geoField) {
      var initial = (geoField.value || '').trim();
      if (initial) {
        geoField.dataset.seeded = '1';
        if (geoVisible) {
          try { geoVisible.value = JSON.stringify(JSON.parse(initial), null, 2); } catch (e) {}
        }
        loadFromGeoJSON(initial);
      } else {
        updateUI();
      }
    } else {
      updateUI();
    }

    return {
      map: map,
      loadFromGeoJSON: loadFromGeoJSON,
      getGeoJSON: buildGeoJSON,
      fitToContent: fitToContent,
      clear: clear,
      redraw: redraw,
      isReady: hasOuter,
      rings: function () { return rings; }
    };
  }

  global.KCDPolygonDraw = { create: create };
})(window);
