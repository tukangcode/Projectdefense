// Minimal Leaflet/DOM stub harness to regression-test polygon-draw.js logic.
// Run: node tests/polygon-draw.test.js   (no dependencies)
const fs = require('fs');
const path = require('path');

function makeEl(extra) {
  const el = Object.assign({
    value: '', textContent: '', className: '', disabled: false,
    dataset: {}, _h: {},
    addEventListener(t, f) { (this._h[t] = this._h[t] || []).push(f); },
    fire(t, ev) { (this._h[t] || []).forEach(f => f(ev || { preventDefault() {} })); },
    querySelector(sel) { return this._children && this._children[sel] ? this._children[sel] : makeEl(); },
    classList: { add() {}, remove() {} }
  }, extra || {});
  return el;
}

const els = {};
function reg(sel, extra) { els[sel] = makeEl(extra); return els[sel]; }

const mapHandlers = {};
const drawn = { polygons: [], markers: [], polylines: [] };

const L = {
  map() {
    return {
      setView() { return this; },
      on(t, f) { (mapHandlers[t] = mapHandlers[t] || []).push(f); },
      removeLayer() {}, addTo() {},
      latLngToContainerPoint(ll) { return { x: ll.lng * 1000, y: ll.lat * 1000 }; },
      latLngToContainerPoint() { return { x: 0, y: 0 }; },
      fitBounds() {}, getBounds() { return { pad() { return {}; } }; }
    };
  },
  tileLayer() { return { addTo() {} }; },
  layerGroup() { return { addTo() { return this; } }; },
  divIcon() { return {}; },
  marker(ll) {
    const m = { ll, _h: {}, on(t, f) { (this._h[t] = this._h[t] || []).push(f); }, addTo() { drawn.markers.push(this); return this; } };
    return m;
  },
  polygon(ll) {
    const p = { ll, addTo() { drawn.polygons.push(this); return this; }, getBounds() { return { pad() { return {}; } }; } };
    return p;
  },
  polyline(ll) { return { ll, addTo() { drawn.polylines.push(this); return this; } }; },
  geoJSON() { return { bindTooltip() { return this; }, addTo() { return this; } }; },
  latLng(lat, lng) { return { lat, lng }; },
  DomEvent: { stopPropagation() {} }
};

global.window = global;
global.document = { querySelector(sel) { return els[sel] || null; } };
global.L = L;
global.alert = () => {};
global.fetch = () => Promise.resolve({ json: () => Promise.resolve({ zones: [] }) });

// element registry
reg('#zoneColor', { value: '#dc3545' });
reg('#geojsonField');
reg('#geojsonVisible');
reg('#drawHint');
reg('#btnClosePoly');
reg('#btnHole');
reg('#btnUndo');
reg('#btnClear');
reg('#btnSat');
const nameInput = reg('input[name=name]', { value: 'Zona Uji' });
const form = reg('#zoneForm');
form._children = { 'input[name=name]': nameInput, 'input[name=id]': makeEl({ value: '0' }) };

// load component
eval(fs.readFileSync(path.join(__dirname, '..', 'web', 'static', 'js', 'polygon-draw.js'), 'utf8'));

const drawer = KCDPolygonDraw.create({
  mapId: 'zoneDrawMap',
  colorEl: '#zoneColor',
  color: () => els['#zoneColor'].value,
  geoField: '#geojsonField',
  geoVisible: '#geojsonVisible',
  hint: '#drawHint',
  form: form,
  buttons: { close: '#btnClosePoly', hole: '#btnHole', undo: '#btnUndo', clear: '#btnClear', sat: '#btnSat' },
  props: () => ({ name: nameInput.value })
});

let fails = 0;
function check(label, cond, extra) {
  if (cond) console.log('PASS  ' + label);
  else { console.log('FAIL  ' + label + (extra ? ' -> ' + extra : '')); fails++; }
}

const click = (lat, lng) => mapHandlers.click.forEach(f => f({ latlng: { lat, lng } }));

// 1. empty start
check('starts not ready', drawer.isReady() === false);
check('hidden field empty', els['#geojsonField'].value === '');

// 2. two points -> still not ready
click(-0.4, 117.0); click(-0.5, 117.1);
check('2 points not ready', drawer.isReady() === false);

// 3. third point then close
click(-0.6, 117.0);
els['#btnClosePoly'].fire('click');
check('3 points + close = ready', drawer.isReady() === true);
const gj = drawer.getGeoJSON();
check('geojson is Feature/Polygon', gj && gj.type === 'Feature' && gj.geometry.type === 'Polygon');
check('outer ring auto-closed to 4 coords', gj.geometry.coordinates[0].length === 4, JSON.stringify(gj.geometry.coordinates[0]));
check('properties.name from form', gj.properties.name === 'Zona Uji');
check('hidden field synced', JSON.parse(els['#geojsonField'].value).geometry.coordinates[0].length === 4);

// 4. add hole
els['#btnHole'].fire('click');
click(-0.45, 117.02); click(-0.46, 117.03); click(-0.44, 117.03);
els['#btnClosePoly'].fire('click');
const gj2 = drawer.getGeoJSON();
check('hole added as 2nd ring', gj2.geometry.coordinates.length === 2, 'rings=' + gj2.geometry.coordinates.length);
check('hole ring closed', gj2.geometry.coordinates[1].length === 4);

// 5. undo on a closed ring reopens it (original behaviour)
els['#btnUndo'].fire('click');
check('undo reopens hole (dropped from export)', drawer.getGeoJSON().geometry.coordinates.length === 1,
  'rings=' + drawer.getGeoJSON().geometry.coordinates.length);
check('undo popped one point', drawer.rings()[1].pts.length === 2 && drawer.rings()[1].closed === false);
els['#btnUndo'].fire('click'); // pop remaining points
els['#btnUndo'].fire('click');
els['#btnUndo'].fire('click'); // now remove the empty hole ring
check('undo on empty hole removes it', drawer.rings().length === 1, 'rings=' + drawer.rings().length);

// 6. clear
els['#btnClear'].fire('click');
check('clear empties field', els['#geojsonField'].value === '');
check('clear not ready', drawer.isReady() === false);

// 7. load from geojson round-trip
drawer.loadFromGeoJSON({
  type: 'Feature', properties: {},
  geometry: { type: 'Polygon', coordinates: [[[117.0, -0.4], [117.1, -0.4], [117.1, -0.5], [117.0, -0.4]]] }
});
const gj3 = drawer.getGeoJSON();
check('loadFromGeoJSON restores ring', drawer.isReady() && gj3.geometry.coordinates[0].length === 4);
check('no duplicate closing coord on re-export', gj3.geometry.coordinates[0].length === 4, JSON.stringify(gj3.geometry.coordinates[0]));

// 8. form submit validation
let prevented = false;
form.fire('submit', { preventDefault() { prevented = true; } });
check('valid form does not block submit', prevented === false);

els['#btnClear'].fire('click');
prevented = false;
form.fire('submit', { preventDefault() { prevented = true; } });
check('empty drawing blocks submit', prevented === true);

// 9. string geojson accepted
drawer.loadFromGeoJSON(JSON.stringify({ type: 'Polygon', coordinates: [[[117.0, -0.4], [117.1, -0.4], [117.1, -0.5], [117.0, -0.4]]] }));
check('string GeoJSON accepted', drawer.isReady() === true);

// 10. requireGeometry:false (wilayah may be saved before its boundary is drawn)
reg('#geoField2');
reg('#geoVisible2');
const form2 = reg('#form2');
const drawer2 = KCDPolygonDraw.create({
  mapId: 'regionDrawMap',
  geoField: '#geoField2',
  geoVisible: '#geoVisible2',
  form: form2,
  allowHoles: false,
  requireGeometry: false,
  buttons: { hole: '#btnHole' }
});
let prevented2 = false;
form2.fire('submit', { preventDefault() { prevented2 = true; } });
check('requireGeometry:false allows empty save', prevented2 === false);
check('empty wilayah exports null', drawer2.getGeoJSON() === null);

// still blocks a half-finished hole
const click2 = (lat, lng) => mapHandlers.click.slice(-1).forEach(f => f({ latlng: { lat, lng } }));
drawer2.loadFromGeoJSON({ type: 'Polygon', coordinates: [[[117.0, -0.4], [117.1, -0.4], [117.1, -0.5], [117.0, -0.4]]] });
check('wilayah polygon loads', drawer2.isReady() === true);
check('allowHoles:false leaves no hole button enabled', els['#btnHole'].disabled === true);

// 11. optional geometry still rejects an unfinished outer ring.
drawer2.clear();
click2(-0.4, 117.0); click2(-0.5, 117.1);
prevented2 = false;
form2.fire('submit', { preventDefault() { prevented2 = true; } });
check('requireGeometry:false blocks unfinished outer ring', prevented2 === true);

// 12. malformed raw input must not replace the last valid drawing/value.
const validBeforeBadImport = els['#geojsonField'].value;
els['#geojsonVisible'].value = JSON.stringify({
  type: 'Polygon',
  coordinates: [[['not-a-number', -0.4], [117.1, -0.4], [117.1, -0.5], ['not-a-number', -0.4]]]
});
els['#geojsonVisible'].fire('change');
check('invalid raw GeoJSON preserves previous hidden value', els['#geojsonField'].value === validBeforeBadImport);
check('invalid raw GeoJSON is rejected explicitly', drawer.loadFromGeoJSON({ type: 'Polygon', coordinates: [[['bad', 1], [2, 2], [3, 3]]] }) === false);

console.log(fails === 0 ? '\nALL PASS' : '\n' + fails + ' FAILURE(S)');
process.exit(fails === 0 ? 0 : 1);
