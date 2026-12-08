import { test } from "node:test";
import assert from "node:assert/strict";
import { parsePorts } from "../dist/js/pingPorts.js";

test("ports, names and small ranges", () => {
  assert.deepEqual(parsePorts("22, 23 443;22").ports, [22, 23, 443]);
  assert.deepEqual(parsePorts("SSH telnet https rdp").ports, [22, 23, 443, 3389]);
  assert.deepEqual(parsePorts("8080-8082").ports, [8080, 8081, 8082]);
  assert.deepEqual(parsePorts("  ").ports, []);
});

test("bad input names the problem", () => {
  for (const t of ["0", "65536", "ssh2", "80-70", "1-100", "1 2 3 4 5 6 7 8 9"]) assert.ok(parsePorts(t).error, t);
});
