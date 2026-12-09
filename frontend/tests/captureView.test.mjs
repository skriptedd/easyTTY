import { test } from "node:test";
import assert from "node:assert/strict";
import { filterFor, fmtDuration, fmtLease, fmtRate, fmtTime } from "../dist/js/captureView.js";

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
