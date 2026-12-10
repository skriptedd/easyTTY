// Package capture reads packet captures (pcap and pcapng), decodes the
// protocols a network engineer cares about on a switch port and sums them up:
// neighbours (LLDP/CDP), DHCP servers, spanning tree, gateways, ARP conflicts,
// broadcast load and top talkers. Pure Go, no driver, read-only.
package capture

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

// Limits against broken or hostile files.
const (
	maxPacket = 256 << 10 // bytes captured per packet
	maxBlock  = 16 << 20  // one pcapng block
	maxIfaces = 256       // pcapng interfaces per section
)

// Link types we decode (others are counted but not decoded).
const (
	linkEthernet = 1
	linkRaw      = 101
	linkIPv4     = 228
	linkIPv6     = 229
)

// frame is one record of a capture file.
type frame struct {
	time    time.Time
	link    uint16
	data    []byte
	origLen int
	offset  int64 // file offset of data, for reading it again later
}

// errBad marks a file that is not (or no longer) a readable capture.
var errBad = errors.New("keine lesbare pcap-/pcapng-Datei")

type posReader struct {
	r   *bufio.Reader
	pos int64
}

func (p *posReader) read(n int) ([]byte, error) {
	b := make([]byte, n)
	k, err := io.ReadFull(p.r, b)
	p.pos += int64(k)
	return b, err
}

func (p *posReader) skip(n int) error {
	k, err := p.r.Discard(n)
	p.pos += int64(k)
	return err
}

// frameReader yields the records of a pcap or pcapng file.
type frameReader interface {
	next() (frame, error) // io.EOF at the end
	format() string
}

// newFrameReader detects the format from the first bytes.
func newFrameReader(r io.Reader) (frameReader, error) {
	p := &posReader{r: bufio.NewReaderSize(r, 1<<16)}
	magic, err := p.r.Peek(4)
	if err != nil {
		return nil, errBad
	}
	switch {
	case binary.LittleEndian.Uint32(magic) == 0x0A0D0D0A:
		return &pcapng{p: p}, nil
	case isPcapMagic(magic):
		return newPcap(p)
	case string(magic) == "snoo":
		return newSnoop(p)
	}
	return nil, errBad
}

// --- Solaris snoop (RFC 1761) ---

type snoopFile struct {
	p    *posReader
	link uint16
}

func newSnoop(p *posReader) (*snoopFile, error) {
	h, err := p.read(16)
	if err != nil || string(h[:8]) != "snoop\x00\x00\x00" {
		return nil, errBad
	}
	f := &snoopFile{p: p}
	if binary.BigEndian.Uint32(h[12:]) == 4 { // DL_ETHER
		f.link = linkEthernet
	}
	return f, nil
}

func (f *snoopFile) format() string { return "snoop" }

func (f *snoopFile) next() (frame, error) {
	h, err := f.p.read(24)
	if err == io.EOF {
		return frame{}, io.EOF
	}
	if err != nil {
		return frame{}, fmt.Errorf("%w: Datei endet mitten in einem Paket", errBad)
	}
	be := binary.BigEndian
	orig, incl, rec := be.Uint32(h), be.Uint32(h[4:]), be.Uint32(h[8:])
	if incl > maxPacket || rec < 24+incl || rec > 24+incl+64 {
		return frame{}, fmt.Errorf("%w: kaputter Eintrag", errBad)
	}
	off := f.p.pos
	data, err := f.p.read(int(incl))
	if err == nil {
		err = f.p.skip(int(rec - 24 - incl))
	}
	if err != nil {
		return frame{}, fmt.Errorf("%w: Datei endet mitten in einem Paket", errBad)
	}
	t := time.Unix(int64(be.Uint32(h[16:])), int64(be.Uint32(h[20:]))*1000)
	return frame{time: t, link: f.link, data: data, origLen: int(orig), offset: off}, nil
}

func isPcapMagic(b []byte) bool {
	m := binary.LittleEndian.Uint32(b)
	return m == 0xa1b2c3d4 || m == 0xd4c3b2a1 || m == 0xa1b23c4d || m == 0x4d3cb2a1
}

// --- classic pcap ---

type pcapFile struct {
	p     *posReader
	order binary.ByteOrder
	nano  bool
	link  uint16
}

func newPcap(p *posReader) (*pcapFile, error) {
	h, err := p.read(24)
	if err != nil {
		return nil, errBad
	}
	f := &pcapFile{p: p, order: binary.LittleEndian}
	switch binary.LittleEndian.Uint32(h) {
	case 0xd4c3b2a1, 0x4d3cb2a1:
		f.order = binary.BigEndian
	}
	f.nano = f.order.Uint32(h) == 0xa1b23c4d
	f.link = uint16(f.order.Uint32(h[20:]) & 0xffff)
	return f, nil
}

func (f *pcapFile) format() string { return "pcap" }

func (f *pcapFile) next() (frame, error) {
	h, err := f.p.read(16)
	if err == io.EOF {
		return frame{}, io.EOF
	}
	if err != nil {
		return frame{}, fmt.Errorf("%w: Datei endet mitten in einem Paket", errBad)
	}
	sec, frac := f.order.Uint32(h), f.order.Uint32(h[4:])
	incl, orig := f.order.Uint32(h[8:]), f.order.Uint32(h[12:])
	if incl > maxPacket {
		return frame{}, fmt.Errorf("%w: Paket mit %d Bytes", errBad, incl)
	}
	off := f.p.pos
	data, err := f.p.read(int(incl))
	if err != nil {
		return frame{}, fmt.Errorf("%w: Datei endet mitten in einem Paket", errBad)
	}
	ns := int64(frac) * 1000
	if f.nano {
		ns = int64(frac)
	}
	return frame{time: time.Unix(int64(sec), ns), link: f.link, data: data, origLen: int(orig), offset: off}, nil
}

// --- pcapng ---

type ngIface struct {
	link uint16
	res  float64 // seconds per timestamp unit
}

type pcapng struct {
	p       *posReader
	order   binary.ByteOrder
	ifaces  []ngIface
	secrets []byte // TLS key log from comments and decryption secrets blocks
}

// maxSecrets caps the key material a capture file may carry.
const maxSecrets = 4 << 20

// keep stores comment or secrets text that may hold TLS key log lines.
func (f *pcapng) keep(b []byte) {
	if len(f.secrets)+len(b)+1 > maxSecrets || !mayHoldKeys(b) {
		return
	}
	f.secrets = append(append(f.secrets, b...), '\n')
}

func mayHoldKeys(b []byte) bool {
	return bytes.Contains(b, []byte("SECRET")) || bytes.Contains(b, []byte("RANDOM")) || bytes.Contains(b, []byte("RSA "))
}

// comments keeps the comment options (code 1) of a block.
func (f *pcapng) comments(opts []byte) {
	for len(opts) >= 4 {
		code, n := f.order.Uint16(opts), int(f.order.Uint16(opts[2:]))
		if code == 0 || 4+n > len(opts) {
			return
		}
		if code == 1 {
			f.keep(opts[4 : 4+n])
		}
		step := 4 + (n+3)&^3
		if step > len(opts) {
			return
		}
		opts = opts[step:]
	}
}

func (f *pcapng) format() string { return "pcapng" }

func (f *pcapng) next() (frame, error) {
	for {
		start := f.p.pos
		h, err := f.p.read(8)
		if err == io.EOF {
			return frame{}, io.EOF
		}
		if err != nil {
			return frame{}, fmt.Errorf("%w: Datei endet mitten in einem Block", errBad)
		}
		if binary.LittleEndian.Uint32(h) == 0x0A0D0D0A { // section header: byte order may change
			if err := f.section(h); err != nil {
				return frame{}, err
			}
			continue
		}
		if f.order == nil {
			return frame{}, errBad
		}
		typ, total := f.order.Uint32(h), f.order.Uint32(h[4:])
		if total < 12 || total > maxBlock || total%4 != 0 {
			return frame{}, fmt.Errorf("%w: kaputter Block", errBad)
		}
		body, err := f.p.read(int(total) - 8)
		if err != nil {
			return frame{}, fmt.Errorf("%w: Datei endet mitten in einem Block", errBad)
		}
		body = body[:len(body)-4] // trailing length
		off := start + 8
		var fr frame
		ok := false
		switch typ {
		case 1:
			f.iface(body)
		case 6: // enhanced packet
			fr, ok = f.enhanced(body, off)
		case 3: // simple packet (interface 0)
			fr, ok = f.simple(body, off)
		case 2: // obsolete packet block
			fr, ok = f.obsolete(body, off)
		case 10: // decryption secrets
			if len(body) >= 8 && f.order.Uint32(body) == 0x544c534b { // TLS key log
				f.keep(body[8:min(len(body), 8+int(f.order.Uint32(body[4:])))])
			}
		}
		if ok {
			return fr, nil
		}
	}
}

func (f *pcapng) section(h []byte) error {
	bom, err := f.p.read(4)
	if err != nil {
		return errBad
	}
	switch binary.LittleEndian.Uint32(bom) {
	case 0x1A2B3C4D:
		f.order = binary.LittleEndian
	case 0x4D3C2B1A:
		f.order = binary.BigEndian
	default:
		return errBad
	}
	total := f.order.Uint32(h[4:])
	if total < 28 || total > maxBlock || total%4 != 0 {
		return fmt.Errorf("%w: kaputter Abschnitt", errBad)
	}
	f.ifaces = nil
	body, err := f.p.read(int(total) - 12)
	if err != nil {
		return fmt.Errorf("%w: Datei endet mitten in einem Block", errBad)
	}
	if len(body) > 16 {
		f.comments(body[12 : len(body)-4]) // after version and section length
	}
	return nil
}

func (f *pcapng) iface(b []byte) {
	if len(b) < 8 || len(f.ifaces) >= maxIfaces {
		return
	}
	in := ngIface{link: f.order.Uint16(b), res: 1e-6}
	for opts := b[8:]; len(opts) >= 4; {
		code, n := f.order.Uint16(opts), int(f.order.Uint16(opts[2:]))
		if code == 0 || 4+n > len(opts) {
			break
		}
		if code == 9 && n >= 1 { // if_tsresol
			v := opts[4]
			if v&0x80 != 0 {
				in.res = math.Pow(2, -float64(v&0x7f))
			} else {
				in.res = math.Pow(10, -float64(v))
			}
		}
		step := 4 + (n+3)&^3
		if step > len(opts) {
			break
		}
		opts = opts[step:]
	}
	f.ifaces = append(f.ifaces, in)
}

func (f *pcapng) at(id uint32) (ngIface, bool) {
	if int(id) >= len(f.ifaces) {
		return ngIface{}, false
	}
	return f.ifaces[id], true
}

func stamp(in ngIface, hi, lo uint32) time.Time {
	sec := float64(uint64(hi)<<32|uint64(lo)) * in.res
	whole := math.Floor(sec)
	return time.Unix(int64(whole), int64((sec-whole)*1e9))
}

// packetAt reads an enhanced (6) or obsolete (2) packet block body: both keep
// timestamp, captured and original length at the same offsets.
func (f *pcapng) packetAt(id uint32, b []byte, off int64) (frame, bool) {
	in, ok := f.at(id)
	capLen := f.order.Uint32(b[12:])
	if !ok || capLen > maxPacket || 20+int(capLen) > len(b) {
		return frame{}, false
	}
	return frame{time: stamp(in, f.order.Uint32(b[4:]), f.order.Uint32(b[8:])), link: in.link,
		data: b[20 : 20+capLen], origLen: int(f.order.Uint32(b[16:])), offset: off + 20}, true
}

func (f *pcapng) enhanced(b []byte, off int64) (frame, bool) {
	if len(b) < 20 {
		return frame{}, false
	}
	if opt := 20 + (int(f.order.Uint32(b[12:]))+3)&^3; opt > 20 && opt < len(b) {
		f.comments(b[opt:])
	}
	return f.packetAt(f.order.Uint32(b), b, off)
}

func (f *pcapng) obsolete(b []byte, off int64) (frame, bool) {
	if len(b) < 20 {
		return frame{}, false
	}
	return f.packetAt(uint32(f.order.Uint16(b)), b, off)
}

func (f *pcapng) simple(b []byte, off int64) (frame, bool) {
	in, ok := f.at(0)
	if !ok || len(b) < 4 {
		return frame{}, false
	}
	orig := int(f.order.Uint32(b))
	n := min(orig, len(b)-4, maxPacket)
	return frame{link: in.link, data: b[4 : 4+n], origLen: orig, offset: off + 4}, true
}
