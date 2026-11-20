export type Box = { x: number; y: number; width: number; height: number };
export type BandGeometry = {
  // each band's box in the frame's own box (a scroll of the page moves no band), keyed by its data-frame-band name
  bands: Record<string, Box>;
  // elements wider than their band, or reaching past its sides, outside a scrolling container inside it; the strip
  // scrolls sideways, so its content is not checked
  wide: string[];
  // how far the document scrolls sideways
  overflowX: number;
};

// The four bands' boxes and what escapes them, read from the page as laid out. Self-contained, so a browser test can
// pass it to the page as it is.
export function measureBands(root: ParentNode = document): BandGeometry {
  const bands: Record<string, Box> = {};
  const wide: string[] = [];
  const name = (el: Element) =>
    `${el.tagName.toLowerCase()}${el.id ? `#${el.id}` : ''}${[...el.attributes]
      .filter((a) => a.name.startsWith('data-'))
      .slice(0, 2)
      .map((a) => `[${a.name}]`)
      .join('')}${typeof el.className === 'string' && el.className ? `.${el.className.trim().split(/\s+/).slice(0, 2).join('.')}` : ''}`;
  // a panel's own scrolling container clips what reaches past it, so its box is the one checked; the frame's own scroll
  // areas (a band, the fight's axis area and inspector) must not scroll sideways, so they clip nothing here
  const clipped = (el: Element, band: Element) => {
    for (let p = el.parentElement; p && p !== band; p = p.parentElement) {
      if (p.matches('[data-axis-area], [data-inspector], [data-inspector-scroll]')) continue;
      const o = getComputedStyle(p).overflowX;
      if (o === 'auto' || o === 'scroll' || o === 'hidden' || o === 'clip') return true;
    }
    return false;
  };
  for (const band of root.querySelectorAll<HTMLElement>('[data-frame-band]')) {
    const b = band.getBoundingClientRect();
    const f = band.parentElement!.getBoundingClientRect();
    bands[band.dataset.frameBand!] = { x: b.x - f.x, y: b.y - f.y, width: b.width, height: b.height };
    // the encounter strip scrolls sideways under the wheel: what lies past its sides is scrolled out, not overflowing
    if (band.dataset.frameBand === 'strip') continue;
    for (const el of band.querySelectorAll('*')) {
      const r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) continue;
      // what an svg draws past its box is ink, clipped or not, never layout; the svg's own box is the one checked
      if (el instanceof SVGElement && !(el instanceof SVGSVGElement)) continue;
      if (getComputedStyle(el).position === 'fixed' || clipped(el, band)) continue;
      if (r.width > b.width + 1 || r.left < b.left - 1 || r.right > b.right + 1)
        wide.push(`${band.dataset.frameBand}: ${name(el)} ${Math.round(r.left)}..${Math.round(r.right)}`);
    }
  }
  const doc = document.documentElement;
  return { bands, wide, overflowX: Math.max(0, doc.scrollWidth - doc.clientWidth) };
}

// the bands that moved or resized by more than `slack` pixels between two measurements
export function moved(before: Record<string, Box>, after: Record<string, Box>, slack = 1): string[] {
  const out: string[] = [];
  for (const [band, a] of Object.entries(before)) {
    const b = after[band];
    if (!b) {
      out.push(`${band}: gone`);
      continue;
    }
    for (const k of ['x', 'y', 'width', 'height'] as const)
      if (Math.abs(a[k] - b[k]) > slack) out.push(`${band}.${k} ${a[k].toFixed(1)} -> ${b[k].toFixed(1)}`);
  }
  return out;
}
