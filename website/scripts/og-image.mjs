// Makes public/assets/og.png (1200x630) for link previews. Run from website/: node scripts/og-image.mjs "$PWD"
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
const dir = process.argv[2];
const sharp = createRequire(dir + '/package.json')('sharp');
const icon = readFileSync(dir + '/public/assets/icon-512.png').toString('base64');
const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630">
  <defs><radialGradient id="g" cx="85%" cy="0%" r="80%"><stop offset="0" stop-color="#c2410c" stop-opacity=".45"/><stop offset="1" stop-color="#000" stop-opacity="0"/></radialGradient></defs>
  <rect width="1200" height="630" fill="#000"/><rect width="1200" height="630" fill="url(#g)"/>
  <image href="data:image/png;base64,${icon}" x="80" y="80" width="120" height="120"/>
  <text x="230" y="162" font-family="Helvetica Neue, Arial, sans-serif" font-size="64" font-weight="700" fill="#fff">IPOLagao</text>
  <text x="80" y="330" font-family="Helvetica Neue, Arial, sans-serif" font-size="76" font-weight="700" fill="#fff">Apply for IPOs with UPI</text>
  <text x="80" y="410" font-family="Helvetica Neue, Arial, sans-serif" font-size="38" fill="#a3a3a3">IPO list, calendar, allotment status and listing dates</text>
  <text x="80" y="460" font-family="Helvetica Neue, Arial, sans-serif" font-size="38" fill="#a3a3a3">for every mainboard and SME IPO in India</text>
  <rect x="80" y="520" width="260" height="6" rx="3" fill="#ea580c"/>
  <text x="1120" y="560" text-anchor="end" font-family="Helvetica Neue, Arial, sans-serif" font-size="34" font-weight="600" fill="#fff">ipolagao.com</text>
</svg>`;
await sharp(Buffer.from(svg)).png().toFile(dir + '/public/assets/og.png');
console.log('ok');
