// The ports field of the ping pool (no DOM, testable on its own).

export const MAX_PORTS = 8; // as in internal/ping
// Names that may stand for a port.
export const PORT_NAMES = { ssh: 22, telnet: 23, http: 80, https: 443, smb: 445, rdp: 3389, winrm: 5985 };

/**
 * Reads the ports field: "22, 23 443", names like "ssh" and small ranges
 * like "8080-8082". Returns {ports} or {error}.
 */
export function parsePorts(text) {
  const ports = [];
  for (const raw of text.split(/[\s,;]+/).filter(Boolean)) {
    const word = raw.toLowerCase();
    let list;
    if (PORT_NAMES[word]) list = [PORT_NAMES[word]];
    else if (/^\d+$/.test(word)) list = [+word];
    else if (/^\d+-\d+$/.test(word)) {
      const [a, b] = word.split("-").map(Number);
      if (b < a || b - a >= MAX_PORTS) return { error: `„${raw}“: Bereich rückwärts oder zu groß` };
      list = Array.from({ length: b - a + 1 }, (_, k) => a + k);
    } else return { error: `„${raw}“ ist kein Port` };
    for (const p of list) {
      if (p < 1 || p > 65535) return { error: `Port ${p} gibt es nicht (1 bis 65535)` };
      if (!ports.includes(p)) ports.push(p);
    }
  }
  if (ports.length > MAX_PORTS) return { error: `Höchstens ${MAX_PORTS} Ports auf einmal` };
  return { ports };
}
