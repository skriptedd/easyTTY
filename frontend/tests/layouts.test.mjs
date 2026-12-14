import test from "node:test";
import assert from "node:assert/strict";
import {
  defaultSizes,
  gridGutters,
  gridStyle,
  gutterRect,
  normalizeSizes,
  parseTracks,
  resizeTrackPair,
} from "../dist/js/layouts.js";

test("parseTracks and defaultSizes parse template weights", () => {
  assert.deepEqual(parseTracks("1.4fr 1fr"), [1.4, 1]);
  assert.deepEqual(parseTracks(""), [1]);
  assert.deepEqual(defaultSizes("3m"), { cols: [1.4, 1], rows: [1, 1] });
  assert.deepEqual(defaultSizes("6"), { cols: [1, 1, 1], rows: [1, 1] });
});

test("normalizeSizes keeps matching custom tracks and resets mismatched axes", () => {
  const grown = normalizeSizes("3m", { cols: [2, 0.4], rows: [1] });
  assert.deepEqual(grown, { cols: [2, 0.4], rows: [1, 1] });

  const invalid = normalizeSizes("2v", { cols: [0, -1], rows: [1] });
  assert.deepEqual(invalid, { cols: [1, 1], rows: [1] });
});

test("gridStyle formats custom fr tracks and keeps defaults without sizes", () => {
  assert.equal(gridStyle("3m").gridTemplateColumns, "1.4fr 1fr");
  const styled = gridStyle("3m", { cols: [1.8, 0.6], rows: [1.2, 0.8] });
  assert.equal(styled.gridTemplateColumns, "1.8fr 0.6fr");
  assert.equal(styled.gridTemplateRows, "1.2fr 0.8fr");
  assert.equal(styled.gridTemplateAreas, '"s0 s1" "s0 s2"');
});

test("gridGutters derives exact spans for every template", () => {
  assert.deepEqual(gridGutters("1"), []);
  assert.deepEqual(gridGutters("2v"), [{ axis: "col", index: 0, start: 0, end: 0 }]);
  assert.deepEqual(gridGutters("2h"), [{ axis: "row", index: 0, start: 0, end: 0 }]);
  // Master layout: vertical split runs across both rows, horizontal split only covers right column.
  assert.deepEqual(gridGutters("3m"), [
    { axis: "col", index: 0, start: 0, end: 1 },
    { axis: "row", index: 0, start: 1, end: 1 },
  ]);
  assert.deepEqual(gridGutters("4"), [
    { axis: "col", index: 0, start: 0, end: 1 },
    { axis: "row", index: 0, start: 0, end: 1 },
  ]);
  assert.deepEqual(gridGutters("6"), [
    { axis: "col", index: 0, start: 0, end: 1 },
    { axis: "col", index: 1, start: 0, end: 1 },
    { axis: "row", index: 0, start: 0, end: 2 },
  ]);
});

test("resizeTrackPair shifts adjacent weights and enforces minPx", () => {
  // 1000px split 1:1 -> 500px + 500px; drag +200px -> 700px + 300px
  const next = resizeTrackPair([1, 1], 0, 200, 1000, 140);
  assert.ok(Math.abs(next[0] - 1.4) < 1e-6);
  assert.ok(Math.abs(next[1] - 0.6) < 1e-6);

  // Dragging too far clamps right pane to minPx (140px of 1000px => 0.28 of weight 2)
  const clamped = resizeTrackPair([1, 1], 0, 450, 1000, 140);
  assert.ok(Math.abs(clamped[0] - 1.72) < 1e-6);
  assert.ok(Math.abs(clamped[1] - 0.28) < 1e-6);

  // 3 columns: dragging gutter 1 leaves column 0 untouched
  const three = resizeTrackPair([1, 1, 1], 1, 100, 900, 100);
  assert.equal(three[0], 1);
  assert.ok(Math.abs(three[1] + three[2] - 2) < 1e-6);
  assert.ok(three[1] > 1 && three[2] < 1);
});

test("gutterRect positions vertical and right-column horizontal gutters in 3m", () => {
  const box = { width: 1018, height: 618, padLeft: 6, padRight: 6, padTop: 6, padBottom: 6, colGap: 6, rowGap: 6, hitSize: 10 };
  // innerW = 1000, innerH = 600
  const sizes = { cols: [3, 1], rows: [1, 1] }; // col0 = 750, col1 = 250; row0 = 300, row1 = 300
  const [vGutter, hGutter] = gridGutters("3m");

  const vr = gutterRect(vGutter, sizes, box);
  // gap center = 6 + 750 + 3 = 759 -> left = 754, top = 6, height = 606
  assert.deepEqual(vr, { left: 754, top: 6, width: 10, height: 606 });

  const hr = gutterRect(hGutter, sizes, box);
  // col1 starts at 6 + 750 + 6 = 762, width = 250; gap center = 6 + 300 + 3 = 309 -> top = 304
  assert.deepEqual(hr, { left: 762, top: 304, width: 250, height: 10 });
});
