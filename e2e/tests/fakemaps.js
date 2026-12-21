// A stand-in for the Google Maps script, for the big screen's tests. The
// e2e referee has no Maps key, so without this the big screen shows its notice in place of the map.
//
// It places things as Google does: Web Mercator, and fitBounds picks the largest whole zoom at which
// the bounds fit inside the padding, centred. Each marker is a div: a circle icon a round dot, a path
// icon (the horn's vehicle) that SVG path, each sized by the icon's scale. data-shape is "circle" or
// the path, data-scale the scale. A marker's label is a span centred on the icon's labelOrigin, in
// the label's font, size, weight and class, at the marker's zIndex; setLabel(null) removes it. setVisible
// hides a marker. A Polyline is an SVG line over the map, its points in data-path; panTo and setZoom
// move the view and redraw every marker and line (the phone's "Follow my taxi"). What it cannot show is Google's
// own drawing: its tiles, its fonts' exact metrics, and how it stacks labels.
const FAKE_MAPS = `(() => {
  const wx = lng => (lng + 180) / 360;
  const wy = lat => { const s = Math.sin(lat * Math.PI / 180); return 0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI); };
  class LatLngBounds { constructor() { this.pts = []; } extend(p) { this.pts.push(p); } }
  class Map {
    constructor(el, o) {
      this.el = el; this.zoom = o.zoom || 13; this.center = o.center || { lat: 0, lng: 0 };
      el.style.background = o.backgroundColor || '#111'; el.style.overflow = 'hidden';
      this.things = [];
    }
    redraw() { this.things.forEach(t => t.paint()); }
    panTo(p) { this.center = p; this.cx = this.cy = undefined; this.redraw(); }
    setZoom(z) { this.zoom = z; this.redraw(); }
    getZoom() { return this.zoom; }
    fitBounds(b, pad = 0) {
      const lat = b.pts.map(q => q.lat), lng = b.pts.map(q => q.lng);
      const x0 = wx(Math.min(...lng)), x1 = wx(Math.max(...lng)), y0 = wy(Math.max(...lat)), y1 = wy(Math.min(...lat));
      const w = this.el.clientWidth - 2 * pad, h = this.el.clientHeight - 2 * pad;
      this.zoom = Math.min(21, Math.floor(Math.log2(Math.min(w / Math.max((x1 - x0) * 256, 1e-9), h / Math.max((y1 - y0) * 256, 1e-9)))));
      this.cx = (x0 + x1) / 2; this.cy = (y0 + y1) / 2;
    }
    where(p) {
      const k = 256 * Math.pow(2, this.zoom);
      const cx = this.cx !== undefined ? this.cx : wx(this.center.lng), cy = this.cy !== undefined ? this.cy : wy(this.center.lat);
      return [(wx(p.lng) - cx) * k + this.el.clientWidth / 2, (wy(p.lat) - cy) * k + this.el.clientHeight / 2];
    }
  }
  class Marker {
    constructor(o) {
      this.map = o.map; this.pos = o.position; this.icon = null; this.z = o.zIndex || 0; this.label = null;
      this.dot = document.createElement('div');
      this.dot.className = 'fake-marker'; this.dot.dataset.title = o.title || '';
      this.dot.style.cssText = 'position:absolute;border-radius:50%;transform:translate(-50%,-50%);border-style:solid';
      o.map.el.appendChild(this.dot); o.map.things.push(this);
      if (o.visible === false) this.dot.style.display = 'none';
      this.paint();
    }
    setVisible(v) { this.dot.style.display = v ? '' : 'none'; if (this.span) this.span.style.display = v ? '' : 'none'; }
    setIcon(i) { this.icon = i; this.paint(); }
    setLabel(l) { this.label = l; this.paint(); }
    setPosition(p) { this.pos = p; this.paint(); }
    setZIndex(z) { this.z = z; this.paint(); }
    setMap(m) { if (!m) { this.dot.remove(); if (this.span) this.span.remove(); } }
    paint() {
      const [x, y] = this.map.where(this.pos), i = this.icon || { scale: 5, fillColor: '#888', fillOpacity: 1, strokeColor: '#888', strokeWeight: 1 };
      const s = this.dot.style;
      s.left = x + 'px'; s.top = y + 'px'; s.zIndex = this.z;
      this.dot.dataset.scale = i.scale;
      if (this.label) {
        if (!this.span) { this.span = document.createElement('span'); this.map.el.appendChild(this.span); }
        const l = this.label, o = i.labelOrigin || { x: 0, y: 0 }, t = this.span.style;
        this.span.className = 'fake-label ' + (l.className || '');
        this.span.textContent = l.text;
        t.cssText = 'position:absolute;white-space:nowrap;transform:translate(-50%,-50%);font-family:var(--font-body)';
        t.left = (x + o.x * i.scale) + 'px'; t.top = (y + o.y * i.scale) + 'px'; t.zIndex = this.z;
        t.color = l.color || '#fff'; t.fontSize = l.fontSize || '14px'; t.fontWeight = l.fontWeight || '400';
      } else if (this.span) { this.span.remove(); this.span = null; } // setLabel(null) takes the label away
      if (typeof i.path === 'string') {
        const d = 24 * i.scale;
        this.dot.dataset.shape = i.path;
        s.width = s.height = d + 'px'; s.background = 'none'; s.borderWidth = '0'; s.borderRadius = '0'; s.opacity = 1;
        this.dot.innerHTML = '<svg viewBox="0 0 24 24" width="' + d + '" height="' + d + '"><path d="' + i.path + '" fill="' + i.fillColor +
          '" stroke="' + i.strokeColor + '" stroke-width="' + (i.strokeWeight / i.scale) + '" stroke-linejoin="round"/></svg>';
        return;
      }
      const d = 2 * i.scale;
      this.dot.dataset.shape = 'circle'; this.dot.innerHTML = '';
      s.width = s.height = d + 'px'; s.borderRadius = '50%';
      s.background = i.fillColor || 'none'; s.opacity = i.fillOpacity === 0 && i.strokeOpacity === 0 ? 0 : Math.max(i.fillOpacity, 0.35);
      s.borderColor = i.strokeColor || 'transparent'; s.borderWidth = (i.strokeWeight || 0) + 'px';
    }
  }
  class Polyline {
    constructor(o) {
      this.map = o.map; this.o = o; this.path = [];
      this.svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
      this.svg.setAttribute('class', 'fake-line');
      this.svg.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;pointer-events:none;z-index:' + (o.zIndex || 0);
      o.map.el.appendChild(this.svg); o.map.things.push(this);
    }
    setPath(p) { this.path = p; this.paint(); }
    paint() {
      const pts = this.path.map(q => this.map.where(q).map(n => n.toFixed(1)).join(',')).join(' ');
      this.svg.dataset.path = JSON.stringify(this.path);
      this.svg.innerHTML = this.path.length < 2 ? '' : '<polyline points="' + pts + '" fill="none" stroke="' + this.o.strokeColor +
        '" stroke-opacity="' + this.o.strokeOpacity + '" stroke-width="' + this.o.strokeWeight + '" stroke-linecap="round" stroke-linejoin="round"/>';
    }
  }
  class TrafficLayer { setMap() {} getMap() { return null; } }
  const event = { addListener() {}, addListenerOnce() {} }; // the phone view listens for its tiles; the stand-in has none
  window.google = { maps: { Map, Marker, Polyline, LatLngBounds, TrafficLayer, event, SymbolPath: { CIRCLE: 0 }, Point: class { constructor(x, y) { this.x = x; this.y = y; } } } };
  window.__mapsReady();
})();`;

// The big screen with the stand-in map: /config gives a key, and the Maps script is FAKE_MAPS.
async function fakeMap(page) {
  await page.route('**/config', r => r.fulfill({ json: { mapsKey: 'stand-in' } }));
  await page.route('https://maps.googleapis.com/**', r => r.fulfill({ contentType: 'text/javascript', body: FAKE_MAPS }));
}

module.exports = { FAKE_MAPS, fakeMap };
