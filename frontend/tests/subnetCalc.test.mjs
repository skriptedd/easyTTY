// Run: node --test frontend/tests
import { test } from "node:test";
import assert from "node:assert/strict";
import { calc, kindOf, parseInput, parseIp, prefixInfo, split, toBin, toIp } from "../dist/js/subnetCalc.js";

const show = (text) => {
  const r = parseInput(text);
  if (r.error) return r;
  const c = calc(r.ip, r.prefix);
  return { net: `${toIp(c.network)}/${c.prefix}`, mask: toIp(c.mask), wild: toIp(c.wildcard), first: toIp(c.first), last: toIp(c.last), bc: toIp(c.broadcast), usable: c.usable };
};

test("reads prefix, mask, wildcard and a bare address", () => {
  const want = { net: "10.1.2.64/26", mask: "255.255.255.192", wild: "0.0.0.63", first: "10.1.2.65", last: "10.1.2.126", bc: "10.1.2.127", usable: 62 };
  for (const t of ["10.1.2.77/26", "10.1.2.77 255.255.255.192", "10.1.2.77/255.255.255.192", " 10.1.2.77 / 26 ", "10.1.2.77 0.0.0.63"]) {
    assert.deepEqual(show(t), want, t);
  }
  assert.equal(parseInput("10.1.2.77").assumed, true);
  assert.equal(show("10.1.2.77").net, "10.1.2.0/24");
  assert.equal(parseInput("10.1.2.77 0.0.0.63").wildcard, true);
  assert.equal(show("10.1.2.5 0.0.0.0").net, "10.1.2.5/32"); // Cisco host wildcard
});

test("edge prefixes", () => {
  assert.deepEqual(show("10.0.0.6/31"), { net: "10.0.0.6/31", mask: "255.255.255.254", wild: "0.0.0.1", first: "10.0.0.6", last: "10.0.0.7", bc: "10.0.0.7", usable: 2 });
  assert.equal(show("10.0.0.6/32").usable, 1);
  assert.equal(show("10.0.0.6/32").first, "10.0.0.6");
  const all = show("1.2.3.4/0");
  assert.equal(all.net, "0.0.0.0/0");
  assert.equal(all.bc, "255.255.255.255");
  assert.equal(calc(0, 0).total, 2 ** 32);
  assert.equal(show("10.0.0.0/8").usable, 16777214);
});

test("rejects nonsense", () => {
  for (const t of ["", "10.1.2", "10.1.2.300/24", "10.1.2.3/33", "10.1.2.3 255.0.255.0", "10.1.2.3 x", "10.1.2.3 /24 extra"]) {
    assert.ok(parseInput(t).error, t);
  }
});

test("kinds of addresses", () => {
  const k = (s) => kindOf(parseIp(s));
  assert.equal(k("192.168.10.1"), "privat (RFC 1918)");
  assert.equal(k("172.31.255.1"), "privat (RFC 1918)");
  assert.equal(k("172.32.0.1"), "öffentlich");
  assert.equal(k("100.64.1.1"), "Carrier-NAT (RFC 6598)");
  assert.equal(k("169.254.3.4"), "Link-Local (APIPA)");
  assert.equal(k("224.0.0.5"), "Multicast");
  assert.equal(k("8.8.8.8"), "öffentlich");
});

test("split and binary", () => {
  const s = split(parseIp("10.0.0.0"), 24, 26);
  assert.equal(s.count, 4);
  assert.deepEqual(s.subnets.map((x) => `${toIp(x.network)}-${toIp(x.broadcast)}`), ["10.0.0.0-10.0.0.63", "10.0.0.64-10.0.0.127", "10.0.0.128-10.0.0.191", "10.0.0.192-10.0.0.255"]);
  const big = split(parseIp("10.0.0.0"), 8, 24);
  assert.equal(big.count, 65536);
  assert.equal(big.subnets.length, 256);
  assert.equal(split(0, 24, 24).count, 0);
  assert.equal(toBin(parseIp("255.255.255.192")), "11111111.11111111.11111111.11000000");
});

test("a prefix, mask or wildcard alone", () => {
  for (const t of ["/27", "27", " / 27 ", "255.255.255.224", "0.0.0.31"]) {
    const r = parseInput(t);
    assert.equal(r.prefixOnly, true, t);
    assert.equal(r.prefix, 27, t);
  }
  assert.equal(parseInput("255.255.255.224").from, "mask");
  assert.equal(parseInput("0.0.0.31").from, "wildcard");
  assert.ok(parseInput("/33").error);
  // ordinary addresses stay addresses
  assert.equal(parseInput("10.1.2.3").prefixOnly, undefined);
  assert.equal(parseInput("192.168.10.0").prefixOnly, undefined);
  assert.equal(parseInput("10.1.2.3/27").prefixOnly, undefined);
});

test("prefix info", () => {
  const i = prefixInfo(27);
  assert.equal(toIp(i.mask), "255.255.255.224");
  assert.equal(toIp(i.wildcard), "0.0.0.31");
  assert.deepEqual([i.total, i.usable, i.octet, i.block, i.parent, i.perParent], [32, 30, 4, 32, 24, 8]);
  assert.deepEqual(i.starts, [0, 32, 64, 96, 128, 160, 192, 224]);
  const s20 = prefixInfo(20);
  assert.deepEqual([s20.octet, s20.block, s20.parent, s20.perParent], [3, 16, 16, 16]);
  const s24 = prefixInfo(24);
  assert.deepEqual([s24.octet, s24.block, s24.perParent], [3, 1, 256]);
  assert.deepEqual([prefixInfo(31).usable, prefixInfo(32).usable, prefixInfo(0).octet], [2, 1, 1]);
});
