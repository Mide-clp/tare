// Fails when any source file under src/ or index.html holds an em dash or an en dash (Tare's copy never uses them).
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const bad = /[–—]/;
const hits = [];
function walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (name === 'generated') continue;
    if (statSync(p).isDirectory()) walk(p);
    else if (/\.(svelte|ts|js|css|html)$/.test(name)) check(p);
  }
}
function check(p) {
  readFileSync(p, 'utf8').split('\n').forEach((line, i) => { if (bad.test(line)) hits.push(`${p}:${i + 1}: ${line.trim()}`); });
}
walk('src');
check('index.html');
if (hits.length) { console.error(`Dashes found (use a comma, a colon or "to"):\n${hits.join('\n')}`); process.exit(1); }
console.log('No em or en dashes in web/src or index.html.');
