package capture

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"time"
)

// Sizes the UI can live with.
const (
	MaxRows     = 500_000 // packets kept for the list; the report counts all
	MaxPageRows = 1000
	maxHexBytes = 16 << 10
)

// Packet is one line of the packet list.
type Packet struct {
	No    int     `json:"no"`
	T     float64 `json:"t"` // seconds since the first packet
	Len   int     `json:"len"`
	Src   string  `json:"src"`
	Dst   string  `json:"dst"`
	Proto string  `json:"proto"`
	Info  string  `json:"info"`
	VLAN  int     `json:"vlan,omitempty"`
}

// row is a Packet plus what filters need and where its bytes are.
type row struct {
	pkt          Packet
	protos       proto
	srcIP, dstIP netip.Addr
	hasMAC       bool
	smac, dmac   [6]byte
	sport, dport uint16
	off          int64
	capLen       int32
	link         uint16
}

// Capture is an opened capture file: its report and its packets.
type Capture struct {
	path    string
	size    int64
	modTime time.Time
	rows    []row
	Report  Report
}

// Page is one slice of the (filtered) packet list.
type Page struct {
	Total int      `json:"total"`
	Rows  []Packet `json:"rows"`
}

// Detail is one packet taken apart: decoded lines and a hex dump.
type Detail struct {
	Packet Packet   `json:"packet"`
	Lines  []string `json:"lines"`
	Hex    string   `json:"hex"`
	Cut    bool     `json:"cut"` // hex dump shortened
}

// Open reads and analyses a pcap or pcapng file.
func Open(path string) (*Capture, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("Datei öffnen: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("keine normale Datei")
	}
	fr, err := newFrameReader(f)
	if err != nil {
		return nil, err
	}
	c := &Capture{path: path, size: st.Size(), modTime: st.ModTime()}
	a := newAnalyzer()
	var start time.Time
	for {
		fm, err := fr.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if a.r.Packets == 0 {
				return nil, err
			}
			a.r.Warnings = append(a.r.Warnings, fmt.Sprintf("Die Datei ist nach %d Paketen beschädigt oder abgeschnitten, der Rest fehlt.", a.r.Packets))
			break
		}
		if start.IsZero() {
			start = fm.time
		}
		d := decode(fm.link, fm.data, false)
		a.add(fm, d)
		if len(c.rows) < MaxRows {
			c.rows = append(c.rows, newRow(a.r.Packets, fm, d, start))
		}
	}
	c.Report = a.finish()
	c.Report.File = filepath.Base(path)
	c.Report.Format = fr.format()
	c.Report.Listed = len(c.rows)
	return c, nil
}

func newRow(no int, f frame, d *dec, start time.Time) row {
	p := Packet{No: no, Len: f.origLen, Proto: d.name, Info: d.info, VLAN: d.vlan}
	if !f.time.IsZero() && !start.IsZero() {
		p.T = f.time.Sub(start).Seconds()
	}
	switch {
	case d.srcIP.IsValid():
		p.Src, p.Dst = d.srcIP.String(), d.dstIP.String()
	case d.hasMAC:
		p.Src, p.Dst = macStr(d.srcMAC), macStr(d.dstMAC)
	}
	if p.Proto == "" {
		p.Proto = "?"
	}
	return row{pkt: p, protos: d.protos, srcIP: d.srcIP, dstIP: d.dstIP, hasMAC: d.hasMAC, smac: d.srcMAC, dmac: d.dstMAC,
		sport: d.sport, dport: d.dport, off: f.offset, capLen: int32(len(f.data)), link: f.link}
}

// Query returns the packets matching filter, from offset on.
func (c *Capture) Query(filter string, offset, limit int) (Page, error) {
	m, err := parseFilter(filter)
	if err != nil {
		return Page{}, err
	}
	limit = min(max(limit, 1), MaxPageRows)
	offset = max(offset, 0)
	page := Page{Rows: []Packet{}}
	for i := range c.rows {
		r := &c.rows[i]
		if !m.match(r) {
			continue
		}
		if page.Total >= offset && len(page.Rows) < limit {
			page.Rows = append(page.Rows, r.pkt)
		}
		page.Total++
	}
	return page, nil
}

// Detail reads packet no again from the file and decodes it in full.
func (c *Capture) Detail(no int) (Detail, error) {
	if no < 1 || no > len(c.rows) {
		return Detail{}, fmt.Errorf("Paket %d gibt es nicht", no)
	}
	r := c.rows[no-1]
	f, err := os.Open(c.path)
	if err != nil {
		return Detail{}, fmt.Errorf("Datei öffnen: %w", err)
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() != c.size || !st.ModTime().Equal(c.modTime) {
		return Detail{}, errors.New("Die Datei wurde seit dem Öffnen geändert. Bitte neu öffnen.")
	}
	data := make([]byte, r.capLen)
	if _, err := f.ReadAt(data, r.off); err != nil {
		return Detail{}, fmt.Errorf("Paket lesen: %w", err)
	}
	d := decode(r.link, data, true)
	out := Detail{Packet: r.pkt, Lines: d.lines}
	if out.Lines == nil {
		out.Lines = []string{}
	}
	if len(data) > maxHexBytes {
		data, out.Cut = data[:maxHexBytes], true
	}
	out.Hex = hex.Dump(data)
	return out, nil
}
