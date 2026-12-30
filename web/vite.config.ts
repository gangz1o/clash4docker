import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const ISO_FLAG_RE = /^[a-z]{2}\.svg$/;
const PRECOMPRESS_EXT_RE = /\.(js|css|svg|html|webmanifest)$/i;
const RECT_FLAG_CODES = new Set([
  'cn', 'hk', 'tw', 'mo', 'jp', 'kr', 'sg', 'us', 'ca', 'gb', 'de', 'fr', 'nl', 'eu', 'au', 'nz',
  'in', 'ru', 'br', 'ar', 'mx', 'cl', 'co', 'my', 'th', 'vn', 'ph', 'id', 'ae', 'tr', 'il', 'sa',
  'za', 'eg', 'ng', 'ch', 'se', 'no', 'fi', 'dk', 'ie', 'it', 'es', 'pt', 'pl', 'at', 'be', 'cz',
  'lu', 'ua', 'gr', 'hu', 'ro', 'bg', 'is', 'pk', 'kz', 'bd', 'kh', 'la', 'mm', 'np', 'lk', 'uy',
]);
// Union of ISO flag codes referenced by flagRules.ts, iconCatalog.ts, geoCatalog.ts,
// RECT_FLAG_CODES, plus common rare airport/VPS regions for emoji/GeoIP parity.
const CIRCLE_FLAG_CODES = new Set([
  ...RECT_FLAG_CODES,
  'al', 'am', 'ba', 'by', 'cy', 'ee', 'ge', 'hr', 'ke', 'kw',
  'lt', 'lv', 'md', 'mn', 'mt', 'pa', 'pe', 'qa', 'rs', 'si', 'sk', 'uz',
]);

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
        if (!ISO_FLAG_RE.test(clean) || !CIRCLE_FLAG_CODES.has(clean.slice(0, 2))) {
          res.statusCode = 404;
          res.end();
          return;
        }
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
      for (const code of CIRCLE_FLAG_CODES) {
        const src = path.join(srcDir, `${code}.svg`);
        if (fs.existsSync(src)) {
          fs.copyFileSync(src, path.join(targetDir, `${code}.svg`));
        }
      }
    },
  };
}

function ensureSvgDimensions(raw: string): string {
  // Firefox requires explicit width/height on SVG <img> for reliable CanvasRenderingContext2D.drawImage.
  if (/<svg\b[^>]*\bwidth=/.test(raw)) return raw;
  return raw.replace('<svg ', '<svg width="640" height="480" ');
}

function bundleRectFlags(): Plugin {
  const srcDir = path.resolve(__dirname, 'node_modules/flag-icons/flags/4x3');
  let outDir = path.resolve(__dirname, 'dist');

  return {
    name: 'bundle-rect-flags',
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir);
    },
    configureServer(server) {
      server.middlewares.use('/flags-rect', (req, res, next) => {
        const clean = path.basename((req.url ?? '').split('?')[0]);
        if (!ISO_FLAG_RE.test(clean) || !RECT_FLAG_CODES.has(clean.slice(0, 2))) {
          res.statusCode = 404;
          res.end();
          return;
        }
        const filePath = path.join(srcDir, clean);
        if (!fs.existsSync(filePath)) return next();
        res.setHeader('Content-Type', 'image/svg+xml');
        res.setHeader('Cache-Control', 'public, max-age=86400');
        res.end(ensureSvgDimensions(fs.readFileSync(filePath, 'utf8')));
      });
    },
    closeBundle() {
      if (!fs.existsSync(srcDir) || !fs.existsSync(outDir)) return;
      const targetDir = path.join(outDir, 'flags-rect');
      fs.mkdirSync(targetDir, { recursive: true });
      for (const code of RECT_FLAG_CODES) {
        const src = path.join(srcDir, `${code}.svg`);
        if (fs.existsSync(src)) {
          fs.writeFileSync(
            path.join(targetDir, `${code}.svg`),
            ensureSvgDimensions(fs.readFileSync(src, 'utf8')),
          );
        }
      }
    },
  };
}

const apiTarget = process.env.VITE_API_TARGET || 'http://127.0.0.1:9090';

export default defineConfig({
  base: './',
  plugins: [react(), tailwindcss(), bundleCircleFlags(), bundleRectFlags(), precompressEmbeddedAssets()],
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
        target: apiTarget,
        changeOrigin: true,
        ws: true,
      },
      '/version': {
        target: apiTarget,
        changeOrigin: true,
      },
      '/healthz': {
        target: apiTarget,
        changeOrigin: true,
      },
      '/pac': {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
});
