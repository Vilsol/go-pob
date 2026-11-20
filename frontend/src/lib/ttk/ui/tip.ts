import { float, raise } from '$lib/design/floating';

// Action: floats `tip` (position: fixed) under its anchor, or above it near the bottom edge, lifted into the top layer so
// no scrolling or overflow-hidden ancestor clips it; the same placement the app's floating tooltips use.
export function tipBelow(tip: HTMLElement, anchor: HTMLElement | undefined) {
  raise(tip);
  let stop: (() => void) | undefined;
  const place = (to: HTMLElement | undefined) => {
    stop?.();
    stop = to ? float(tip, to, { placement: 'bottom-start', fallback: ['top-start'], gap: 6, vars: true }) : undefined;
  };
  place(anchor);
  return { update: place, destroy: () => stop?.() };
}

// Action: moves `node` into `target` while one is given, so a panel can render part of itself in another band; the node
// is removed with its owner either way.
export function portal(node: HTMLElement, target: HTMLElement | undefined) {
  const home = node.parentNode;
  const anchor = node.nextSibling;
  const move = (to: HTMLElement | undefined) => {
    if (to) to.append(node);
    else if (home && node.parentNode !== home) home.insertBefore(node, anchor?.parentNode === home ? anchor : null);
  };
  move(target);
  return { update: move, destroy: () => node.remove() };
}

// a reduced-motion preference, from the browser or the app's own motion switch
export const reducedMotion = () =>
  (typeof document !== 'undefined' && document.documentElement.dataset.motion === 'off') ||
  (typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches);

// Action: a thin outline that flashes once on `node` whenever `key` changes after the first value; never under reduced
// motion
export function slotFlash(node: HTMLElement, key: unknown) {
  let last = key;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const update = (next: unknown) => {
    if (Object.is(next, last)) return;
    last = next;
    if (reducedMotion()) return;
    node.removeAttribute('data-flash');
    void node.offsetWidth;
    node.setAttribute('data-flash', 'on');
    clearTimeout(timer);
    timer = setTimeout(() => node.removeAttribute('data-flash'), 600);
  };
  return { update, destroy: () => clearTimeout(timer) };
}
