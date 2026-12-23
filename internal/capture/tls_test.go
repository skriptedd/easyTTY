package capture

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// --- a real TLS connection, recorded as a capture ---

type wireChunk struct {
	c2s  bool
	data []byte
}

type wire struct {
	mu     sync.Mutex
	chunks []wireChunk
}

// recConn records what one side writes.
type recConn struct {
	net.Conn
	w   *wire
	c2s bool
}

func (r recConn) Write(p []byte) (int, error) {
	r.w.mu.Lock()
	r.w.chunks = append(r.w.chunks, wireChunk{r.c2s, bytes.Clone(p)})
	r.w.mu.Unlock()
	return r.Conn.Write(p)
}

var (
	testKeyOnce sync.Once
	testKey     *rsa.PrivateKey
	testCert    tls.Certificate
)

// serverCert is a throwaway self-signed certificate for lab.test.
func serverCert() (tls.Certificate, *rsa.PrivateKey) {
	testKeyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "lab.test"}, DNSNames: []string{"lab.test"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
		if err != nil {
			panic(err)
		}
		testKey, testCert = k, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}
	})
	return testCert, testKey
}

func keyPEM() []byte {
	_, k := serverCert()
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
}

// loopback is a TCP connection to ourselves: unlike net.Pipe it buffers, so
// both sides may write at once (session tickets, HTTP/2 settings).
func loopback(t *testing.T) (client, server net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	acc := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		acc <- c
	}()
	client, err = net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server = <-acc
	if server == nil {
		t.Fatal("accept failed")
	}
	for _, c := range []net.Conn{client, server} {
		c.SetDeadline(time.Now().Add(20 * time.Second))
	}
	return client, server
}

// plain is an exchange in the clear before TLS starts (STARTTLS).
type plain struct{ client, server string }

// session runs a TLS client and server over a pipe. It returns what went
// over the wire and the client's key log.
func session(t *testing.T, ccfg, scfg *tls.Config, pre *plain, client, server func(*tls.Conn)) (*wire, []byte) {
	t.Helper()
	var keylog bytes.Buffer
	ccfg.KeyLogWriter, ccfg.InsecureSkipVerify = &keylog, true
	if ccfg.ServerName == "" {
		ccfg.ServerName = "lab.test"
	}
	cert, _ := serverCert()
	scfg.Certificates = []tls.Certificate{cert}
	w := &wire{}
	a, b := loopback(t)
	cs, ss := recConn{a, w, true}, recConn{b, w, false}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ss.Close()
		if pre != nil {
			io.ReadFull(ss, make([]byte, len(pre.client)))
			io.WriteString(ss, pre.server)
		}
		tc := tls.Server(ss, scfg)
		if tc.Handshake() == nil {
			server(tc)
		}
	}()
	if pre != nil {
		io.WriteString(cs, pre.client)
		io.ReadFull(cs, make([]byte, len(pre.server)))
	}
	tc := tls.Client(cs, ccfg)
	if err := tc.Handshake(); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	client(tc)
	cs.Close()
	<-done
	return w, keylog.Bytes()
}

const okBody = "alles gut"

// httpPair: one GET, one answer, then the server closes.
func httpPair() (client, server func(*tls.Conn)) {
	client = func(c *tls.Conn) {
		io.WriteString(c, "GET /status HTTP/1.1\r\nHost: lab.test\r\n\r\n")
		io.ReadAll(c)
	}
	server = func(c *tls.Conn) {
		c.Read(make([]byte, 4096))
		io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: "+strconv.Itoa(len(okBody))+"\r\n\r\n"+okBody)
		c.Close()
	}
	return client, server
}

// tcpFrames turns the recorded wire into TCP frames after a handshake.
// With shuffle one segment comes twice and two swap places.
func tcpFrames(w *wire, shuffle bool) [][]byte {
	cli, srv := ipb(192, 0, 2, 10), ipb(198, 51, 100, 20)
	cseq, sseq := uint32(1000), uint32(5000)
	frames := [][]byte{
		tcpFrame(cli, srv, tcpPkt(50000, 443, cseq, 0x02, nil)),
		tcpFrame(srv, cli, tcpPkt(443, 50000, sseq, 0x12, nil)),
	}
	cseq++
	sseq++
	for _, ch := range w.chunks {
		for p := ch.data; len(p) > 0; {
			n := min(len(p), 1200)
			if ch.c2s {
				frames = append(frames, tcpFrame(cli, srv, tcpPkt(50000, 443, cseq, 0x18, p[:n])))
				cseq += uint32(n)
			} else {
				frames = append(frames, tcpFrame(srv, cli, tcpPkt(443, 50000, sseq, 0x18, p[:n])))
				sseq += uint32(n)
			}
			p = p[n:]
		}
	}
	if shuffle && len(frames) > 7 {
		frames = append(frames[:5], append([][]byte{frames[4]}, frames[5:]...)...) // a retransmission
		frames[6], frames[7] = frames[7], frames[6]                                // out of order
	}
	return frames
}

func openTLS(t *testing.T, path string, keys []byte) (*Capture, TLSSession) {
	t.Helper()
	c := open(t, path)
	t.Cleanup(c.Close)
	if keys != nil {
		if _, err := c.LoadKeys(keys); err != nil {
			t.Fatalf("LoadKeys: %v", err)
		}
	}
	s := c.TLSSessions()
	if len(s) != 1 {
		t.Fatalf("%d TLS sessions, want 1", len(s))
	}
	return c, s[0]
}

func wantHTTP(t *testing.T, c *Capture, s TLSSession) {
	t.Helper()
	if !s.Decrypted {
		t.Fatalf("not decrypted: %+v", s)
	}
	msgs, err := c.TLSMessages(s.ID)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("messages %+v, %v", msgs, err)
	}
	if !msgs[0].C2S || msgs[0].Title != "GET /status HTTP/1.1" || msgs[1].C2S || msgs[1].Title != "HTTP/1.1 200 OK" || msgs[1].Body != okBody {
		t.Errorf("messages %+v", msgs)
	}
}

func TestDecryptTLS13(t *testing.T) {
	cl, sv := httpPair()
	w, keylog := session(t, &tls.Config{}, &tls.Config{}, nil, cl, sv)
	path := writeTimed(t, tcpFrames(w, true), time.Millisecond)

	c, s := openTLS(t, path, nil)
	if s.Decrypted || !strings.Contains(s.Status, "Keylog") || s.Version != "TLS 1.3" || s.SNI != "lab.test" {
		t.Errorf("without keys: %+v", s)
	}
	if _, err := c.TLSMessages(s.ID); err == nil {
		t.Error("messages of a closed session")
	}
	c, s = openTLS(t, path, keylog)
	wantHTTP(t, c, s)
	if c.Report.TLS.Decrypted != 1 || c.Report.TLS.KeyLines != 1 {
		t.Errorf("summary %+v", c.Report.TLS)
	}
}

// Every TLS 1.2 cipher family, with the key log.
func TestDecryptTLS12Suites(t *testing.T) {
	for _, id := range []uint16{0xc02f, 0xc030, 0xcca8, 0xc013, 0xc014, 0xc027, 0xc012} {
		t.Run(suites[id].name, func(t *testing.T) {
			cl, sv := httpPair()
			cfg := &tls.Config{MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{id}}
			w, keylog := session(t, cfg, &tls.Config{MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{id}}, nil, cl, sv)
			c, s := openTLS(t, writeTimed(t, tcpFrames(w, true), time.Millisecond), keylog)
			if s.Cipher != suites[id].name || s.Version != "TLS 1.2" {
				t.Errorf("session %+v", s)
			}
			wantHTTP(t, c, s)
		})
	}
}

// RSA key exchange opens with the server's private key alone, also with the
// extended master secret (TLS 1.2) and in TLS 1.0 with chained CBC IVs.
func TestDecryptWithServerKey(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version uint16
		suite   uint16
	}{{"TLS12-GCM", tls.VersionTLS12, 0x009c}, {"TLS12-CBC", tls.VersionTLS12, 0x002f}, {"TLS10-CBC", tls.VersionTLS10, 0x0035}} {
		t.Run(tc.name, func(t *testing.T) {
			cl, sv := httpPair()
			cfg := func() *tls.Config {
				return &tls.Config{MinVersion: tc.version, MaxVersion: tc.version, CipherSuites: []uint16{tc.suite}}
			}
			w, _ := session(t, cfg(), cfg(), nil, cl, sv)
			path := writeTimed(t, tcpFrames(w, false), time.Millisecond)
			c, s := openTLS(t, path, keyPEM())
			wantHTTP(t, c, s)

			other, err := rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				t.Fatal(err)
			}
			wrong := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(other)})
			if _, s := openTLS(t, path, wrong); s.Decrypted || !strings.Contains(s.Status, "Schlüssel fehlt") {
				t.Errorf("wrong key: %+v", s)
			}
		})
	}
}

func TestWrongKeyLog(t *testing.T) {
	cl, sv := httpPair()
	cfg := &tls.Config{MaxVersion: tls.VersionTLS12}
	w, keylog := session(t, cfg, &tls.Config{}, nil, cl, sv)
	f := strings.Fields(string(keylog))
	bad := f[0] + " " + f[1] + " " + strings.Repeat("ab", 48) + "\n"
	if _, s := openTLS(t, writeTimed(t, tcpFrames(w, false), time.Millisecond), []byte(bad)); s.Decrypted || s.Status != "Schlüssel passt nicht" {
		t.Errorf("wrong master: %+v", s)
	}
}

// STARTTLS: TLS begins after a plaintext exchange.
func TestDecryptStartTLS(t *testing.T) {
	client := func(c *tls.Conn) {
		io.WriteString(c, "EHLO lab.test\r\n")
		io.ReadAll(c)
	}
	server := func(c *tls.Conn) {
		c.Read(make([]byte, 1024))
		io.WriteString(c, "250 lab.test\r\n")
		c.Close()
	}
	w, keylog := session(t, &tls.Config{}, &tls.Config{}, &plain{"STARTTLS\r\n", "220 Ready\r\n"}, client, server)
	c, s := openTLS(t, writeTimed(t, tcpFrames(w, true), time.Millisecond), keylog)
	msgs, err := c.TLSMessages(s.ID)
	if err != nil || len(msgs) != 2 || msgs[0].Title != "Client" || msgs[0].Body != "EHLO lab.test\r\n" || msgs[1].Body != "250 lab.test\r\n" {
		t.Errorf("STARTTLS %+v %v", msgs, err)
	}
}

// HTTP/2 with HPACK headers and a gzip body.
func TestDecryptHTTP2(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	io.WriteString(zw, `{"ok":true}`)
	zw.Close()
	client := func(c *tls.Conn) {
		io.WriteString(c, h2Preface)
		fr := http2.NewFramer(c, c)
		fr.WriteSettings()
		var hb bytes.Buffer
		enc := hpack.NewEncoder(&hb)
		for _, f := range [][2]string{{":method", "GET"}, {":path", "/api"}, {":scheme", "https"}, {":authority", "lab.test"}} {
			enc.WriteField(hpack.HeaderField{Name: f[0], Value: f[1]})
		}
		fr.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: hb.Bytes(), EndHeaders: true, EndStream: true})
		io.ReadAll(c)
	}
	server := func(c *tls.Conn) {
		io.ReadFull(c, make([]byte, len(h2Preface)))
		fr := http2.NewFramer(c, c)
		for { // like a real server: answer after the request
			f, err := fr.ReadFrame()
			if err != nil {
				return
			}
			if _, ok := f.(*http2.HeadersFrame); ok {
				break
			}
		}
		fr.WriteSettings()
		var hb bytes.Buffer
		enc := hpack.NewEncoder(&hb)
		for _, f := range [][2]string{{":status", "200"}, {"content-type", "application/json"}, {"content-encoding", "gzip"}} {
			enc.WriteField(hpack.HeaderField{Name: f[0], Value: f[1]})
		}
		fr.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: hb.Bytes(), EndHeaders: true})
		fr.WriteData(1, true, gz.Bytes())
		time.Sleep(20 * time.Millisecond) // let the client read before the close
		c.Close()
	}
	w, keylog := session(t, &tls.Config{NextProtos: []string{"h2"}}, &tls.Config{NextProtos: []string{"h2"}}, nil, client, server)
	c, s := openTLS(t, writeTimed(t, tcpFrames(w, false), time.Millisecond), keylog)
	if s.ALPN != "h2" {
		t.Errorf("ALPN %q", s.ALPN)
	}
	msgs, err := c.TLSMessages(s.ID)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("messages %+v %v", msgs, err)
	}
	if msgs[0].Title != "GET /api" || msgs[0].Stream != 1 || msgs[1].Title != "200 OK" || msgs[1].Body != `{"ok":true}` || !strings.Contains(msgs[1].Note, "gzip entpackt") {
		t.Errorf("h2 %+v", msgs)
	}
}

// A pcapng that carries its key log (decryption secrets block) opens
// without a key file.
func TestEmbeddedKeys(t *testing.T) {
	cl, sv := httpPair()
	w, keylog := session(t, &tls.Config{}, &tls.Config{}, nil, cl, sv)
	frames := tcpFrames(w, false)
	path := writePcapng(t, frames)
	raw := mustRead(t, path)
	dsb := cat(u32(0x544c534b), u32(len(keylog)), keylog)
	for len(dsb)%4 != 0 {
		dsb = append(dsb, 0)
	}
	block := cat(u32(10), u32(12+len(dsb)), dsb, u32(12+len(dsb)))
	shbLen := int(be32(raw[4:]))
	idbLen := int(be32(raw[shbLen+4:]))
	at := shbLen + idbLen
	path = writeFile(t, "dsb.pcapng", cat(raw[:at], block, raw[at:]))
	c, s := openTLS(t, path, nil)
	if c.Report.TLS.Embedded != 1 {
		t.Errorf("summary %+v", c.Report.TLS)
	}
	wantHTTP(t, c, s)
}

func TestParseKeys(t *testing.T) {
	if _, err := parseKeys([]byte("nothing here")); err == nil {
		t.Error("junk accepted")
	}
	enc := pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte{1, 2, 3}})
	if _, err := parseKeys(enc); err == nil || !strings.Contains(err.Error(), "Passwort") {
		t.Errorf("encrypted key: %v", err)
	}
	_, k := serverCert()
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := parseKeys(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil || len(keys.rsa) != 1 {
		t.Errorf("PKCS#8: %v", err)
	}
	log := "# comment\nCLIENT_RANDOM " + strings.Repeat("01", 32) + " " + strings.Repeat("02", 48) + "\n" +
		"SERVER_TRAFFIC_SECRET_0 " + strings.Repeat("03", 32) + " " + strings.Repeat("04", 32) + "\n" +
		"RSA " + strings.Repeat("05", 8) + " " + strings.Repeat("06", 48) + "\nCLIENT_RANDOM zz zz\n"
	keys, err = parseKeys([]byte(log))
	if lines, _ := keys.count(); err != nil || lines != 3 {
		t.Errorf("key log: %d lines, %v", lines, err)
	}
}

func TestDechunkUsedPastBufioSize(t *testing.T) {
	chunk := "5\r\nhello\r\n0\r\n\r\n"
	rest := strings.Repeat("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n", 150) // > 4096 bytes
	body, used := dechunk([]byte(chunk + rest))
	if string(body) != "hello" {
		t.Fatalf("body = %q, want hello", body)
	}
	if used != len(chunk) {
		t.Fatalf("used = %d, want %d (len(b)=%d)", used, len(chunk), len(chunk)+len(rest))
	}
}

func writeFile(t *testing.T, name string, b []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Hostile streams must never crash the TLS, HTTP/1 or HTTP/2 readers.
func FuzzTLSStreams(f *testing.F) {
	ch := cat([]byte{22, 3, 1}, u16(45), []byte{1, 0, 0, 41, 3, 3}, make([]byte, 32), []byte{0, 0, 2, 0x13, 0x01, 1, 0})
	sh := cat([]byte{22, 3, 3}, u16(46), []byte{2, 0, 0, 42, 3, 3}, make([]byte, 32), []byte{0, 0x13, 0x01, 0, 0, 0})
	f.Add(ch, sh)
	f.Add([]byte("GET / HTTP/1.1\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhallo\r\n0\r\n\r\n"), []byte(h2Preface+"\x00\x00\x00\x04\x00\x00\x00\x00\x00"))
	f.Add([]byte{0x80, 0x2e, 1, 3, 0, 0, 3, 0, 0, 0, 16}, []byte{23, 3, 3, 0, 1, 0})
	f.Fuzz(func(t *testing.T, c2s, s2c []byte) {
		c := &conn{c2s: &half{stream: c2s, started: true}, s2c: &half{stream: s2c, started: true}}
		tc := &tlsConn{id: 1, c: c}
		tc.recs[0], _ = records(c2s)
		tc.recs[1], _ = records(s2c)
		tc.handshake()
		st := &tlsState{keys: newKeys(), conns: []*tlsConn{tc}}
		if len(tc.cr) == 32 {
			z := func(n int) []byte { return make([]byte, n) }
			st.keys.byRandom[[32]byte(tc.cr)] = &secrets{master: z(48), clientHS: z(32), serverHS: z(32), clientApp0: z(32), serverApp0: z(32)}
		}
		st.decryptAll()
		tc.app = append(tc.app, appChunk{c2s: true, data: c2s}, appChunk{data: s2c})
		tc.messages(time.Time{})
		tc.alpn = "h2"
		tc.messages(time.Time{})
		rawMsgs(tc.app, func(time.Time) float64 { return 0 })
		parseKeys(append(c2s, s2c...))
	})
}
