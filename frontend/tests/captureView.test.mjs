import { test } from "node:test";
import assert from "node:assert/strict";
import { filterFor, fmtDuration, fmtLease, fmtRate, fmtTime, tlsServer, tlsSummary } from "../dist/js/captureView.js";

test("durations read like a person would say them", () => {
  assert.equal(fmtDuration(0), "0 s");
  assert.equal(fmtDuration(0.25), "250 ms");
  assert.equal(fmtDuration(4.5), "4,5 s");
  assert.equal(fmtDuration(42), "42 s");
  assert.equal(fmtDuration(75), "1 min 15 s");
  assert.equal(fmtDuration(7300), "2 h 1 min");
});

test("rates and times", () => {
  assert.equal(fmtRate(0), "0/s");
  assert.equal(fmtRate(0.4), "0,4/s");
  assert.equal(fmtRate(1234.4), "1.234/s");
  assert.equal(fmtTime(1.5), "1,500");
});

test("leases in whole units", () => {
  assert.equal(fmtLease(0), "");
  assert.equal(fmtLease(86400), "1 Tag");
  assert.equal(fmtLease(691200), "8 Tage");
  assert.equal(fmtLease(7200), "2 h");
  assert.equal(fmtLease(600), "10 min");
  assert.equal(fmtLease(90), "90 s");
});

test("a report line becomes the filter for its packets", () => {
  assert.equal(filterFor("vlan", "VLAN 20"), "vlan 20");
  assert.equal(filterFor("vlan", "ohne Tag"), "vlan 0");
  assert.equal(filterFor("addr", "192.0.2.5"), "192.0.2.5");
  assert.equal(filterFor("proto", "PVST+ RSTP"), "stp");
  assert.equal(filterFor("proto", "RSTP"), "stp");
  assert.equal(filterFor("proto", "VRRPv3"), "vrrp");
  assert.equal(filterFor("proto", "HSRPv2"), "hsrp");
  assert.equal(filterFor("proto", "ICMPv6"), "icmp ipv6");
  assert.equal(filterFor("proto", "DHCP"), "dhcp");
  assert.equal(filterFor("proto", "SSH"), "ssh");
  assert.equal(filterFor("proto", "Slow Protocol"), "");
});

test("tls helpers", () => {
  assert.equal(tlsServer({ server: "198.51.100.20:443" }), "198.51.100.20:443");
  assert.equal(tlsServer({ sni: "lab.test", server: "198.51.100.20:443" }), "lab.test · 198.51.100.20:443");
  assert.equal(tlsSummary(null), "Keine TLS-Verbindungen im Mitschnitt.");
  assert.equal(tlsSummary({ sessions: 1, decrypted: 0 }), "1 TLS-Verbindung · 0 entschlüsselt");
  assert.equal(tlsSummary({ sessions: 1200, decrypted: 3, embedded: 2, dropped: 4 }),
    "1.200 TLS-Verbindungen · 3 entschlüsselt · 2 Schlüssel steckten in der Datei · 4 weitere nicht aufgenommen");
});
