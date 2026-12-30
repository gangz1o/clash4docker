import {
  ALIGN_POS,
  bchFormatBits,
  bchVersionBits,
  maskCond,
  penaltyScore,
  rsEncode,
  VER_L,
} from '@/lib/qrcodeTables';

export interface QrMatrix {
  size: number;
  modules: Uint8Array;
  svgPath: string;
}

export function encodeQrCode(text: string): QrMatrix | null {
  const bytes = new TextEncoder().encode(text);
  let ver = 0;
  for (let v = 1; v < VER_L.length; v++) {
    const countBits = v < 10 ? 8 : 16;
    if (4 + countBits + bytes.length * 8 <= VER_L[v][0] * 8) {
      ver = v;
      break;
    }
  }
  if (ver === 0) return null;

  const [totalData, ecLen, g1Cnt, g1Len, g2Cnt, g2Len] = VER_L[ver];
  const bits: number[] = [];
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) bits.push((val >> i) & 1);
  };
  pushBits(0b0100, 4);
  pushBits(bytes.length, ver < 10 ? 8 : 16);
  for (const b of bytes) pushBits(b, 8);
  const maxBits = totalData * 8;
  pushBits(0, Math.min(4, maxBits - bits.length));
  while (bits.length % 8 !== 0) bits.push(0);
  const padBytes = [0xec, 0x11];
  for (let i = 0; bits.length < maxBits; i++) pushBits(padBytes[i & 1], 8);

  const dataCW = new Uint8Array(totalData);
  for (let i = 0; i < totalData; i++) {
    let v = 0;
    for (let b = 0; b < 8; b++) v = (v << 1) | bits[i * 8 + b];
    dataCW[i] = v;
  }

  const dataBlocks: Uint8Array[] = [];
  const ecBlocks: Uint8Array[] = [];
  let off = 0;
  for (let i = 0; i < g1Cnt; i++, off += g1Len) {
    const blk = dataCW.subarray(off, off + g1Len);
    dataBlocks.push(blk);
    ecBlocks.push(rsEncode(blk, ecLen));
  }
  for (let i = 0; i < g2Cnt; i++, off += g2Len) {
    const blk = dataCW.subarray(off, off + g2Len);
    dataBlocks.push(blk);
    ecBlocks.push(rsEncode(blk, ecLen));
  }

  const finalBits: number[] = [];
  const maxDataLen = Math.max(g1Len, g2Len);
  for (let i = 0; i < maxDataLen; i++) {
    for (const blk of dataBlocks) if (i < blk.length) for (let b = 7; b >= 0; b--) finalBits.push((blk[i] >> b) & 1);
  }
  for (let i = 0; i < ecLen; i++) {
    for (const blk of ecBlocks) for (let b = 7; b >= 0; b--) finalBits.push((blk[i] >> b) & 1);
  }

  const size = ver * 4 + 17;
  const base = new Uint8Array(size * size);
  const fixed = new Uint8Array(size * size);
  const setFixed = (r: number, c: number, dark: boolean) => {
    if (r < 0 || r >= size || c < 0 || c >= size) return;
    base[r * size + c] = dark ? 1 : 0;
    fixed[r * size + c] = 1;
  };
  const drawFinder = (r0: number, c0: number) => {
    for (let dr = -1; dr <= 7; dr++) {
      for (let dc = -1; dc <= 7; dc++) {
        const inside = dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6;
        const dark = inside && (dr === 0 || dr === 6 || dc === 0 || dc === 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4));
        setFixed(r0 + dr, c0 + dc, dark);
      }
    }
  };
  drawFinder(0, 0);
  drawFinder(0, size - 7);
  drawFinder(size - 7, 0);
  for (let i = 8; i < size - 8; i++) { setFixed(6, i, i % 2 === 0); setFixed(i, 6, i % 2 === 0); }
  setFixed(size - 8, 8, true);

  for (const r0 of ALIGN_POS[ver]) {
    for (const c0 of ALIGN_POS[ver]) {
      if (fixed[r0 * size + c0]) continue;
      for (let dr = -2; dr <= 2; dr++) {
        for (let dc = -2; dc <= 2; dc++) {
          setFixed(r0 + dr, c0 + dc, Math.max(Math.abs(dr), Math.abs(dc)) !== 1);
        }
      }
    }
  }
  for (let i = 0; i <= 8; i++) { if (!fixed[8 * size + i]) fixed[8 * size + i] = 1; if (!fixed[i * size + 8]) fixed[i * size + 8] = 1; }
  for (let i = 0; i < 8; i++) { fixed[8 * size + (size - 1 - i)] = 1; fixed[(size - 1 - i) * size + 8] = 1; }
  if (ver >= 7) {
    const vb = bchVersionBits(ver);
    for (let i = 0; i < 18; i++) {
      const bit = ((vb >> i) & 1) === 1;
      setFixed(Math.floor(i / 3), size - 11 + (i % 3), bit);
      setFixed(size - 11 + (i % 3), Math.floor(i / 3), bit);
    }
  }

  let bi = 0;
  let up = true;
  for (let c = size - 1; c >= 1; c -= 2) {
    if (c === 6) c = 5;
    for (let step = 0; step < size; step++) {
      const r = up ? size - 1 - step : step;
      for (let dc = 0; dc < 2; dc++) {
        const col = c - dc;
        if (!fixed[r * size + col]) base[r * size + col] = bi < finalBits.length ? finalBits[bi++] : 0;
      }
    }
    up = !up;
  }

  let bestGrid = base;
  let bestScore = Infinity;
  for (let mask = 0; mask < 8; mask++) {
    const cand = new Uint8Array(base);
    for (let r = 0; r < size; r++) {
      for (let c = 0; c < size; c++) {
        if (!fixed[r * size + c] && maskCond(mask, r, c)) cand[r * size + c] ^= 1;
      }
    }
    const fmt = bchFormatBits(mask);
    for (let i = 0; i < 15; i++) {
      const bit = (fmt >> i) & 1;
      if (i < 6) cand[i * size + 8] = bit;
      else if (i < 8) cand[(i + 1) * size + 8] = bit;
      else cand[(size - 15 + i) * size + 8] = bit;
      if (i < 8) cand[8 * size + (size - 1 - i)] = bit;
      else if (i < 9) cand[8 * size + 7] = bit;
      else cand[8 * size + (14 - i)] = bit;
    }
    const sc = penaltyScore(cand, size);
    if (sc < bestScore) { bestScore = sc; bestGrid = cand; }
  }

  const parts: string[] = [];
  for (let r = 0; r < size; r++) {
    for (let c = 0; c < size; c++) {
      if (bestGrid[r * size + c]) parts.push(`M${c},${r}h1v1h-1z`);
    }
  }
  return { size, modules: bestGrid, svgPath: parts.join('') };
}
