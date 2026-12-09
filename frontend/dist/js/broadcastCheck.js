// Broadcast check: after Enter in "input to all" (Alt+X) the answers of all
// windows are collected until they are quiet, then compared. When some
// windows answer with an error and others do not, the broadcast stops.
// Pure functions only (no DOM), so they can be tested on their own.

export const QUIET_MS = 700; // all windows silent this long and back at a prompt: the answers are complete
export const SLOW_MS = 3000; // a window silent this long counts as done even without a prompt
export const MAX_MS = 8000; // a command still printing after this is judged as it is
export const MAX_CHARS = 64 * 1024; // per window and command

// Colour, cursor and title codes; ESC ( B and friends; single-byte ESC codes.
const ANSI = /\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>78DEHMc]/g;

// Errors of shells, Linux tools and network CLIs. Lines, case-insensitive.
const ERROR = new RegExp([
  "permission denied", "access denied", "operation not permitted", "not in the sudoers",
  "command not found", "not found", "no such (?:file|directory|device|process|interface|user|host)",
  "authori[sz]ation failed", "authentication fail", "read-only file system",
  "incorrect password", "sorry, try again", "login incorrect", "% bad passwords",
  "connection refused", "connection timed out", "no route to host", "could not resolve",
  "cannot ", "can't ", "could not ", "couldn't ", "unable to", "failed to", "failure",
  "^\\s*e: ", "^\\s*error\\b", "\\berror:", ":\\s*error\\b", "^\\s*fatal\\b",
  "^\\s*%\\s*(?:invalid|incomplete|ambiguous|unrecognized|unknown|bad |error|wrong|cannot|can't|unable|not supported|no such|duplicate|authorization|access denied|permission)",
  "invalid (?:input|command|argument|option)", "syntax error", "unknown (?:command|option)",
  "unrecognized (?:command|option)", "bad command name", "command (?:fail|parse error)", "^\\s*usage: ",
].join("|"), "i");

// Cisco syslog lines ("%LINK-3-UPDOWN: …") can arrive any time: not an answer.
const SYSLOG = /%[A-Z][A-Z0-9_]*-\d-[A-Z0-9_]+\s*:/;

/** Terminal output as plain lines: no escape codes, \r and backspace applied. */
export function cleanLines(raw) {
  return raw.replace(ANSI, "").replace(/\r+\n/g, "\n").split("\n").map((line) => {
    // A tiny line of a terminal: \r goes to column 0, \b one column left,
    // characters overwrite what is under the cursor ("\b \b" erases).
    const cells = [];
    let col = 0;
    for (const ch of line) {
      if (ch === "\r") col = 0;
      else if (ch === "\b") col = Math.max(0, col - 1);
      else if (ch >= " " || ch === "\t") cells[col++] = ch;
    }
    return Array.from(cells, (c) => c ?? " ").join("").replace(/\s+$/, "");
  });
}

// A CLI reports a refused command right away: only the first lines of an
// answer count. Further down, "not found" or "failed to" is just output
// (a log, a grep, a man page) that may well differ between devices.
const ERROR_LINES = 4; // the echoed command, a '^' marker, the message – and one to spare

/** The first error line in the start of an answer, or "". */
export function errorLine(lines) {
  return lines.filter((l) => l.trim() && !SYSLOG.test(l)).slice(0, ERROR_LINES)
    .find((l) => ERROR.test(l))?.trim() || "";
}

/** The kind of an error ("command not found", "% invalid"), without names, numbers or times. */
export function errorKind(line) {
  return (line.match(ERROR)?.[0] || line).trim().toLowerCase();
}

// The last line looks like a CLI prompt: "sw1#", "user@host:~$", "[admin@r1] >".
const PROMPT = /[#>$%\]]\s*$/;

/** A window's output ends at a prompt again (its answer is complete). */
export function atPrompt(raw) {
  const lines = cleanLines(raw.slice(-2048)).filter((l) => l.trim());
  return lines.length > 1 && PROMPT.test(lines[lines.length - 1]);
}

/**
 * One window's answer: the output lines (without the next prompt) and the
 * first error. The prompt is the last line; it never counts as output.
 */
export function answerOf(raw) {
  const all = cleanLines(raw);
  while (all.length && !all[all.length - 1].trim()) all.pop();
  const prompt = all.length > 1 ? all.pop() : "";
  const lines = all.filter((l, i) => i > 0 || l.trim()); // line 0: the rest of the echoed command
  return { lines: lines.filter((l) => l.trim()), prompt, error: errorLine([...lines, prompt]) };
}

/** Lines are compared without surrounding and repeated blanks. */
export const norm = (l) => l.trim().replace(/\s+/g, " ");

/**
 * panes: [{title, error, …}]. Returns the odd ones out, or null when nothing
 * differs: no errors at all, or every window failed the same way.
 */
export function verdict(panes) {
  const failed = panes.filter((p) => p.error);
  if (!failed.length || panes.length < 2) return null;
  // All failed the same way: "could not resolve host sw1" and "… sw2" are one kind of error.
  if (failed.length === panes.length && new Set(failed.map((p) => errorKind(p.error))).size === 1) return null;
  return failed;
}

/** For the compare view: lines of one pane that are missing in at least one other pane. */
export function uniqueLines(panes) {
  const sets = panes.map((p) => new Set(p.lines.map(norm)));
  return panes.map((p, i) => new Set(p.lines.map(norm).filter((l) => sets.some((s, j) => j !== i && !s.has(l)))));
}
