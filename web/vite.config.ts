import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const ISO_FLAG_RE = /^[a-z]{2}\.svg$/;
const PRECOMPRESS_EXT_RE = /\.(js|css|svg|html|webmanifest)$/i;

function precompressEmbeddedAssets(): Plugin {
  let outDir = path.resolve(__dirname, 'dist');

  const walkAndCompress = (dir: string) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const fullPath = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        walkAndCompress(fullPath);
        continue;
      }
      if (!PRECOMPRESS_EXT_RE.test(entry.name)) continue;
      const raw = fs.readFileSync(fullPath);
      if (raw.length < 128) continue;
      const gz = zlib.gzipSync(raw, { level: 9 });
      if (gz.length < raw.length) {
        fs.writeFileSync(`${fullPath}.gz`, gz);
        fs.unlinkSync(fullPath);
      }
    }
  };

  return {
    name: 'precompress-embedded-assets',
    apply: 'build',
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir);
    },
    closeBundle() {
      if (!fs.existsSync(outDir)) return;
      walkAndCompress(outDir);
    },
  };
}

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
  plugins: [react(), tailwindcss(), bundleCircleFlags(), precompressEmbeddedAssets()],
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
        manualChunks(id) {
          if (id.includes('node_modules/react/') || id.includes('node_modules/react-dom/') || id.includes('node_modules/scheduler/')) {
            return 'vendor';
          }
          if (id.includes('node_modules/@base-ui/') || id.includes('node_modules/@floating-ui/')) {
            return 'base-ui';
          }
          if (id.includes('node_modules/sonner/')) {
            return 'sonner';
          }
          if (id.includes('node_modules/lucide-react/')) {
            return 'icons';
          }
          return undefined;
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
