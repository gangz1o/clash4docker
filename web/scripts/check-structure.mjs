import fs from 'node:fs';
import path from 'node:path';

const SRC_DIR = path.resolve(process.cwd(), 'src');
const MAX_LINES = 260;

const COLOR_EXEMPT = new Set(['styles/tokens.css', 'components/ui/BrandLogo.tsx']);
const CSS_TOKEN_EXEMPT = new Set(['styles/tokens.css', 'styles/theme.css']);

const HEX_COLOR_RE = /(?:^|[\s:(\[,`'"])#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})(?![0-9a-fA-F\w-])/;
const RGB_COLOR_RE = /\b(?:rgba?|hsla?|oklch)\([^)]+\)/;
const TW_PALETTE_RE =
  /(?:^|[\s"'`:])(?:bg|text|border|ring|fill|stroke|from|to|via|divide|placeholder|accent|outline)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|white|black)(?:-\d{2,3})?(?:\/\d+)?(?=[\s"'`}]|$)/;
const ARB_TEXT_SIZE_RE = /(?:^|[\s"'`:])text-\[[\d.]+(?:px|rem|em)\]/;
const ARB_RADIUS_RE = /(?:^|[\s"'`:])rounded-\[[\d.]+(?:px|rem|em)\]/;
const RAW_CSS_FS_RE = /font-size\s*:\s*[\d.]+(?:px|rem|em)\b/;
const RAW_CSS_FW_RE = /font-weight\s*:\s*\d{3}\b/;
const RAW_CSS_RADIUS_RE = /border-radius\s*:\s*[\d.]+(?:px|rem|em)\b/;

function walk(dir) {
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  const files = [];
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...walk(full));
    } else if (/\.(ts|tsx|css)$/.test(entry.name)) {
      files.push(full);
    }
  }
  return files;
}

if (!fs.existsSync(SRC_DIR)) {
  console.error('src directory not found');
  process.exit(1);
}

const files = walk(SRC_DIR);
const lineViolations = [];
const crossFeatureViolations = [];
const tokenViolations = [];

for (const file of files) {
  const content = fs.readFileSync(file, 'utf8');
  const fileLines = content.split(/\r?\n/);
  const rel = path.relative(SRC_DIR, file).split(path.sep).join('/');

  if (fileLines.length > MAX_LINES) {
    lineViolations.push(`${rel}: ${fileLines.length} lines (limit ${MAX_LINES})`);
  }

  // Enforce no cross-feature coupling: files under features/<A> cannot import features/<B>.
  const featureMatch = rel.match(/^features\/([^/]+)\//);
  if (featureMatch) {
    const currentFeature = featureMatch[1];
    const importRegex = /from\s+['"]([^'"]+)['"]/g;
    let m;
    while ((m = importRegex.exec(content)) !== null) {
      const target = m[1];
      const targetMatch = target.match(/@\/features\/([^/]+)/);
      if (targetMatch && targetMatch[1] !== currentFeature) {
        crossFeatureViolations.push(`${rel} -> ${target}`);
      }
    }
  }

  const isCss = rel.endsWith('.css');
  fileLines.forEach((line, idx) => {
    const trimmed = line.trim();
    if (trimmed.startsWith('//') || trimmed.startsWith('/*') || trimmed.startsWith('*')) return;
    const loc = `${rel}:${idx + 1}`;

    if (!COLOR_EXEMPT.has(rel)) {
      if (HEX_COLOR_RE.test(line)) tokenViolations.push(`${loc}: hardcoded hex color -> ${trimmed.slice(0, 90)}`);
      if (isCss && RGB_COLOR_RE.test(line)) tokenViolations.push(`${loc}: hardcoded rgb/hsl color -> ${trimmed.slice(0, 90)}`);
      if (!isCss && TW_PALETTE_RE.test(line)) tokenViolations.push(`${loc}: Tailwind palette color -> ${trimmed.slice(0, 90)}`);
    }

    if (!isCss) {
      if (ARB_TEXT_SIZE_RE.test(line)) tokenViolations.push(`${loc}: arbitrary font-size class -> ${trimmed.slice(0, 90)}`);
      if (ARB_RADIUS_RE.test(line)) tokenViolations.push(`${loc}: arbitrary border-radius class -> ${trimmed.slice(0, 90)}`);
    } else if (!CSS_TOKEN_EXEMPT.has(rel)) {
      if (RAW_CSS_FS_RE.test(line)) tokenViolations.push(`${loc}: raw CSS font-size (use var(--fs-*)) -> ${trimmed.slice(0, 90)}`);
      if (RAW_CSS_FW_RE.test(line)) tokenViolations.push(`${loc}: raw CSS font-weight (use var(--fw-*)) -> ${trimmed.slice(0, 90)}`);
      if (RAW_CSS_RADIUS_RE.test(line)) tokenViolations.push(`${loc}: raw CSS border-radius (use var(--r-*)) -> ${trimmed.slice(0, 90)}`);
    }
  });
}

const hasErr =
  lineViolations.length > 0 || crossFeatureViolations.length > 0 || tokenViolations.length > 0;

if (hasErr) {
  if (lineViolations.length > 0) {
    console.error('File line limit exceeded:');
    for (const v of lineViolations) console.error(`  - ${v}`);
  }
  if (crossFeatureViolations.length > 0) {
    console.error('Cross-feature coupling detected:');
    for (const v of crossFeatureViolations) console.error(`  - ${v}`);
  }
  if (tokenViolations.length > 0) {
    console.error('Design token violations detected:');
    for (const v of tokenViolations) console.error(`  - ${v}`);
  }
  process.exit(1);
}

console.log(
  `Structure & token check passed (${files.length} files, max ${MAX_LINES} lines, zero cross-feature coupling, zero token violations).`,
);
