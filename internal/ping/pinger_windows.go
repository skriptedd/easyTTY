//go:build windows

package ping

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' ICMP helper API: plain users may ping, no raw socket and no admin.
var (
	iphlpapi        = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	icmp6CreateFile = iphlpapi.NewProc("Icmp6CreateFile")
	icmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	icmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
	icmp6SendEcho2  = iphlpapi.NewProc("Icmp6SendEcho2")
)

type ipOptionInformation struct {
	TTL, Tos, Flags, OptionsSize uint8
	OptionsData                  uintptr
}

type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptionInformation
}

// sockaddrIn6 is SOCKADDR_IN6.
type sockaddrIn6 struct {
	Family   uint16
	Port     uint16
	Flowinfo uint32
	Addr     [16]byte
	ScopeID  uint32
}

// ICMPV6_ECHO_REPLY has IPV6_ADDRESS_EX (26 bytes, packed) followed by 2 bytes
// of natural 4-byte alignment padding before ULONG Status and RoundTripTime.
const (
	icmp6StatusOffset = 28
	icmp6RTTOffset    = 32
	replyBufSize      = 512
)

type winPinger struct{ h4, h6 uintptr }

// NewPinger opens the ICMP handles (IPv6 is optional: a PC without it still pings IPv4).
func NewPinger() (Pinger, error) {
	h4, _, err := icmpCreateFile.Call()
	if h4 == uintptr(windows.InvalidHandle) {
		return nil, fmt.Errorf("Ping nicht möglich: %v", err)
	}
	p := &winPinger{h4: h4}
	if h6, _, _ := icmp6CreateFile.Call(); h6 != uintptr(windows.InvalidHandle) {
		p.h6 = h6
	}
	return p, nil
}

func (p *winPinger) Close() error {
	icmpCloseHandle.Call(p.h4)
	if p.h6 != 0 {
		icmpCloseHandle.Call(p.h6)
	}
	return nil
}

func (p *winPinger) Ping(addr netip.Addr, timeout time.Duration) Reply {
	if addr.Is4() {
		return p.ping4(addr, timeout)
	}
	return p.ping6(addr, timeout)
}

func (p *winPinger) ping4(addr netip.Addr, timeout time.Duration) Reply {
	buf := make([]byte, replyBufSize)
	a4 := addr.As4()
	start := time.Now()
	n, _, callErr := icmpSendEcho.Call(p.h4, uintptr(binary.LittleEndian.Uint32(a4[:])),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(timeout.Milliseconds()))
	took := time.Since(start)
	if n == 0 {
		return Reply{Status: statusText(errnoOf(callErr), "")}
	}
	r := (*icmpEchoReply)(unsafe.Pointer(&buf[0]))
	if r.Status != 0 {
		var from [4]byte
		binary.LittleEndian.PutUint32(from[:], r.Address)
		return Reply{Status: statusText(r.Status, netip.AddrFrom4(from).String())}
	}
	return Reply{OK: true, RTT: rtt(r.RoundTripTime, took), TTL: int(r.Options.TTL)}
}

func (p *winPinger) ping6(addr netip.Addr, timeout time.Duration) Reply {
	if p.h6 == 0 {
		return Reply{Status: "IPv6 ist auf diesem PC nicht verfügbar"}
	}
	src := sockaddrIn6{Family: windows.AF_INET6}
	dst := sockaddrIn6{Family: windows.AF_INET6, Addr: addr.As16()}
	buf := make([]byte, replyBufSize)
	start := time.Now()
	n, _, callErr := icmp6SendEcho2.Call(p.h6, 0, 0, 0,
		uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(&dst)),
		uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(timeout.Milliseconds()))
	took := time.Since(start)
	if n == 0 {
		return Reply{Status: statusText(errnoOf(callErr), "")}
	}
	status := binary.LittleEndian.Uint32(buf[icmp6StatusOffset:])
	if status != 0 {
		return Reply{Status: statusText(status, "")}
	}
	return Reply{OK: true, RTT: rtt(binary.LittleEndian.Uint32(buf[icmp6RTTOffset:]), took)}
}

func errnoOf(err error) uint32 {
	if e, ok := err.(syscall.Errno); ok {
		return uint32(e)
	}
	return 0
}

// rtt prefers Windows' own figure; under 1 ms it reports 0, then the measured
// time is closer (it may be 0 as well: the clock is coarse). 0 means "under 1 ms".
func rtt(ms uint32, took time.Duration) time.Duration {
	if ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return min(took, time.Millisecond)
}

// statusText names an IP_STATUS code (ipexport.h); from is the router that answered.
func statusText(code uint32, from string) string {
	by := ""
	if from != "" && from != "0.0.0.0" {
		by = " (meldet " + from + ")"
	}
	switch code {
	case 11010, 0: // IP_REQ_TIMED_OUT; 0 = no code at all, treated as silence
		return statusTimeout
	case 11002:
		return "Netz nicht erreichbar" + by
	case 11003:
		return "Host nicht erreichbar" + by
	case 11004:
		return "Protokoll nicht erreichbar" + by
	case 11005:
		return "Port nicht erreichbar" + by
	case 11013:
		return "TTL abgelaufen" + by
	case 11050:
		return "Kein Weg dorthin (allgemeiner Fehler)"
	}
	return fmt.Sprintf("Fehler %d%s", code, by)
}
