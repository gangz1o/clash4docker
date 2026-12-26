import fs from 'node:fs';
import path from 'node:path';

const SRC_DIR = path.resolve(process.cwd(), 'src');
const MAX_LINES = 260;

const COLOR_EXEMPT = new Set(['styles/tokens.css', 'components/ui/BrandLogo.tsx']);
const CSS_TOKEN_EXEMPT = new Set(['styles/tokens.css', 'styles/theme.css']);
const UI_PRIMITIVE_PREFIX = 'components/ui/';
const UI_CONTEXT_ALLOWLIST = new Set(['components/ui/ProxyAvatar.tsx', 'components/ui/ToastViewport.tsx']);

const HEX_COLOR_RE = /(?:^|[\s:(\[,`'"])#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})(?![0-9a-fA-F\w-])/;
const RGB_COLOR_RE = /\b(?:rgba?|hsla?|oklch)\([^)]+\)/;
const TW_PALETTE_RE =
  /(?:^|[\s"'`:])(?:bg|text|border|ring|fill|stroke|from|to|via|divide|placeholder|accent|outline)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|white|black)(?:-\d{2,3})?(?:\/\d+)?(?=[\s"'`}]|$)/;
const ARB_TEXT_SIZE_RE = /(?:^|[\s"'`:])text-\[[\d.]+(?:px|rem|em)\]/;
const ARB_RADIUS_RE = /(?:^|[\s"'`:])rounded-\[[\d.]+(?:px|rem|em)\]/;
const RAW_CSS_FS_RE = /font-size\s*:\s*[\d.]+(?:px|rem|em)\b/;
const RAW_CSS_FW_RE = /font-weight\s*:\s*\d{3}\b/;
const RAW_CSS_RADIUS_RE = /border-radius\s*:\s*[\d.]+(?:px|rem|em)\b/;

const RAW_FORM_TAG_RE = /<(input|select|textarea|table)\b/;
const RAW_PORTAL_RE = /\b(?:createPortal|PortalPopover)\b/;
const RAW_UI_CLASS_RE =
  /\b(?:skeleton-bar|delay-pill|seg-btn|seg-soft|surface-popover|surface-dialog|surface-sheet|overlay-scrim|hairline-select|ui-toast|inspector-drawer|rail-pill)\b/;
const NATIVE_TITLE_RE = /<(?:button|span|div|a|td|th|p|label)\b[^>]*?\btitle=/gs;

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
const uiConsistencyViolations = [];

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

  // Enforce layer purity: components/ui/* must stay domain-agnostic (no api/features/hooks/business context).
  if (rel.startsWith(UI_PRIMITIVE_PREFIX)) {
    const importRegex = /from\s+['"](@\/[^'"]+)['"]/g;
    let m;
    while ((m = importRegex.exec(content)) !== null) {
      const target = m[1];
      if (target.startsWith('@/components/ui/') || target.startsWith('@/lib/')) continue;
      if (UI_CONTEXT_ALLOWLIST.has(rel) && target.startsWith('@/context/')) continue;
      uiConsistencyViolations.push(
        `${rel}: components/ui layer leak -> ${target} (move domain-coupled component to components/shell/ or features/)`,
      );
    }
  }

  const isCss = rel.endsWith('.css');
  const isTsxOutsideUi = rel.endsWith('.tsx') && !rel.startsWith(UI_PRIMITIVE_PREFIX);

  if (isTsxOutsideUi) {
    NATIVE_TITLE_RE.lastIndex = 0;
    let tm;
    while ((tm = NATIVE_TITLE_RE.exec(content)) !== null) {
      const lineNo = content.slice(0, tm.index).split(/\r?\n/).length;
      uiConsistencyViolations.push(
        `${rel}:${lineNo}: native HTML title= attribute (use <Tooltip> instead)`,
      );
    }
  }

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

    if (isTsxOutsideUi) {
      const rawTag = line.match(RAW_FORM_TAG_RE);
      if (rawTag) {
        uiConsistencyViolations.push(
          `${loc}: raw <${rawTag[1]}> outside components/ui/ (use unified UI primitive)`,
        );
      }
      if (RAW_PORTAL_RE.test(line)) {
        uiConsistencyViolations.push(
          `${loc}: manual createPortal/PortalPopover outside components/ui/ (use Base UI primitive)`,
        );
      }
      const rawCls = line.match(RAW_UI_CLASS_RE);
      if (rawCls) {
        uiConsistencyViolations.push(
          `${loc}: legacy/raw UI class "${rawCls[0]}" outside components/ui/ (use unified component)`,
        );
      }
    }
  });
}

const hasErr =
  lineViolations.length > 0 ||
  crossFeatureViolations.length > 0 ||
  tokenViolations.length > 0 ||
  uiConsistencyViolations.length > 0;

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
  if (uiConsistencyViolations.length > 0) {
    console.error('UI component consistency violations detected:');
    for (const v of uiConsistencyViolations) console.error(`  - ${v}`);
  }
  process.exit(1);
}

console.log(
  `Structure, token & UI consistency check passed (${files.length} files, max ${MAX_LINES} lines, zero cross-feature coupling, zero token violations, zero raw UI leaks).`,
);
