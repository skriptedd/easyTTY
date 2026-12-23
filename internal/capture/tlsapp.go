package capture

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/http2/hpack"
)

// Limits of what the UI gets of decrypted data.
const (
	maxBodyShown  = 64 << 10 // bytes of a body shown as text
	maxHexShown   = 2048     // bytes of a binary body shown as hex
	maxUnpackBody = 8 << 20  // bytes a compressed body may unpack to
	maxHeaderSize = 64 << 10
	maxMessages   = 2000 // per connection
)

// TLSMessage is one decrypted message: an HTTP request or response, or a
// piece of another protocol.
type TLSMessage struct {
	C2S     bool     `json:"c2s"` // client to server
	T       float64  `json:"t"`   // seconds since the first packet
	Title   string   `json:"title"`
	Headers []string `json:"headers,omitempty"`
	Body    string   `json:"body,omitempty"`
	BodyLen int      `json:"bodyLen"`
	Note    string   `json:"note,omitempty"`
	Hex     bool     `json:"hex,omitempty"`    // Body is a hex dump
	Stream  uint32   `json:"stream,omitempty"` // HTTP/2 stream
}

// dirData is the decrypted bytes of one direction with their times.
type dirData struct {
	c2s   bool
	data  []byte
	marks []mark
}

func (d *dirData) timeAt(off int) time.Time {
	h := half{marks: d.marks}
	return h.timeAt(off)
}

func splitDirs(chunks []appChunk) (c2s, s2c *dirData) {
	c2s, s2c = &dirData{c2s: true}, &dirData{}
	for _, ch := range chunks {
		d := s2c
		if ch.c2s {
			d = c2s
		}
		d.marks = append(d.marks, mark{off: len(d.data), t: ch.t})
		d.data = append(d.data, ch.data...)
	}
	return c2s, s2c
}

const h2Preface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"

// messages turns the decrypted data of a connection into readable messages.
func (tc *tlsConn) messages(start time.Time) []TLSMessage {
	c2s, s2c := splitDirs(tc.app)
	rel := func(t time.Time) float64 {
		if t.IsZero() || start.IsZero() {
			return 0
		}
		return t.Sub(start).Seconds()
	}
	var out []TLSMessage
	switch {
	case bytes.HasPrefix(c2s.data, []byte(h2Preface)) || tc.alpn == "h2":
		out = append(http2Msgs(c2s, rel), http2Msgs(s2c, rel)...)
	case looksHTTP1(c2s.data, true) || looksHTTP1(s2c.data, false):
		out = append(http1Msgs(c2s, rel), http1Msgs(s2c, rel)...)
	default:
		out = rawMsgs(tc.app, rel)
	}
	slices.SortStableFunc(out, byTimeRequestFirst)
	if len(out) > maxMessages {
		out = out[:maxMessages]
	}
	return out
}

func byTimeRequestFirst(x, y TLSMessage) int {
	switch {
	case x.T < y.T:
		return -1
	case x.T > y.T:
		return 1
	case x.C2S && !y.C2S: // a request before its answer at the same time
		return -1
	case !x.C2S && y.C2S:
		return 1
	}
	return 0
}

var httpMethods = []string{"GET ", "POST ", "PUT ", "HEAD ", "DELETE ", "OPTIONS ", "PATCH ", "CONNECT ", "TRACE "}

func looksHTTP1(b []byte, request bool) bool {
	if !request {
		return bytes.HasPrefix(b, []byte("HTTP/1."))
	}
	for _, m := range httpMethods {
		if bytes.HasPrefix(b, []byte(m)) {
			return true
		}
	}
	return false
}

// --- HTTP/1.x ---

func http1Msgs(d *dirData, rel func(time.Time) float64) []TLSMessage {
	var out []TLSMessage
	for off := 0; off < len(d.data) && len(out) < maxMessages; {
		end := bytes.Index(d.data[off:min(len(d.data), off+maxHeaderSize)], []byte("\r\n\r\n"))
		if end < 0 {
			out = append(out, textMsg(d.c2s, rel(d.timeAt(off)), "Rest ohne vollständigen Kopf", d.data[off:]))
			break
		}
		lines := strings.Split(string(d.data[off:off+end]), "\r\n")
		m := TLSMessage{C2S: d.c2s, T: rel(d.timeAt(off)), Title: clip(lines[0], 300)}
		hdr := http.Header{}
		for _, l := range lines[1:] {
			m.Headers = append(m.Headers, clip(l, 2000))
			if k, v, ok := strings.Cut(l, ":"); ok {
				hdr.Add(strings.TrimSpace(k), strings.TrimSpace(v))
			}
		}
		off += end + 4
		body, used := http1Body(d.data[off:], hdr, lines[0], d.c2s)
		off += used
		setBody(&m, body, hdr.Get("Content-Encoding"), hdr.Get("Content-Type"))
		out = append(out, m)
	}
	return out
}

// http1Body finds the body after a header: Content-Length, chunked, or (for
// a response without either) the rest of the stream.
func http1Body(b []byte, hdr http.Header, start string, request bool) (body []byte, used int) {
	if strings.Contains(strings.ToLower(hdr.Get("Transfer-Encoding")), "chunked") {
		return dechunk(b)
	}
	if cl := hdr.Get("Content-Length"); cl != "" {
		n, err := strconv.Atoi(cl)
		if err != nil || n < 0 {
			return nil, 0
		}
		n = min(n, len(b))
		return b[:n], n
	}
	if request || noBodyStatus(start) {
		return nil, 0
	}
	return b, len(b)
}

func noBodyStatus(start string) bool {
	f := strings.Fields(start)
	if len(f) < 2 {
		return false
	}
	code, _ := strconv.Atoi(f[1])
	return code < 200 || code == 204 || code == 304
}

func dechunk(b []byte) (body []byte, used int) {
	br := bytes.NewReader(b)
	r := bufio.NewReader(br)
	var out bytes.Buffer
	for out.Len() < maxUnpackBody {
		line, err := r.ReadString('\n')
		if err != nil {
			break
		}
		size, err := strconv.ParseInt(strings.TrimSpace(strings.SplitN(line, ";", 2)[0]), 16, 64)
		if err != nil || size < 0 || size > int64(len(b)) {
			break
		}
		if size == 0 {
			skipTrailers(r)
			break
		}
		if _, err := io.CopyN(&out, r, size); err != nil {
			break
		}
		r.Discard(2) // CRLF after the chunk
	}
	return out.Bytes(), len(b) - br.Len() - r.Buffered()
}

func skipTrailers(r *bufio.Reader) {
	for {
		l, err := r.ReadString('\n')
		if err != nil || l == "\r\n" || l == "\n" {
			return
		}
	}
}

// --- HTTP/2 ---

type h2msg struct {
	msg   TLSMessage
	body  []byte
	enc   string
	ctype string
}

type h2reader struct {
	d       *dirData
	rel     func(time.Time) float64
	dec     *hpack.Decoder
	streams map[uint32]*h2msg
	order   []uint32
	block   []byte // header block across CONTINUATION frames
	blockID uint32
}

func http2Msgs(d *dirData, rel func(time.Time) float64) []TLSMessage {
	r := &h2reader{d: d, rel: rel, dec: hpack.NewDecoder(4096, nil), streams: map[uint32]*h2msg{}}
	r.dec.SetAllowedMaxDynamicTableSize(1 << 16)
	b := d.data
	off := 0
	if bytes.HasPrefix(b, []byte(h2Preface)) {
		off = len(h2Preface)
	}
	for off+9 <= len(b) && len(r.order) < maxMessages {
		n := int(b[off])<<16 | int(b[off+1])<<8 | int(b[off+2])
		if off+9+n > len(b) {
			break
		}
		r.frame(b[off+3], b[off+4], be32(b[off+5:])&0x7fffffff, b[off+9:off+9+n], off)
		off += 9 + n
	}
	out := make([]TLSMessage, 0, len(r.order))
	for _, id := range r.order {
		s := r.streams[id]
		if s.msg.Title == "" {
			s.msg.Title = "Daten"
		}
		setBody(&s.msg, s.body, s.enc, s.ctype)
		out = append(out, s.msg)
	}
	return out
}

func (r *h2reader) frame(typ, flags byte, id uint32, p []byte, off int) {
	s := r.streams[id]
	if s == nil && (typ == 0 || typ == 1) && id != 0 {
		s = &h2msg{msg: TLSMessage{C2S: r.d.c2s, T: r.rel(r.d.timeAt(off)), Stream: id}}
		r.streams[id] = s
		r.order = append(r.order, id)
	}
	switch typ {
	case 0: // DATA
		if s != nil && len(s.body) < maxUnpackBody {
			s.body = append(s.body, h2Unpad(p, flags)...)
		}
	case 1: // HEADERS
		if s == nil {
			return
		}
		p = h2Unpad(p, flags)
		if flags&0x20 != 0 && len(p) >= 5 {
			p = p[5:] // priority
		}
		r.block, r.blockID = append(r.block[:0], p...), id
		if flags&0x4 != 0 {
			s.headers(r.dec, r.block)
		}
	case 9: // CONTINUATION
		if id == r.blockID && s != nil && len(r.block) < maxHeaderSize {
			r.block = append(r.block, p...)
			if flags&0x4 != 0 {
				s.headers(r.dec, r.block)
			}
		}
	}
}

func h2Unpad(p []byte, flags byte) []byte {
	if flags&0x8 == 0 || len(p) == 0 {
		return p
	}
	pad := int(p[0])
	if 1+pad > len(p) {
		return nil
	}
	return p[1 : len(p)-pad]
}

func (s *h2msg) headers(dec *hpack.Decoder, block []byte) {
	fields, err := dec.DecodeFull(block)
	if err != nil {
		s.msg.Note = "Header nicht lesbar"
		return
	}
	var method, path, status string
	for _, f := range fields {
		switch f.Name {
		case ":method":
			method = f.Value
		case ":path":
			path = f.Value
		case ":status":
			status = f.Value
		case "content-encoding":
			s.enc = f.Value
		case "content-type":
			s.ctype = f.Value
		}
		s.msg.Headers = append(s.msg.Headers, clip(f.Name+": "+f.Value, 2000))
	}
	if s.msg.Title != "" {
		return // trailers
	}
	switch {
	case status != "":
		code, _ := strconv.Atoi(status)
		s.msg.Title = strings.TrimSpace(status + " " + http.StatusText(code))
	case method != "":
		s.msg.Title = clip(method+" "+path, 300)
	}
}

// --- bodies and other protocols ---

func addNote(m *TLSMessage, n string) {
	if m.Note != "" {
		m.Note += ", "
	}
	m.Note += n
}

func setBody(m *TLSMessage, body []byte, enc, ctype string) {
	m.BodyLen = len(body)
	if len(body) == 0 {
		return
	}
	if un, note := unpack(body, enc); note != "" {
		addNote(m, note)
		body = un
	}
	if !isText(body, ctype) {
		n := fmt.Sprintf("binär, %s Bytes", num(len(body)))
		if ctype != "" {
			n += " (" + clip(ctype, 80) + ")"
		}
		if len(body) > maxHexShown {
			n += ", Anfang"
		}
		addNote(m, n)
		m.Body, m.Hex = hex.Dump(body[:min(len(body), maxHexShown)]), true
		return
	}
	if len(body) > maxBodyShown {
		body = body[:maxBodyShown]
		addNote(m, "gekürzt")
	}
	m.Body = strings.ToValidUTF8(string(body), "�")
}

// unpack undoes gzip or deflate. The note says what happened.
func unpack(b []byte, enc string) ([]byte, string) {
	var r io.Reader
	switch e := strings.ToLower(strings.TrimSpace(enc)); e {
	case "gzip", "x-gzip":
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return b, "gzip, nicht entpackbar"
		}
		r = zr
	case "deflate":
		r = flate.NewReader(bytes.NewReader(b))
	case "", "identity":
		return b, ""
	default:
		return b, "komprimiert (" + clip(e, 20) + ")"
	}
	out, err := io.ReadAll(io.LimitReader(r, maxUnpackBody))
	if err != nil && len(out) == 0 {
		return b, enc + ", nicht entpackbar"
	}
	return out, enc + " entpackt"
}

var textTypes = []string{"text/", "json", "xml", "javascript", "x-www-form-urlencoded", "html"}

func isText(b []byte, ctype string) bool {
	ct := strings.ToLower(ctype)
	for _, t := range textTypes {
		if strings.Contains(ct, t) {
			return true
		}
	}
	sample := b[:min(len(b), 2048)]
	bad := 0
	for _, c := range sample {
		if c < 0x20 && c != '\n' && c != '\r' && c != '\t' {
			bad++
		}
	}
	return bad*20 < len(sample)
}

func textMsg(c2s bool, t float64, title string, b []byte) TLSMessage {
	m := TLSMessage{C2S: c2s, T: t, Title: title}
	setBody(&m, b, "", "")
	return m
}

// rawMsgs shows another protocol (mail, database …) as it went back and
// forth: consecutive chunks of one direction become one message.
func rawMsgs(chunks []appChunk, rel func(time.Time) float64) []TLSMessage {
	out := []TLSMessage{}
	var cur []byte
	var start time.Time
	for i, ch := range chunks {
		if cur == nil {
			start = ch.t
		}
		cur = append(cur, ch.data...)
		if i < len(chunks)-1 && chunks[i+1].c2s == ch.c2s && len(cur) <= maxBodyShown {
			continue
		}
		title := "Server"
		if ch.c2s {
			title = "Client"
		}
		out = append(out, textMsg(ch.c2s, rel(start), title, cur))
		cur = nil
		if len(out) >= maxMessages {
			break
		}
	}
	return out
}
