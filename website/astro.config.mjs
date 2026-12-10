import { defineConfig } from 'astro/config';
import react from '@astrojs/react';
import sitemap from '@astrojs/sitemap';
import tailwindcss from '@tailwindcss/vite';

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
    sitemap({ filter: (p) => !/\/(dashboard|profile|login|apply|offline)\//.test(p), lastmod: new Date() }),
  ],
  vite: {
    plugins: [tailwindcss()],
    // npm run dev: send /api to the live API, like functions/api/[[path]].js does on Cloudflare.
    server: { proxy: { '/api': { target: 'https://api.ipolagao.com', changeOrigin: true } } },
  },
});
