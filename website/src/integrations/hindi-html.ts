// Build step for the Hindi pages (/hi/...): puts the Hindi text into the HTML itself, so search engines
// and AI crawlers read Hindi without running JavaScript. Uses the same dictionary as the in-browser switch.
// Left alone: <head>, scripts, interactive islands (React must hydrate the HTML it rendered) and [data-no-t]
// blocks (those already carry their own Hindi text). Links to pages that have a Hindi copy point to it.
import { hi } from '../lib/i18n/hi.ts';
import { hiPath } from '../lib/i18n/routes.ts';

const VOID = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'source', 'track', 'wbr']);
const SKIP = new Set(['head', 'script', 'style', 'astro-island', 'code', 'kbd', 'textarea', 'noscript', 'template', 'svg']);
const ATTRS = /\s(placeholder|aria-label|title|alt)="([^"]*)"/g;

const decode = (s: string) => s.replace(/&#(\d+);/g, (_, n) => String.fromCharCode(+n)).replace(/&#x([0-9a-f]+);/gi, (_, n) => String.fromCharCode(parseInt(n, 16)))
  .replace(/&quot;/g, '"').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
const encText = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
const encAttr = (s: string) => encText(s).replace(/"/g, '&quot;');
const tr = (s: string) => (/[A-Za-z]/.test(s) ? hi(s) : null);

export function hindiHtml(html: string): string {
  const stack: { name: string; skip: boolean }[] = [];
  const skipping = () => stack.length > 0 && stack[stack.length - 1].skip;
  return html.replace(/<!--[\s\S]*?-->|<!doctype[^>]*>|<\/?([a-zA-Z][\w-]*)\b[^>]*>|[^<]+/gi, (tok, name?: string) => {
    if (tok.startsWith('<!')) return tok;
    if (name) {
      const tag = name.toLowerCase();
      if (tok.startsWith('</')) {
        const i = stack.map((e) => e.name).lastIndexOf(tag);
        if (i >= 0) stack.length = i;
        return tok;
      }
      const skip = skipping() || SKIP.has(tag) || /\sdata-no-t\b/.test(tok);
      if (!VOID.has(tag) && !tok.endsWith('/>')) stack.push({ name: tag, skip });
      if (skip) return tok;
      return tok
        .replace(ATTRS, (m, a, v) => { const out = tr(decode(v)); return out ? ` ${a}="${encAttr(out)}"` : m; })
        .replace(/\shref="(\/[^"#?]*)([^"]*)"/, (m, p, rest) => { const h = hiPath(p); return h ? ` href="${h}${rest}"` : m; });
    }
    if (skipping()) return tok;
    const out = tr(decode(tok));
    return out ? encText(out) : tok;
  });
}
