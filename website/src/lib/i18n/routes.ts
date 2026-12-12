// Which pages also exist in Hindi at /hi/... (real pages Google can index), and how to map between them.
/** English paths that have a Hindi copy. */
const HAS_HI = /^\/(?:|ipos\/(?:[a-z0-9-]+\/(?:allotment\/)?)?|calendar\/|allotment\/|guides\/(?:[a-z0-9-]+\/)?|glossary\/|listing-gain-calculator\/|ipo-report-card\/)$/;
const norm = (p: string) => (p.endsWith('/') ? p : `${p}/`);

export const isHiPath = (p: string) => norm(p).startsWith('/hi/');
/** Hindi address for an English page, or null if that page has no Hindi copy. */
export const hiPath = (p: string) => (HAS_HI.test(norm(p)) ? `/hi${norm(p)}` : null);
/** English address for a Hindi page. */
export const enPath = (p: string) => norm(p).replace(/^\/hi\//, '/');
/** Same rule as a string, for the small inline scripts in the page head. */
export const HAS_HI_SOURCE = HAS_HI.source;
