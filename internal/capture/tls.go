package capture

import (
	"bytes"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"time"
)

// TLSSession is one TLS connection of the capture, for the list in the UI.
type TLSSession struct {
	ID        int     `json:"id"`
	T         float64 `json:"t"` // seconds since the first packet
	Client    string  `json:"client"`
	Server    string  `json:"server"`
	SNI       string  `json:"sni,omitempty"`
	ALPN      string  `json:"alpn,omitempty"`
	Version   string  `json:"version"`
	Cipher    string  `json:"cipher"`
	Status    string  `json:"status"`
	Decrypted bool    `json:"decrypted"`
	Bytes     int     `json:"bytes"` // decrypted application data
}

// TLSSummary is what the port check shows about TLS.
type TLSSummary struct {
	Sessions  int `json:"sessions"`
	Decrypted int `json:"decrypted"`
	KeyLines  int `json:"keyLines"` // known key log secrets
	RSAKeys   int `json:"rsaKeys"`
	Embedded  int `json:"embedded"` // secrets that came with the capture file
	Dropped   int `json:"dropped"`  // connections over the limit, not kept
}

// rec is one TLS record in a stream.
type rec struct {
	off  int // of the header in the stream
	hdr  []byte
	body []byte
}

// v2Hello marks the record of an SSL 2 style ClientHello.
const v2Hello = 0x80

func records(stream []byte) (out []rec, cut bool) {
	off := 0
	if isV2Hello(stream) {
		n := int(stream[0]&0x7f)<<8 | int(stream[1])
		if 2+n > len(stream) {
			return nil, true
		}
		out = append(out, rec{off: 0, hdr: []byte{v2Hello, 3, 0, 0, 0}, body: stream[2 : 2+n]})
		off = 2 + n
	}
	for off+5 <= len(stream) {
		n := int(binary.BigEndian.Uint16(stream[off+3:]))
		if off+5+n > len(stream) {
			return out, true
		}
		out = append(out, rec{off: off, hdr: stream[off : off+5], body: stream[off+5 : off+5+n]})
		off += 5 + n
	}
	return out, false
}

// appChunk is decrypted application data of one direction.
type appChunk struct {
	c2s  bool
	t    time.Time
	data []byte
}

// tlsConn is one TLS connection: what the handshake says and what came out.
type tlsConn struct {
	id   int
	c    *conn
	recs [2][]rec // 0 client→server, 1 server→client
	cut  bool

	version    uint16
	suiteID    uint16
	cr, sr     []byte
	sidS       []byte
	sni, alpn  string
	ems, etm   bool
	hasCKE     bool
	encPMS     []byte
	transcript []byte
	firstEnc   [2]int // index of the first record after the plaintext handshake

	status    string
	decrypted bool
	app       []appChunk
	msgs      []TLSMessage // built on first view
}

// tlsState holds the TLS connections of a capture and the keys given so far.
type tlsState struct {
	mu       sync.Mutex
	conns    []*tlsConn
	keys     *Keys
	start    time.Time
	embedded int
	dropped  int
	masters  map[string][]byte // session ID → master secret, for resumed sessions
}

func newTLSState(col *collector, start time.Time, embedded []byte) *tlsState {
	st := &tlsState{keys: newKeys(), start: start, dropped: col.dropped}
	for i, c := range col.order {
		c.c2s.assemble()
		c.s2c.assemble()
		tc := &tlsConn{id: i + 1, c: c}
		var cut1, cut2 bool
		tc.recs[0], cut1 = records(c.c2s.stream)
		tc.recs[1], cut2 = records(c.s2c.stream)
		tc.cut = cut1 || cut2 || c.c2s.gap || c.s2c.gap || c.c2s.cut || c.s2c.cut
		tc.handshake()
		st.conns = append(st.conns, tc)
	}
	if len(embedded) > 0 {
		if k, err := parseKeys(embedded); err == nil {
			st.keys.merge(k)
			st.embedded, _ = k.count()
		}
	}
	st.decryptAll()
	return st
}

// --- handshake ---

// plainHandshake collects the handshake messages that travel in the clear,
// up to the first ChangeCipherSpec or encrypted record.
func plainHandshake(rs []rec) (msgs [][]byte, stop int) {
	var buf []byte
	sawHRR := false
	for stop = 0; stop < len(rs); stop++ {
		r := rs[stop]
		if r.hdr[0] == v2Hello {
			if len(r.body) > 0 {
				msgs = append(msgs, r.body) // hashed as it is, without the 2-byte header
			}
			continue
		}
		if r.hdr[0] == 20 && stop+1 < len(rs) && rs[stop+1].hdr[0] == 22 {
			next := rs[stop+1].body
			if sawHRR || (len(next) >= 4 && next[0] == 1 && 4+(int(next[1])<<16|int(next[2])<<8|int(next[3])) <= len(next)) {
				continue // TLS 1.3 middlebox compatibility CCS around HelloRetryRequest
			}
		}
		if r.hdr[0] != 22 {
			break
		}
		buf = append(buf, r.body...)
		for len(buf) >= 4 {
			n := int(buf[1])<<16 | int(buf[2])<<8 | int(buf[3])
			if 4+n > len(buf) {
				break
			}
			m := buf[:4+n]
			msgs = append(msgs, m)
			buf = buf[4+n:]
			if m[0] == 2 && isHRR(m) {
				sawHRR = true
			}
			if m[0] == 2 && !isHRR(m) && parseHello(m[4:], false).version == 0x0304 {
				return msgs, stop + 1 // TLS 1.3: all after the ServerHello is encrypted
			}
		}
	}
	return msgs, stop
}

var hrrRandom = sha256.Sum256([]byte("HelloRetryRequest"))

func isHRR(m []byte) bool { return len(m) >= 38 && bytes.Equal(m[6:38], hrrRandom[:]) }

type hello struct {
	version   uint16
	random    []byte
	sid       []byte
	suite     uint16
	sni, alpn string
	ems, etm  bool
}

// parseHello reads a ClientHello (client) or ServerHello body.
func parseHello(b []byte, client bool) (h hello) {
	if len(b) < 35 {
		return h
	}
	h.version, h.random = be16(b), b[2:34]
	b = b[34:]
	n := int(b[0])
	if 1+n > len(b) {
		return h
	}
	h.sid, b = b[1:1+n], b[1+n:]
	if client {
		if b = skipVec16(b); b == nil {
			return h
		}
		if len(b) < 1 || 1+int(b[0]) > len(b) {
			return h
		}
		b = b[1+int(b[0]):]
	} else {
		if len(b) < 3 {
			return h
		}
		h.suite, b = be16(b), b[3:]
	}
	if len(b) >= 2 && 2+int(be16(b)) <= len(b) {
		h.extensions(b[2:2+int(be16(b))], client)
	}
	return h
}

// skipVec16 skips a vector with a 2-byte length; nil when it doesn't fit.
func skipVec16(b []byte) []byte {
	if len(b) < 2 || 2+int(be16(b)) > len(b) {
		return nil
	}
	return b[2+int(be16(b)):]
}

func (h *hello) extensions(b []byte, client bool) {
	for len(b) >= 4 {
		typ, n := be16(b), int(be16(b[2:]))
		if 4+n > len(b) {
			return
		}
		v := b[4 : 4+n]
		b = b[4+n:]
		switch typ {
		case 0:
			if len(v) >= 5 && v[2] == 0 && 5+int(be16(v[3:])) <= len(v) {
				h.sni = clip(string(v[5:5+int(be16(v[3:]))]), 255)
			}
		case 16:
			h.alpn = alpnList(v)
		case 22:
			h.etm = true
		case 23:
			h.ems = true
		case 43:
			if !client && len(v) == 2 {
				h.version = be16(v)
			}
		}
	}
}

func alpnList(v []byte) string {
	if len(v) < 2 {
		return ""
	}
	var out []string
	for p := v[2:]; len(p) >= 1 && 1+int(p[0]) <= len(p); p = p[1+int(p[0]):] {
		out = append(out, string(p[1:1+int(p[0])]))
	}
	return clip(strings.Join(out, ", "), 80)
}

func (tc *tlsConn) handshake() {
	cmsgs, cstop := plainHandshake(tc.recs[0])
	smsgs, sstop := plainHandshake(tc.recs[1])
	tc.firstEnc = [2]int{cstop, sstop}
	tc.apply(cmsgs, smsgs, len(tc.recs[0]) > 0 && tc.recs[0][0].hdr[0] == v2Hello)
}

// apply takes the facts of one handshake from its messages.
func (tc *tlsConn) apply(cmsgs, smsgs [][]byte, v2 bool) {
	for i, m := range cmsgs {
		switch m[0] {
		case 1:
			if v2 && i == 0 {
				tc.cr = v2Random(m)
			} else if tc.cr == nil { // a second hello after a retry keeps the random
				ch := parseHello(m[4:], true)
				tc.cr, tc.sni, tc.alpn = ch.random, ch.sni, ch.alpn
			}
		case 16:
			tc.hasCKE = true
			if len(m) >= 6 && 6+int(be16(m[4:])) == len(m) {
				tc.encPMS = m[6:]
			} else {
				tc.encPMS = m[4:] // SSL 3 style, without length
			}
		}
	}
	for _, m := range smsgs {
		if m[0] == 2 && !isHRR(m) {
			sh := parseHello(m[4:], false)
			tc.sr, tc.sidS, tc.suiteID, tc.version = sh.random, sh.sid, sh.suite, sh.version
			tc.ems, tc.etm = sh.ems, sh.etm
			if sh.alpn != "" {
				tc.alpn = sh.alpn
			}
		}
	}
	if tc.ems {
		tc.transcript = emsTranscript(cmsgs, smsgs)
	}
}

// emsTranscript is the handshake up to the ClientKeyExchange, which the
// extended master secret hashes: ClientHello, the server's flight, then the
// client's messages up to and with the key exchange.
func emsTranscript(cmsgs, smsgs [][]byte) []byte {
	if len(cmsgs) == 0 {
		return nil
	}
	t := append([]byte{}, cmsgs[0]...)
	for _, m := range smsgs {
		t = append(t, m...)
	}
	for _, m := range cmsgs[1:] {
		t = append(t, m...)
		if m[0] == 16 {
			break
		}
	}
	return t
}

// --- decryption ---

func (st *tlsState) decryptAll() {
	st.masters = map[string][]byte{}
	for _, tc := range st.conns {
		tc.decrypt(st)
	}
}

func (tc *tlsConn) decrypt(st *tlsState) {
	tc.app, tc.msgs, tc.decrypted = nil, nil, false
	s, ok := suites[tc.suiteID]
	switch {
	case tc.sr == nil || tc.cr == nil:
		tc.status = "Handshake fehlt im Mitschnitt"
		return
	case !ok:
		tc.status = fmt.Sprintf("Cipher-Suite 0x%04x kann easyTTY nicht entschlüsseln", tc.suiteID)
		return
	case tc.version == 0x0304:
		tc.status = tc.decrypt13(st, &s)
	default:
		tc.status = tc.decrypt12(st, &s)
	}
	if tc.cut && tc.decrypted {
		tc.status += " (Mitschnitt unvollständig)"
	}
}

// master finds the TLS 1.2 master secret: key log, or the server's RSA key.
func (tc *tlsConn) master(st *tlsState, s *suite) []byte {
	if sec := st.keys.byRandom[[32]byte(tc.cr)]; sec != nil {
		if sec.master != nil {
			return sec.master
		}
		if sec.pms != nil {
			return masterFromPMS(tc.version, s, sec.pms, tc.cr, tc.sr, tc.transcript, tc.ems)
		}
	}
	if !tc.hasCKE {
		return st.masters[string(tc.sidS)] // resumed with a session ID
	}
	if len(tc.encPMS) >= 8 {
		if pms := st.keys.rsaPMS[[8]byte(tc.encPMS[:8])]; pms != nil {
			return masterFromPMS(tc.version, s, pms, tc.cr, tc.sr, tc.transcript, tc.ems)
		}
	}
	if s.rsaKx {
		for _, k := range st.keys.rsa {
			if pms := rsaPMS(k, tc.encPMS); pms != nil {
				return masterFromPMS(tc.version, s, pms, tc.cr, tc.sr, tc.transcript, tc.ems)
			}
		}
	}
	return nil
}

func rsaPMS(k *rsa.PrivateKey, enc []byte) []byte {
	if len(enc) != k.Size() {
		return nil
	}
	pms, err := rsa.DecryptPKCS1v15(nil, k, enc)
	if err != nil || len(pms) != 48 {
		return nil
	}
	return pms
}

func missingKey(s *suite) string {
	if s.rsaKx {
		return "Schlüssel fehlt: Keylog-Datei oder privater RSA-Schlüssel des Servers"
	}
	return "Schlüssel fehlt: Keylog-Datei nötig (Forward Secrecy, der Server-Schlüssel hilft hier nicht)"
}

func (tc *tlsConn) result(ok, bad int) string {
	if ok == 0 && bad > 0 {
		return "Schlüssel passt nicht"
	}
	tc.decrypted = ok > 0
	if !tc.decrypted {
		return "nichts Verschlüsseltes im Mitschnitt"
	}
	return "entschlüsselt"
}

func (tc *tlsConn) decrypt12(st *tlsState, s *suite) string {
	if tc.version < 0x0300 {
		return "SSL 2 kann easyTTY nicht entschlüsseln"
	}
	master := tc.master(st, s)
	if master == nil {
		return missingKey(s)
	}
	cc, sc, err := keys12(tc.version, s, master, tc.cr, tc.sr, tc.etm)
	if err != nil {
		return "Schlüssel unbrauchbar: " + err.Error()
	}
	ok, bad := tc.epochs(st, [2]*recCipher{cc, sc})
	status := tc.result(ok, bad)
	if tc.decrypted && len(tc.sidS) > 0 {
		st.masters[string(tc.sidS)] = master
	}
	return status
}

// dirRun is one direction's progress through its records.
type dirRun struct {
	rc  *recCipher
	pos int
	hs  []byte // encrypted handshake messages of this epoch (renegotiation)
	ccs bool   // stopped at a ChangeCipherSpec: new keys follow
}

// epochs decrypts TLS ≤ 1.2 in epochs: a renegotiation inside the encrypted
// connection brings new keys after the next ChangeCipherSpec of each side.
func (tc *tlsConn) epochs(st *tlsState, rc [2]*recCipher) (ok, bad int) {
	var runs [2]dirRun
	for d := range 2 {
		runs[d] = dirRun{rc: rc[d], pos: tc.firstEnc[d]}
		if runs[d].pos < len(tc.recs[d]) && tc.recs[d][runs[d].pos].hdr[0] == 20 {
			runs[d].pos++
		}
	}
	for range 16 { // renegotiations per connection
		for d := range 2 {
			o, b := tc.runDir(d, &runs[d])
			ok, bad = ok+o, bad+b
		}
		if !runs[0].ccs && !runs[1].ccs {
			return ok, bad
		}
		cc, sc := tc.renegotiate(st, splitMsgs(runs[0].hs), splitMsgs(runs[1].hs))
		if cc == nil {
			return ok, bad // new keys unknown: the rest stays closed
		}
		runs[0].rc, runs[1].rc = cc, sc
	}
	return ok, bad
}

func (tc *tlsConn) runDir(dir int, r *dirRun) (ok, bad int) {
	r.ccs, r.hs = false, nil
	h := tc.c.c2s
	if dir == 1 {
		h = tc.c.s2c
	}
	rs := tc.recs[dir]
	for ; r.pos < len(rs); r.pos++ {
		rec := rs[r.pos]
		if rec.hdr[0] == 20 {
			r.ccs = true
			r.pos++
			return ok, bad
		}
		typ, p, err := r.rc.open(rec.hdr, rec.body)
		if err != nil {
			bad++
			continue
		}
		ok++
		switch typ {
		case 23:
			if len(p) > 0 {
				tc.app = append(tc.app, appChunk{c2s: dir == 0, t: h.timeAt(rec.off), data: p})
			}
		case 22:
			r.hs = append(r.hs, p...)
		}
	}
	return ok, bad
}

func splitMsgs(b []byte) [][]byte {
	var out [][]byte
	for len(b) >= 4 {
		n := int(b[1])<<16 | int(b[2])<<8 | int(b[3])
		if 4+n > len(b) {
			break
		}
		out = append(out, b[:4+n])
		b = b[4+n:]
	}
	return out
}

// fromLast keeps the messages from the last one of type t on, without
// Finished and HelloRequest.
func fromLast(msgs [][]byte, t byte) [][]byte {
	start := -1
	for i, m := range msgs {
		if m[0] == t {
			start = i
		}
	}
	var out [][]byte
	for _, m := range msgs[max(start, 0):] {
		if m[0] != 20 && m[0] != 0 {
			out = append(out, m)
		}
	}
	if start < 0 {
		return nil
	}
	return out
}

// renegotiate derives the keys of a handshake that ran inside the
// encrypted connection.
func (tc *tlsConn) renegotiate(st *tlsState, cmsgs, smsgs [][]byte) (cc, sc *recCipher) {
	n := &tlsConn{c: tc.c}
	n.apply(fromLast(cmsgs, 1), fromLast(smsgs, 2), false)
	s, ok := suites[n.suiteID]
	if n.cr == nil || n.sr == nil || !ok || s.tls13 {
		return nil, nil
	}
	master := n.master(st, &s)
	if master == nil {
		return nil, nil
	}
	cc, sc, err := keys12(n.version, &s, master, n.cr, n.sr, n.etm)
	if err != nil {
		return nil, nil
	}
	if len(n.sidS) > 0 {
		st.masters[string(n.sidS)] = master
	}
	return cc, sc
}

func (tc *tlsConn) decrypt13(st *tlsState, s *suite) string {
	sec := st.keys.byRandom[[32]byte(tc.cr)]
	if sec == nil || (sec.clientApp0 == nil && sec.serverApp0 == nil) {
		return "Schlüssel fehlt: Keylog-Datei nötig (TLS 1.3)"
	}
	okC, badC := tc.openDir(0, phases13(s, sec.clientHS, sec.clientApp0))
	okS, badS := tc.openDir(1, phases13(s, sec.serverHS, sec.serverApp0))
	return tc.result(okC+okS, badC+badS)
}

func phases13(s *suite, hs, app []byte) []*recCipher {
	var out []*recCipher
	for _, secret := range [][]byte{hs, app} {
		if secret == nil {
			continue
		}
		if rc, err := keys13(s, secret); err == nil {
			out = append(out, rc)
		}
	}
	return out
}

// openDir decrypts the records of one direction after the plaintext
// handshake. phases are the keys in order (TLS 1.3: handshake, then
// application): a record the current key can't open is tried with the next.
func (tc *tlsConn) openDir(dir int, phases []*recCipher) (ok, bad int) {
	if len(phases) == 0 {
		return 0, 0
	}
	h := tc.c.c2s
	if dir == 1 {
		h = tc.c.s2c
	}
	cur := 0
	for _, r := range tc.recs[dir][tc.firstEnc[dir]:] {
		if r.hdr[0] == 20 { // ChangeCipherSpec
			continue
		}
		typ, p, err := phases[cur].open(r.hdr, r.body)
		for try := cur + 1; err != nil && try < len(phases); try++ {
			t2, p2, e2 := phases[try].open(r.hdr, r.body)
			if e2 == nil {
				cur, typ, p, err = try, t2, p2, nil
			}
		}
		if err != nil {
			bad++
			continue
		}
		ok++
		switch typ {
		case 23:
			if len(p) > 0 {
				tc.app = append(tc.app, appChunk{c2s: dir == 0, t: h.timeAt(r.off), data: p})
			}
		case 22:
			tc.innerHandshake(p, phases[cur])
		}
	}
	return ok, bad
}

// innerHandshake handles encrypted handshake messages: the ALPN choice in
// TLS 1.3, and key updates.
func (tc *tlsConn) innerHandshake(p []byte, rc *recCipher) {
	for len(p) >= 4 {
		n := int(p[1])<<16 | int(p[2])<<8 | int(p[3])
		if 4+n > len(p) {
			return
		}
		m := p[4 : 4+n]
		switch p[0] {
		case 8: // EncryptedExtensions
			if len(m) >= 2 && 2+int(be16(m)) <= len(m) {
				var h hello
				h.extensions(m[2:2+int(be16(m))], false)
				if h.alpn != "" {
					tc.alpn = h.alpn
				}
			}
		case 24: // KeyUpdate: the following records use the next key
			if rc.secret != nil {
				if next, err := rc.next(); err == nil {
					*rc = *next // starts at sequence 0
				}
			}
		}
		p = p[4+n:]
	}
}

// --- for the UI ---

var tlsVersions = map[uint16]string{0x0300: "SSL 3.0", 0x0301: "TLS 1.0", 0x0302: "TLS 1.1", 0x0303: "TLS 1.2", 0x0304: "TLS 1.3"}

func (tc *tlsConn) session(start time.Time) TLSSession {
	s := TLSSession{ID: tc.id, Client: tc.c.client.String(), Server: tc.c.server.String(), SNI: tc.sni, ALPN: tc.alpn,
		Status: tc.status, Decrypted: tc.decrypted}
	if !start.IsZero() && !tc.c.start.IsZero() {
		s.T = tc.c.start.Sub(start).Seconds()
	}
	s.Version = tlsVersions[tc.version]
	if s.Version == "" && tc.version != 0 {
		s.Version = fmt.Sprintf("0x%04x", tc.version)
	}
	if su, ok := suites[tc.suiteID]; ok {
		s.Cipher = su.name
	} else if tc.suiteID != 0 {
		s.Cipher = fmt.Sprintf("0x%04x", tc.suiteID)
	}
	for _, a := range tc.app {
		s.Bytes += len(a.data)
	}
	return s
}

func (st *tlsState) summary() TLSSummary {
	lines, rsaKeys := st.keys.count()
	sum := TLSSummary{Sessions: len(st.conns), KeyLines: lines, RSAKeys: rsaKeys, Embedded: st.embedded, Dropped: st.dropped}
	for _, tc := range st.conns {
		if tc.decrypted {
			sum.Decrypted++
		}
	}
	return sum
}

func (st *tlsState) sessions() []TLSSession {
	out := make([]TLSSession, 0, len(st.conns))
	for _, tc := range st.conns {
		out = append(out, tc.session(st.start))
	}
	return out
}

// v2Random is the client random of an SSL 2 style hello: its challenge,
// padded with zeros in front to 32 bytes.
func v2Random(m []byte) []byte {
	if len(m) < 9 {
		return nil
	}
	cs, sid, ch := int(be16(m[3:])), int(be16(m[5:])), int(be16(m[7:]))
	if ch < 16 || ch > 32 || 9+cs+sid+ch > len(m) {
		return nil
	}
	r := make([]byte, 32)
	copy(r[32-ch:], m[9+cs+sid:9+cs+sid+ch])
	return r
}
