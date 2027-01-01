(function () {
  var cfg = window.DEDICATED_MAP || {}, el = document.getElementById('dedicatedMap');
  if (!el) return;
  var map = L.map(el, { center: [-0.45,117], zoom: 10, minZoom: 9, scrollWheelZoom: true });
  L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, attribution: '&copy; OpenStreetMap' }).addTo(map);
  function esc(v) { var d=document.createElement('div'); d.textContent=v||''; return d.innerHTML; }
  var qs = new URLSearchParams(); if (cfg.region) qs.set('region',cfg.region); if (cfg.category_id) qs.set('category',cfg.category_id); if (cfg.facility_type) qs.set('facility_type',cfg.facility_type); qs.set('event_window',cfg.event_window||'1y'); qs.set('show_completed','1');
  fetch((window.KCD_BASE||'')+'/api/map?'+qs.toString()).then(function(r){if(!r.ok)throw Error();return r.json();}).then(function(data){var bounds=[]; (data.reports||[]).concat(data.facilities||[]).forEach(function(x){var lat=Number(x.latitude),lng=Number(x.longitude);if(!isFinite(lat)||!isFinite(lng))return;var title=x.title||x.name||'Lokasi';var marker=L.circleMarker([lat,lng],{radius:7,color:cfg.color||'#06525c',fillColor:cfg.color||'#06525c',fillOpacity:.85,weight:2});marker.bindPopup('<strong>'+esc(title)+'</strong><br><span>'+esc(x.region||'')+'</span>');marker.addTo(map);bounds.push([lat,lng]);});if(bounds.length)map.fitBounds(bounds,{padding:[30,30],maxZoom:13});var c=document.getElementById('dedicatedCount');if(c)c.textContent=(data.reports||[]).length+' laporan · '+(data.facilities||[]).length+' fasilitas';}).catch(function(){var c=document.getElementById('dedicatedCount');if(c)c.textContent='Data peta tidak dapat dimuat.';});
})();
