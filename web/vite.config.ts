import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';
import { fileURLToPath } from 'node:url';

const platformUi = fileURLToPath(new URL('../platform/ui/src', import.meta.url));

/**
 * Tare's web app. @platform/ui is read straight from the vendored subtree (../platform/ui/src), never copied; its
 * bare imports (svelte, bits-ui, @lucide/svelte) resolve from this folder's node_modules through dedupe, so the
 * platform folder needs no install of its own. Dev on 5801 with /api proxied to the Go app on 8801; the build goes
 * to build/, which the Go app serves (TARE_WEB_DIR).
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
    // the dev API binary, never the docker preview's 8801: TARE_DEV_API=http://127.0.0.1:18801 by default
    proxy: { '/api': { target: process.env.TARE_DEV_API ?? 'http://127.0.0.1:18801', changeOrigin: false } },
  },
  preview: { port: 5801, strictPort: true, host: '127.0.0.1' },
  build: { outDir: 'build', emptyOutDir: true, target: 'es2022', sourcemap: false },
});
