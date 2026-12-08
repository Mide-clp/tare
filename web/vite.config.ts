import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';
import { fileURLToPath } from 'node:url';

const platformUi = fileURLToPath(new URL('../platform/ui/src', import.meta.url));

/**
 * The Tare web app. @platform/ui is read directly from the vendored subtree (../platform/ui/src), never copied.
 * Its bare imports (svelte, bits-ui, @lucide/svelte) resolve from the node_modules of this folder through dedupe.
 * Thus the platform folder needs no install of its own. Dev runs on 5801, with /api proxied to the dev API (below).
 * The build goes to build/, which the Go app serves (TARE_WEB_DIR).
 */
export default defineConfig({
  plugins: [svelte()],
  resolve: {
    alias: [{ find: /^@platform\/ui(?=\/|$)/, replacement: platformUi }],
    dedupe: ['svelte', 'bits-ui', '@lucide/svelte', '@internationalized/date'],
  },
  server: {
    port: 5801,
    strictPort: true,
    host: '127.0.0.1',
    fs: { allow: ['..'] },
    // the dev API binary, never the docker preview on 8801. TARE_DEV_API defaults to http://127.0.0.1:18801.
    proxy: { '/api': { target: process.env.TARE_DEV_API ?? 'http://127.0.0.1:18801', changeOrigin: false } },
  },
  preview: { port: 5801, strictPort: true, host: '127.0.0.1' },
  build: { outDir: 'build', emptyOutDir: true, target: 'es2022', sourcemap: false },
});
