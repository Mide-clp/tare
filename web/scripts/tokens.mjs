// Builds Tare's tokens with the platform's builder: brand/brand.tokens.json merged onto platform/design/tokens.
// Writes src/generated/{tokens.css,tokens.json,fonts.css} and copies the IBM Plex woff2 files from brand/fonts to
// public/fonts (served at /fonts/). Both outputs are reproducible and gitignored. Runs before dev, build and check.
import { spawnSync } from 'node:child_process';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repo = resolve(web, '..');
const r = spawnSync(process.execPath, [
  join(repo, 'platform/design/scripts/build-tokens.mjs'),
  '--brand', join(repo, 'brand/brand.tokens.json'),
  '--brand-fonts', join(repo, 'brand/fonts'),
  '--out', join(web, 'src/generated'),
  '--fonts', join(web, 'public/fonts'),
  '--font-url', '/fonts/',
], { cwd: web, stdio: 'inherit' });
process.exit(r.status ?? 1);
