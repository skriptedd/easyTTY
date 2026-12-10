package capture

import (
	"net/netip"
	"slices"
	"time"
)

// Limits of the TLS stream collection: memory stays bounded however big or
// hostile the capture is.
const (
	maxTLSFlows    = 2000
	maxStreamBytes = 8 << 20   // per direction of one connection
	maxTLSBytes    = 128 << 20 // all connections together
)

// segment is one TCP payload of a collected connection.
type segment struct {
	seq  uint32
	data []byte
	t    time.Time
}

// half is one direction of a TCP connection.
type half struct {
	isn     uint32 // sequence number of the SYN, when seen
	hasISN  bool
	segs    []segment
	bytes   int
	cut     bool // dropped data at the limits
	stream  []byte
	marks   []mark // where in stream which segment's time starts
	gap     bool   // data missing in the middle: the stream stops there
	started bool
}

type mark struct {
	off int
	t   time.Time
}

// conn is one TCP connection that opened with a TLS ClientHello.
type conn struct {
	client, server netip.AddrPort
	start          time.Time
	c2s, s2c       *half
}

type connKey struct{ a, b netip.AddrPort }

// collector gathers the TLS connections of a capture while it is read.
type collector struct {
	conns   map[connKey]*conn
	order   []*conn
	isns    map[netip.AddrPort]map[netip.AddrPort]uint32 // SYN seen before the hello
	total   int
	dropped int // connections not kept (limits)
}

func newCollector() *collector {
	return &collector{conns: map[connKey]*conn{}, isns: map[netip.AddrPort]map[netip.AddrPort]uint32{}}
}

func isClientHello(p []byte) bool {
	return len(p) >= 6 && p[0] == 22 && p[1] == 3 && p[5] == 1 || isV2Hello(p)
}

// isV2Hello spots the SSL 2 style ClientHello old clients open SSL 3 / TLS with.
func isV2Hello(p []byte) bool {
	return len(p) >= 5 && p[0]&0x80 != 0 && p[2] == 1 && p[3] == 3
}

func (col *collector) add(f frame, d *dec) {
	t := d.tcpS
	if t == nil || !d.srcIP.IsValid() {
		return
	}
	src, dst := netip.AddrPortFrom(d.srcIP, d.sport), netip.AddrPortFrom(d.dstIP, d.dport)
	c := col.conns[connKey{src, dst}]
	if c == nil {
		c = col.conns[connKey{dst, src}]
	}
	if t.flags&tcpSYN != 0 {
		col.syn(c, src, dst, t.seq)
		return
	}
	if len(t.payload) == 0 {
		return
	}
	if c == nil {
		if !isClientHello(t.payload) {
			return
		}
		if c = col.open(src, dst, f.time, t.seq); c == nil {
			return
		}
	}
	h := c.s2c
	if src == c.client {
		h = c.c2s
	}
	col.keep(h, t.seq, t.payload, f.time)
}

func (col *collector) syn(c *conn, src, dst netip.AddrPort, seq uint32) {
	if c != nil {
		return // a SYN inside a known connection: port reuse, ignore
	}
	m := col.isns[src]
	if m == nil {
		if len(col.isns) >= maxTracked {
			return
		}
		m = map[netip.AddrPort]uint32{}
		col.isns[src] = m
	}
	if len(m) < maxPerKey {
		m[dst] = seq
	}
}

func (col *collector) open(client, server netip.AddrPort, t time.Time, helloSeq uint32) *conn {
	if len(col.order) >= maxTLSFlows {
		col.dropped++
		return nil
	}
	c := &conn{client: client, server: server, start: t, c2s: &half{}, s2c: &half{}}
	// The SYNs anchor the streams only when TLS starts right away: after
	// STARTTLS the bytes before the hello are not kept.
	if isn, ok := col.isns[client][server]; ok && isn+1 == helloSeq {
		c.c2s.isn, c.c2s.hasISN = isn, true
		if isn, ok := col.isns[server][client]; ok {
			c.s2c.isn, c.s2c.hasISN = isn, true
		}
	}
	col.conns[connKey{client, server}] = c
	col.order = append(col.order, c)
	return c
}

func (col *collector) keep(h *half, seq uint32, p []byte, t time.Time) {
	if h.bytes+len(p) > maxStreamBytes || col.total+len(p) > maxTLSBytes {
		h.cut = true
		return
	}
	h.segs = append(h.segs, segment{seq: seq, data: slices.Clone(p), t: t})
	h.bytes += len(p)
	col.total += len(p)
}

// assemble puts the segments of each direction in order: retransmitted and
// overlapping bytes are taken once, a hole ends the stream (gap).
func (h *half) assemble() {
	if h.started || len(h.segs) == 0 {
		return
	}
	h.started = true
	base := h.segs[0].seq
	if h.hasISN {
		base = h.isn + 1
	} else {
		for _, s := range h.segs[1:] {
			if int32(s.seq-base) < 0 {
				base = s.seq
			}
		}
	}
	rel := func(s segment) int { return int(int32(s.seq - base)) }
	slices.SortStableFunc(h.segs, func(x, y segment) int { return rel(x) - rel(y) })
	buf := make([]byte, 0, h.bytes)
	for _, s := range h.segs {
		off := rel(s)
		if off > len(buf) {
			h.gap = true
			break
		}
		if off+len(s.data) <= len(buf) {
			continue // all of it seen already
		}
		h.marks = append(h.marks, mark{off: len(buf), t: s.t})
		buf = append(buf, s.data[len(buf)-off:]...)
	}
	h.stream = buf
	h.segs = nil // the stream holds the bytes now
}

// timeAt is the capture time of the segment that brought byte off.
func (h *half) timeAt(off int) time.Time {
	i, found := slices.BinarySearchFunc(h.marks, off, func(m mark, o int) int { return m.off - o })
	switch {
	case found:
		return h.marks[i].t
	case i > 0:
		return h.marks[i-1].t
	}
	return time.Time{}
}
