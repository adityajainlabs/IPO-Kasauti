// Cloudflare Pages: /api/* on ipolagao.com is passed through to the IPOLagao API,
// so the page reads the IPO list from its own domain (no CORS change on the server).
export async function onRequest({ request }) {
  const url = new URL(request.url);
  url.protocol = 'https:';
  url.hostname = 'api.ipolagao.com';
  url.port = '';
  return fetch(new Request(url, request));
}
