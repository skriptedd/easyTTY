package capture

import (
	"compress/gzip"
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
	maxUnpacked = 4 << 30 // bytes a gzip-packed capture may unpack to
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
	tmp     string // unpacked copy, removed by Close
	size    int64
	modTime time.Time
	rows    []row
	tls     *tlsState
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

// Open reads and analyses a pcap, pcapng or snoop file, also gzip-packed.
// Close it when done: a packed file is unpacked to a temporary file.
func Open(path string) (*Capture, error) {
	packed, err := isGzip(path)
	if err != nil {
		return nil, err
	}
	if !packed {
		return openFile(path, path, "")
	}
	tmp, err := gunzip(path)
	if err != nil {
		return nil, err
	}
	c, err := openFile(tmp, path, tmp)
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	c.Report.Format += " (gzip)"
	return c, nil
}

// Close removes what Open unpacked. The capture can't show packets after it.
func (c *Capture) Close() {
	if c.tmp != "" {
		os.Remove(c.tmp)
		c.tmp = ""
	}
}

func isGzip(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("Datei öffnen: %w", err)
	}
	defer f.Close()
	var magic [2]byte
	_, err = io.ReadFull(f, magic[:])
	return err == nil && magic == [2]byte{0x1f, 0x8b}, nil
}

// gunzip unpacks path into a temporary file, at most maxUnpacked bytes.
func gunzip(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("Datei öffnen: %w", err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("%w: gzip kaputt", errBad)
	}
	out, err := os.CreateTemp("", "easytty-capture-*.tmp")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(out, io.LimitReader(zr, maxUnpacked+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		err = fmt.Errorf("Entpacken: %w", err)
	case n > maxUnpacked:
		err = fmt.Errorf("entpackt größer als %d GB", maxUnpacked>>30)
	}
	if err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}

func openFile(path, shown, tmp string) (*Capture, error) {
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
	c := &Capture{path: path, tmp: tmp, size: st.Size(), modTime: st.ModTime()}
	a, col := newAnalyzer(), newCollector()
	start, err := c.read(fr, a, col)
	if err != nil {
		return nil, err
	}
	var embedded []byte
	if ng, ok := fr.(*pcapng); ok {
		embedded = ng.secrets
	}
	c.tls = newTLSState(col, start, embedded)
	c.Report = a.finish()
	c.Report.File = filepath.Base(shown)
	c.Report.Format = fr.format()
	c.Report.Listed = len(c.rows)
	c.Report.TLS = c.tls.summary()
	return c, nil
}

// read goes through all frames once: analysis, packet list, TLS streams.
func (c *Capture) read(fr frameReader, a *analyzer, col *collector) (time.Time, error) {
	var start time.Time
	for {
		fm, err := fr.next()
		if err == io.EOF {
			return start, nil
		}
		if err != nil {
			if a.r.Packets == 0 {
				return start, err
			}
			a.r.Warnings = append(a.r.Warnings, Warning{Text: fmt.Sprintf("Die Datei ist nach %d Paketen beschädigt oder abgeschnitten, der Rest fehlt.", a.r.Packets)})
			return start, nil
		}
		if start.IsZero() {
			start = fm.time
		}
		d := decode(fm.link, fm.data, false)
		a.add(fm, d)
		col.add(fm, d)
		if len(c.rows) < MaxRows {
			c.rows = append(c.rows, newRow(a.r.Packets, fm, d, start))
		}
	}
}

// TLSSessions lists the TLS connections and how far decryption got.
func (c *Capture) TLSSessions() []TLSSession {
	c.tls.mu.Lock()
	defer c.tls.mu.Unlock()
	return c.tls.sessions()
}

// LoadKeys adds a key log (SSLKEYLOGFILE) or RSA private key (PEM) and
// decrypts again. The keys stay in memory only.
func (c *Capture) LoadKeys(data []byte) (TLSSummary, error) {
	k, err := parseKeys(data)
	if err != nil {
		return TLSSummary{}, err
	}
	c.tls.mu.Lock()
	defer c.tls.mu.Unlock()
	c.tls.keys.merge(k)
	c.tls.decryptAll()
	c.Report.TLS = c.tls.summary()
	return c.Report.TLS, nil
}

// TLSMessages shows what went through one decrypted connection.
func (c *Capture) TLSMessages(id int) ([]TLSMessage, error) {
	c.tls.mu.Lock()
	defer c.tls.mu.Unlock()
	if id < 1 || id > len(c.tls.conns) {
		return nil, fmt.Errorf("TLS-Verbindung %d gibt es nicht", id)
	}
	tc := c.tls.conns[id-1]
	if !tc.decrypted {
		return nil, errors.New(tc.status)
	}
	if tc.msgs == nil {
		tc.msgs = tc.messages(c.tls.start)
	}
	return tc.msgs, nil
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
