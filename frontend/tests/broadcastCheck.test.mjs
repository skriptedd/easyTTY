import { test } from "node:test";
import assert from "node:assert/strict";
import { answerOf, cleanLines, uniqueLines, verdict } from "../dist/js/broadcastCheck.js";

const nf = (h) => answerOf(`\r\nbash: fo: command not found\r\n${h}$ `);

test("an error in one window is the odd one out", () => {
  const ok = answerOf("\r\nfile1  file2\r\n\x1b[01;32muser@a\x1b[0m:~$ ");
  const bad = answerOf("\r\nls: cannot open directory '/root': Permission denied\r\nuser@b:~$ ");
  assert.deepEqual(ok.lines, ["file1  file2"]);
  assert.equal(ok.prompt, "user@a:~$");
  assert.equal(ok.error, "");
  assert.equal(bad.error, "ls: cannot open directory '/root': Permission denied");
  assert.deepEqual(verdict([{ title: "a", ...ok }, { title: "b", ...bad }]).map((p) => p.title), ["b"]);
});

test("the same error everywhere differs nowhere, different errors do", () => {
  assert.equal(verdict([nf("a"), nf("b"), nf("c")]), null);
  assert.equal(verdict([nf("a"), answerOf("\r\nls: x: No such file or directory\r\n$ ")]).length, 2);
  assert.equal(verdict([nf("a")]), null);
});

test("device errors count, syslog and counters do not", () => {
  assert.equal(answerOf("\r\n                   ^\r\n% Invalid input detected at '^' marker.\r\n\r\nsw2#").error, "% Invalid input detected at '^' marker.");
  assert.equal(answerOf("\r\n*Dec  4 10:00:01: %LINK-3-UPDOWN: Interface Gi1/0/1, changed state to down\r\nsw1#").error, "");
  assert.equal(answerOf("\r\n     0 input errors, 0 CRC, 0 frame\r\n     5 output errors\r\nsw1#").error, "");
  assert.equal(answerOf("\r\nSorry, try again.\r\n[sudo] password for user: ").error, "Sorry, try again.");
  assert.ok(answerOf("\r\n% Bad passwords\r\n\r\nsw1>").error);
  assert.ok(answerOf("\r\nuser is not in the sudoers file.  This incident will be reported.\r\n$ ").error);
});

test("terminal line handling", () => {
  assert.deepEqual(cleanLines("abc\rX\b\bYZ"), ["YZc"]);
  assert.deepEqual(cleanLines("abc\b \b\b \bd"), ["ad"]);
  assert.deepEqual(uniqueLines([{ lines: ["a", "b"] }, { lines: ["a", "c"] }]).map((s) => [...s]), [["b"], ["c"]]);
});
