// Tile templates for window layouts (same names as store.LayoutTemplates).

export const TEMPLATES = {
  "1": { n: 1, label: "1 Fenster", areas: ['"s0"'], cols: "1fr", rows: "1fr" },
  "2v": { n: 2, label: "2 nebeneinander", areas: ['"s0 s1"'], cols: "1fr 1fr", rows: "1fr" },
  "2h": { n: 2, label: "2 übereinander", areas: ['"s0"', '"s1"'], cols: "1fr", rows: "1fr 1fr" },
  "3m": { n: 3, label: "1 groß + 2 (Master)", areas: ['"s0 s1"', '"s0 s2"'], cols: "1.4fr 1fr", rows: "1fr 1fr" },
  "4": { n: 4, label: "2 × 2", areas: ['"s0 s1"', '"s2 s3"'], cols: "1fr 1fr", rows: "1fr 1fr" },
  "6": { n: 6, label: "3 × 2", areas: ['"s0 s1 s2"', '"s3 s4 s5"'], cols: "1fr 1fr 1fr", rows: "1fr 1fr" },
};

// Display order (object keys like "1"/"4" would otherwise sort first).
export const TEMPLATE_ORDER = ["1", "2v", "2h", "3m", "4", "6"];

/** Parses a CSS grid track list like "1.4fr 1fr" into positive numbers. */
export function parseTracks(str) {
  const vals = String(str || "").trim().split(/\s+/).map((p) => parseFloat(p)).filter((n) => Number.isFinite(n) && n > 0);
  return vals.length ? vals : [1];
}

/** Default track weights for a template. */
export function defaultSizes(tpl) {
  const t = TEMPLATES[tpl] || TEMPLATES["1"];
  return { cols: parseTracks(t.cols), rows: parseTracks(t.rows) };
}

function validTrack(arr, expectedLen) {
  return Array.isArray(arr) && arr.length === expectedLen && arr.every((n) => Number.isFinite(n) && n > 0);
}

/** Ensures custom track sizes match the template's column/row counts. */
export function normalizeSizes(tpl, sizes) {
  const def = defaultSizes(tpl);
  return {
    cols: validTrack(sizes?.cols, def.cols.length) ? [...sizes.cols] : def.cols,
    rows: validTrack(sizes?.rows, def.rows.length) ? [...sizes.rows] : def.rows,
  };
}

function formatTracks(arr) {
  return arr.map((n) => `${Number(n.toFixed(4))}fr`).join(" ");
}

/** Inline grid style for a template (used by the workspace and the editor preview). */
export function gridStyle(tpl, sizes) {
  const t = TEMPLATES[tpl] || TEMPLATES["1"];
  if (!sizes) {
    return { gridTemplateAreas: t.areas.join(" "), gridTemplateColumns: t.cols, gridTemplateRows: t.rows };
  }
  const s = normalizeSizes(tpl, sizes);
  return {
    gridTemplateAreas: t.areas.join(" "),
    gridTemplateColumns: formatTracks(s.cols),
    gridTemplateRows: formatTracks(s.rows),
  };
}

/**
 * Draggable gutters derived from the template's areas matrix.
 * Each gutter separates two neighbouring columns (axis "col") or rows ("row")
 * and spans only the perpendicular tracks where adjacent cells actually differ
 * (so in "3m" the horizontal gutter only sits between s1 and s2, not over s0).
 */
export function gridGutters(tpl) {
  const t = TEMPLATES[tpl] || TEMPLATES["1"];
  const cells = t.areas.map((row) => row.replace(/"/g, "").trim().split(/\s+/));
  const numRows = cells.length;
  const numCols = cells[0]?.length || 0;
  const out = [];

  for (let c = 0; c < numCols - 1; c++) {
    let start = -1;
    for (let r = 0; r <= numRows; r++) {
      const split = r < numRows && cells[r][c] !== cells[r][c + 1];
      if (split && start < 0) start = r;
      else if (!split && start >= 0) { out.push({ axis: "col", index: c, start, end: r - 1 }); start = -1; }
    }
  }
  for (let r = 0; r < numRows - 1; r++) {
    let start = -1;
    for (let c = 0; c <= numCols; c++) {
      const split = c < numCols && cells[r][c] !== cells[r + 1][c];
      if (split && start < 0) start = c;
      else if (!split && start >= 0) { out.push({ axis: "row", index: r, start, end: c - 1 }); start = -1; }
    }
  }
  return out;
}

/** Adjusts two neighbouring track weights by deltaPx while keeping both >= minPx. */
export function resizeTrackPair(weights, index, deltaPx, totalPx, minPx = 120) {
  if (!Array.isArray(weights) || index < 0 || index >= weights.length - 1 || !(totalPx > 0)) {
    return Array.isArray(weights) ? [...weights] : [];
  }
  const sum = weights.reduce((a, b) => a + b, 0);
  if (!(sum > 0)) return [...weights];
  const aPx = totalPx * (weights[index] / sum);
  const bPx = totalPx * (weights[index + 1] / sum);
  const pairPx = aPx + bPx;
  if (!(pairPx > 0)) return [...weights];
  const bound = Math.min(minPx, pairPx * 0.4);
  const nextA = Math.max(bound, Math.min(pairPx - bound, aPx + deltaPx));
  const nextB = pairPx - nextA;
  const pairWeight = weights[index] + weights[index + 1];
  const out = [...weights];
  out[index] = pairWeight * (nextA / pairPx);
  out[index + 1] = pairWeight * (nextB / pairPx);
  return out;
}

function trackLayout(weights, totalPx, padStart, gap) {
  const sum = weights.reduce((a, b) => a + b, 0) || 1;
  const px = weights.map((w) => totalPx * (w / sum));
  const starts = [];
  let pos = padStart;
  for (let i = 0; i < px.length; i++) {
    starts.push(pos);
    pos += px[i] + gap;
  }
  return { px, starts };
}

/** Pixel rectangle of a gutter inside the grid container. */
export function gutterRect(gutter, sizes, box) {
  const { width, height, padLeft = 0, padRight = 0, padTop = 0, padBottom = 0, colGap = 0, rowGap = 0, hitSize = 10 } = box;
  const innerW = Math.max(0, width - padLeft - padRight - Math.max(0, sizes.cols.length - 1) * colGap);
  const innerH = Math.max(0, height - padTop - padBottom - Math.max(0, sizes.rows.length - 1) * rowGap);
  const cols = trackLayout(sizes.cols, innerW, padLeft, colGap);
  const rows = trackLayout(sizes.rows, innerH, padTop, rowGap);

  if (gutter.axis === "col") {
    const center = cols.starts[gutter.index] + cols.px[gutter.index] + colGap / 2;
    const top = rows.starts[gutter.start];
    const bottom = rows.starts[gutter.end] + rows.px[gutter.end];
    return { left: center - hitSize / 2, top, width: hitSize, height: Math.max(0, bottom - top) };
  }
  const center = rows.starts[gutter.index] + rows.px[gutter.index] + rowGap / 2;
  const left = cols.starts[gutter.start];
  const right = cols.starts[gutter.end] + cols.px[gutter.end];
  return { left, top: center - hitSize / 2, width: Math.max(0, right - left), height: hitSize };
}

/** Sensible default: smallest template that fits n sessions. */
export function templateFor(n) {
  if (n <= 1) return "1";
  if (n === 2) return "2v";
  if (n === 3) return "3m";
  if (n === 4) return "4";
  return "6";
}
