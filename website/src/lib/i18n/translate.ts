// Puts Hindi on the page when chosen: text, placeholders, labels and the tab title.
// Watches the page, so text that appears later (live data, toasts, dialogs, page transitions) is translated too.
// Skips: islands not yet hydrated (React would put English back), form values, and [data-no-t] (the privacy policy).
import { hi } from './hi';
import { getLang } from './lang';

const ATTRS = ['placeholder', 'aria-label', 'title'];
const SKIP = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'CODE', 'KBD', 'NOSCRIPT']);

// While the whole page is translated at start-up, islands are left out (they may be mid-hydration).
let holdIslands = false;

function skip(el: Element | null) {
  return !el || SKIP.has(el.tagName) || !!el.closest(holdIslands ? '[data-no-t], astro-island' : '[data-no-t], astro-island[ssr]');
}

function textNode(n: Text) {
  if (skip(n.parentElement)) return;
  const v = n.nodeValue;
  if (!v || !/[A-Za-z]/.test(v)) return;
  const out = hi(v);
  if (out != null && out !== v) n.nodeValue = out;
}

function element(el: Element) {
  if (skip(el)) return;
  for (const a of ATTRS) {
    const v = el.getAttribute(a);
    if (v && /[A-Za-z]/.test(v)) {
      const out = hi(v);
      if (out != null && out !== v) el.setAttribute(a, out);
    }
  }
}

export function translate(root: Node) {
  if (root.nodeType === Node.TEXT_NODE) return textNode(root as Text);
  if (root.nodeType !== Node.ELEMENT_NODE) return;
  element(root as Element);
  const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  for (let n = w.nextNode(); n; n = w.nextNode()) n.nodeType === Node.TEXT_NODE ? textNode(n as Text) : element(n as Element);
}

const afterHydration = (f: () => void) =>
  'requestIdleCallback' in window ? requestIdleCallback(f, { timeout: 1500 }) : setTimeout(f, 300);

export function startI18n() {
  if (getLang() !== 'hi') return;
  document.documentElement.lang = 'hi';
  const title = () => {
    const full = document.title, base = full.replace(/ \| IPOLagao$/, '');
    const out = hi(base);
    if (out) document.title = base === full ? out : `${out} | IPOLagao`;
  };
  const all = () => {
    holdIslands = true;
    translate(document.body);
    holdIslands = false;
    title();
    // Islands already hydrating: translate them once React has finished (else React error #418).
    document.querySelectorAll('astro-island:not([ssr])').forEach((i) => afterHydration(() => translate(i)));
  };
  all();
  // A translated value is never a dictionary key, so these updates stop by themselves.
  new MutationObserver((list) => {
    for (const m of list) {
      if (m.type === 'characterData') translate(m.target);
      // An island drops 'ssr' when hydration starts, but React keeps checking its HTML for a while after;
      // translating then makes React see changed text (error #418). Wait until the browser is idle.
      else if (m.type === 'attributes') m.attributeName === 'ssr' ? afterHydration(() => translate(m.target)) : element(m.target as Element);
      else m.addedNodes.forEach((n) => translate(n));
    }
  }).observe(document.documentElement, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: [...ATTRS, 'ssr'] });
  document.addEventListener('astro:after-swap', () => {
    document.documentElement.lang = 'hi';
    all();
  });
}
