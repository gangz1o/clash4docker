import fs from 'node:fs';
import path from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const ISO_FLAG_RE = /^[a-z]{2}\.svg$/;

function bundleCircleFlags(): Plugin {
  const srcDir = path.resolve(__dirname, 'node_modules/circle-flags/flags');
  let outDir = path.resolve(__dirname, 'dist');

  return {
    name: 'bundle-circle-flags',
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir);
    },
    configureServer(server) {
      server.middlewares.use('/flags', (req, res, next) => {
        const clean = path.basename((req.url ?? '').split('?')[0]);
        if (!ISO_FLAG_RE.test(clean)) return next();
        const filePath = path.join(srcDir, clean);
        if (!fs.existsSync(filePath)) return next();
        res.setHeader('Content-Type', 'image/svg+xml');
        res.setHeader('Cache-Control', 'public, max-age=86400');
        fs.createReadStream(filePath).pipe(res);
      });
    },
    closeBundle() {
      if (!fs.existsSync(srcDir) || !fs.existsSync(outDir)) return;
      const targetDir = path.join(outDir, 'flags');
      fs.mkdirSync(targetDir, { recursive: true });
      for (const file of fs.readdirSync(srcDir)) {
        if (ISO_FLAG_RE.test(file)) {
          fs.copyFileSync(path.join(srcDir, file), path.join(targetDir, file));
        }
      }
    },
  };
}

export default defineConfig({
  base: './',
  plugins: [react(), tailwindcss(), bundleCircleFlags()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src'),
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
    rollupOptions: {
      output: {
        manualChunks: {
          vendor: ['react', 'react-dom'],
          icons: ['lucide-react'],
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:9090',
        changeOrigin: true,
        ws: true,
      },
      '/version': {
        target: 'http://127.0.0.1:9090',
        changeOrigin: true,
      },
    },
  },
});
