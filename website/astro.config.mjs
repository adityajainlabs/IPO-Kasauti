import { defineConfig } from 'astro/config';
import react from '@astrojs/react';
import sitemap from '@astrojs/sitemap';
import tailwindcss from '@tailwindcss/vite';
import { readdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { hindiHtml } from './src/integrations/hindi-html.ts';

// After the build: put Hindi text into the /hi/ pages' HTML (see src/integrations/hindi-html.ts).
const hindiPages = {
  name: 'ipolagao-hindi-html',
  hooks: {
    'astro:build:done': async ({ dir, logger }) => {
      const root = join(fileURLToPath(dir), 'hi');
      const files = (await readdir(root, { recursive: true })).filter((f) => f.endsWith('.html'));
      for (const f of files) await writeFile(join(root, f), hindiHtml(await readFile(join(root, f), 'utf8')));
      logger.info(`Hindi text added to ${files.length} pages`);
    },
  },
};

// Static site for ipolagao.com. Pages are built from the live API at build time and
// refreshed in the browser. /api/* goes to the API via functions/api/[[path]].js on Cloudflare Pages.
export default defineConfig({
  site: 'https://ipolagao.com',
  output: 'static',
  trailingSlash: 'ignore',
  prefetch: { prefetchAll: true, defaultStrategy: 'hover' },
  integrations: [
    react(),
    // Signed-in pages are not for search engines.
    // lastmod = build time: pages are rebuilt from live IPO data on every deploy.
    sitemap({
      filter: (p) => !/\/(dashboard|profile|login|apply|offline)\//.test(p),
      lastmod: new Date(),
      // /hi/... pages are the Hindi copies: the sitemap links each English page to its Hindi one.
      i18n: { defaultLocale: 'en', locales: { en: 'en-IN', hi: 'hi-IN' } },
    }),
    hindiPages,
  ],
  vite: {
    plugins: [tailwindcss()],
    // npm run dev: send /api to the live API, like functions/api/[[path]].js does on Cloudflare.
    server: { proxy: { '/api': { target: 'https://api.ipolagao.com', changeOrigin: true } } },
  },
});
