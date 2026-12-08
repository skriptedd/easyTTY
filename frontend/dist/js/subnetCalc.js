// IPv4 subnet arithmetic for the subnet calculator (no DOM, testable on its own).
// Addresses are unsigned 32-bit numbers; ">>> 0" keeps them unsigned.

export const MAX_SPLIT = 256; // subnets listed when splitting a network

/** "10.1.2.3" → number, or null. */
export function parseIp(text) {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(text.trim());
  if (!m) return null;
  const parts = m.slice(1).map(Number);
  if (parts.some((p) => p > 255)) return null;
  return parts.reduce((n, p) => ((n << 8) | p) >>> 0, 0);
}

export const toIp = (n) => [24, 16, 8, 0].map((s) => (n >>> s) & 255).join(".");
export const maskOf = (prefix) => (prefix === 0 ? 0 : (0xffffffff << (32 - prefix)) >>> 0);

/** Prefix length of a contiguous mask, or -1. */
function prefixOfMask(mask) {
  for (let p = 0; p <= 32; p++) if (maskOf(p) === mask) return p;
  return -1;
}

/**
 * Reads "10.1.2.77/26", "10.1.2.77 255.255.255.192", "10.1.2.77/255.255.255.192"
 * or a Cisco wildcard "10.1.2.64 0.0.0.63". Without a mask it assumes /24.
 * Returns {ip, prefix, assumed} or {error}.
 */
export function parseInput(text) {
  const t = text.trim();
  if (!t) return { error: "Adresse eingeben, z. B. 10.1.2.77/26" };
  // Only a prefix ("/27", "27"), a mask or a wildcard: everything that does not need an address.
  if (/^\/?\s*\d{1,2}$/.test(t)) {
    const prefix = +t.replace(/[/\s]/g, "");
    return prefix <= 32 ? { prefixOnly: true, prefix } : { error: "Präfix 0 bis 32" };
  }
  const lone = parseIp(t);
  if (lone !== null) {
    const asMask = prefixOfMask(lone);
    if (lone >= 0x80000000 && asMask > 0) return { prefixOnly: true, prefix: asMask, from: "mask" };
    const asWild = prefixOfMask(~lone >>> 0);
    if (lone > 0 && lone < 0x01000000 && asWild >= 8) return { prefixOnly: true, prefix: asWild, from: "wildcard" };
  }
  const [addr, maskPart, extra] = t.split(/\s*\/\s*|\s+/);
  if (extra !== undefined) return { error: "Zu viele Teile: Adresse und Maske oder /Präfix" };
  const ip = parseIp(addr);
  if (ip === null) return { error: `„${addr}“ ist keine IPv4-Adresse` };
  if (maskPart === undefined || maskPart === "") return { ip, prefix: 24, assumed: true };
  if (/^\d{1,2}$/.test(maskPart)) {
    const prefix = +maskPart;
    return prefix <= 32 ? { ip, prefix } : { error: "Präfix 0 bis 32" };
  }
  const mask = parseIp(maskPart);
  if (mask === null) return { error: `„${maskPart}“ ist weder Präfix noch Maske` };
  if (mask === 0) return { ip, prefix: 32, wildcard: true }; // Cisco: "host" wildcard
  let prefix = prefixOfMask(mask);
  if (prefix >= 0) return { ip, prefix };
  prefix = prefixOfMask(~mask >>> 0); // a wildcard like 0.0.0.63
  if (prefix >= 0) return { ip, prefix, wildcard: true };
  return { error: `${maskPart} ist keine gültige Maske (die Einsen müssen am Stück links stehen)` };
}

const RANGES = [
  ["0.0.0.0/8", "„Dieses Netz“, nicht routbar"],
  ["10.0.0.0/8", "privat (RFC 1918)"],
  ["100.64.0.0/10", "Carrier-NAT (RFC 6598)"],
  ["127.0.0.0/8", "Loopback"],
  ["169.254.0.0/16", "Link-Local (APIPA)"],
  ["172.16.0.0/12", "privat (RFC 1918)"],
  ["192.0.2.0/24", "Dokumentation (TEST-NET-1)"],
  ["192.168.0.0/16", "privat (RFC 1918)"],
  ["198.18.0.0/15", "Benchmark-Tests (RFC 2544)"],
  ["198.51.100.0/24", "Dokumentation (TEST-NET-2)"],
  ["203.0.113.0/24", "Dokumentation (TEST-NET-3)"],
  ["224.0.0.0/4", "Multicast"],
  ["240.0.0.0/4", "reserviert"],
];

/** What kind of address ip is ("privat (RFC 1918)", "öffentlich" …). */
export function kindOf(ip) {
  if (ip === 0xffffffff) return "Broadcast an alle";
  for (const [cidr, label] of RANGES) {
    const [net, p] = cidr.split("/");
    if (((ip & maskOf(+p)) >>> 0) === parseIp(net)) return label;
  }
  return "öffentlich";
}

/** Everything about ip in a /prefix network. */
export function calc(ip, prefix) {
  const mask = maskOf(prefix);
  const network = (ip & mask) >>> 0;
  const broadcast = (network | ~mask) >>> 0;
  const total = 2 ** (32 - prefix);
  // /31: two usable addresses on a point-to-point link (RFC 3021); /32: one host.
  const tight = prefix >= 31;
  return {
    ip, prefix, mask, network, broadcast, total,
    wildcard: ~mask >>> 0,
    first: tight ? network : network + 1,
    last: tight ? broadcast : broadcast - 1,
    usable: prefix === 32 ? 1 : prefix === 31 ? 2 : total - 2,
    kind: kindOf(ip),
  };
}

/**
 * What a prefix alone tells: mask, wildcard, sizes, and where its networks
 * start in the octet the boundary falls into (/27: every 32 in the 4th).
 */
export function prefixInfo(prefix) {
  const mask = maskOf(prefix);
  const total = 2 ** (32 - prefix);
  const octet = Math.max(1, Math.ceil(prefix / 8)); // 1-based
  const block = 2 ** (8 * octet - prefix); // step in that octet
  const starts = [];
  for (let v = 0; v < 256; v += block) starts.push(v);
  return {
    prefix, mask, wildcard: ~mask >>> 0, total,
    usable: prefix === 32 ? 1 : prefix === 31 ? 2 : total - 2,
    octet, block, starts, parent: 8 * (octet - 1), perParent: starts.length,
  };
}

/** 32 bits as four dotted groups of eight. */
export const toBin = (n) => [24, 16, 8, 0].map((s) => ((n >>> s) & 255).toString(2).padStart(8, "0")).join(".");

/** The /newPrefix subnets of network/prefix; at most MAX_SPLIT are listed. */
export function split(network, prefix, newPrefix) {
  if (newPrefix <= prefix || newPrefix > 32) return { count: 0, subnets: [] };
  const count = 2 ** (newPrefix - prefix);
  const size = 2 ** (32 - newPrefix);
  const subnets = [];
  for (let k = 0; k < Math.min(count, MAX_SPLIT); k++) subnets.push(calc((network + k * size) >>> 0, newPrefix));
  return { count, subnets };
}
