// svelte-check for Tare's own files. Every problem in web/ fails the check. Platform files (../platform/ui) are
// type-checked through their imports, but svelte-check cannot load platform/ui's own vite.config.ts from here (the
// subtree has no svelte.config.js and no node_modules), so it reports one "Error in vite.config" per platform file;
// those notices are counted and printed, not failed on (requests/fillproof.md R5). The platform runs its own check.
import { spawnSync } from 'node:child_process';

const r = spawnSync('npx', ['svelte-check', '--tsconfig', './tsconfig.json', '--threshold', 'warning', '--output', 'machine-verbose'], { encoding: 'utf8', maxBuffer: 64 << 20 });
const lines = (r.stdout + r.stderr).split('\n').filter((l) => /"type":"(ERROR|WARNING)"/.test(l));
const mine = [], platformConfig = [], platformOther = [];
for (const l of lines) {
  const json = l.slice(l.indexOf('{'));
  let d; try { d = JSON.parse(json); } catch { mine.push(l); continue; }
  const inPlatform = d.filename?.includes('platform/ui/');
  if (!inPlatform) mine.push(`${d.type} ${d.filename}:${d.start?.line + 1}:${d.start?.character + 1} ${d.message}`);
  else if (/Error in vite\.config|No Svelte configuration/.test(d.message)) platformConfig.push(d.filename);
  else platformOther.push(`${d.type} ${d.filename}:${d.start?.line + 1} ${d.message}`);
}
for (const m of mine) console.log(m);
if (platformOther.length) { console.log(`\n${platformOther.length} problems inside platform files (not Tare's to fix; see requests/fillproof.md):`); for (const m of platformOther) console.log('  ' + m); }
console.log(`\nsvelte-check: ${mine.length} problems in web/; ${platformConfig.length} platform files skipped by the config loader (R5).`);
process.exit(mine.length ? 1 : 0);
