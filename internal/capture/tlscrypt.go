package capture

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"hash"

	"golang.org/x/crypto/chacha20poly1305"
)

type cipherKind int

const (
	kindGCM cipherKind = iota
	kindChaCha
	kindCBC
	kindRC4
)

// suite is what decryption needs to know of a cipher suite.
type suite struct {
	name   string
	rsaKx  bool // RSA key exchange: a server key can open it
	kind   cipherKind
	keyLen int
	ivLen  int // from the key block
	mac    func() hash.Hash
	macLen int
	sha384 bool // PRF / transcript hash is SHA-384
	des    bool // 3DES instead of AES (CBC)
	tls13  bool
}

func cbcSuite(name string, rsaKx bool, keyLen int, mac func() hash.Hash, macLen int, sha384 bool) suite {
	return suite{name: name, rsaKx: rsaKx, kind: kindCBC, keyLen: keyLen, ivLen: 16, mac: mac, macLen: macLen, sha384: sha384}
}

func gcmSuite(name string, rsaKx bool, keyLen int, sha384 bool) suite {
	return suite{name: name, rsaKx: rsaKx, kind: kindGCM, keyLen: keyLen, ivLen: 4, sha384: sha384}
}

func desSuite(name string, rsaKx bool) suite {
	return suite{name: name, rsaKx: rsaKx, kind: kindCBC, keyLen: 24, ivLen: 8, mac: sha1.New, macLen: 20, des: true}
}

func singleDES(name string, rsaKx bool) suite {
	s := desSuite(name, rsaKx)
	s.keyLen = 8
	return s
}

func rc4Suite(name string, rsaKx bool, mac func() hash.Hash, macLen int) suite {
	return suite{name: name, rsaKx: rsaKx, kind: kindRC4, keyLen: 16, mac: mac, macLen: macLen}
}

func chachaSuite(name string) suite {
	return suite{name: name, kind: kindChaCha, keyLen: 32, ivLen: 12}
}

// suites are the cipher suites easyTTY can decrypt, by IANA number.
var suites = map[uint16]suite{
	0x0004: rc4Suite("RSA_WITH_RC4_128_MD5", true, md5.New, 16),
	0x0005: rc4Suite("RSA_WITH_RC4_128_SHA", true, sha1.New, 20),
	0x000a: desSuite("RSA_WITH_3DES_EDE_CBC_SHA", true),
	0x002f: cbcSuite("RSA_WITH_AES_128_CBC_SHA", true, 16, sha1.New, 20, false),
	0x0035: cbcSuite("RSA_WITH_AES_256_CBC_SHA", true, 32, sha1.New, 20, false),
	0x003c: cbcSuite("RSA_WITH_AES_128_CBC_SHA256", true, 16, sha256.New, 32, false),
	0x003d: cbcSuite("RSA_WITH_AES_256_CBC_SHA256", true, 32, sha256.New, 32, false),
	0x009c: gcmSuite("RSA_WITH_AES_128_GCM_SHA256", true, 16, false),
	0x009d: gcmSuite("RSA_WITH_AES_256_GCM_SHA384", true, 32, true),
	0x0016: desSuite("DHE_RSA_WITH_3DES_EDE_CBC_SHA", false),
	0x0033: cbcSuite("DHE_RSA_WITH_AES_128_CBC_SHA", false, 16, sha1.New, 20, false),
	0x0039: cbcSuite("DHE_RSA_WITH_AES_256_CBC_SHA", false, 32, sha1.New, 20, false),
	0x0067: cbcSuite("DHE_RSA_WITH_AES_128_CBC_SHA256", false, 16, sha256.New, 32, false),
	0x006b: cbcSuite("DHE_RSA_WITH_AES_256_CBC_SHA256", false, 32, sha256.New, 32, false),
	0x009e: gcmSuite("DHE_RSA_WITH_AES_128_GCM_SHA256", false, 16, false),
	0x009f: gcmSuite("DHE_RSA_WITH_AES_256_GCM_SHA384", false, 32, true),
	0xc007: rc4Suite("ECDHE_ECDSA_WITH_RC4_128_SHA", false, sha1.New, 20),
	0xc008: desSuite("ECDHE_ECDSA_WITH_3DES_EDE_CBC_SHA", false),
	0xc009: cbcSuite("ECDHE_ECDSA_WITH_AES_128_CBC_SHA", false, 16, sha1.New, 20, false),
	0xc00a: cbcSuite("ECDHE_ECDSA_WITH_AES_256_CBC_SHA", false, 32, sha1.New, 20, false),
	0xc011: rc4Suite("ECDHE_RSA_WITH_RC4_128_SHA", false, sha1.New, 20),
	0xc012: desSuite("ECDHE_RSA_WITH_3DES_EDE_CBC_SHA", false),
	0xc013: cbcSuite("ECDHE_RSA_WITH_AES_128_CBC_SHA", false, 16, sha1.New, 20, false),
	0xc014: cbcSuite("ECDHE_RSA_WITH_AES_256_CBC_SHA", false, 32, sha1.New, 20, false),
	0xc023: cbcSuite("ECDHE_ECDSA_WITH_AES_128_CBC_SHA256", false, 16, sha256.New, 32, false),
	0xc024: cbcSuite("ECDHE_ECDSA_WITH_AES_256_CBC_SHA384", false, 32, sha512.New384, 48, true),
	0xc027: cbcSuite("ECDHE_RSA_WITH_AES_128_CBC_SHA256", false, 16, sha256.New, 32, false),
	0xc028: cbcSuite("ECDHE_RSA_WITH_AES_256_CBC_SHA384", false, 32, sha512.New384, 48, true),
	0xc02b: gcmSuite("ECDHE_ECDSA_WITH_AES_128_GCM_SHA256", false, 16, false),
	0xc02c: gcmSuite("ECDHE_ECDSA_WITH_AES_256_GCM_SHA384", false, 32, true),
	0xc02f: gcmSuite("ECDHE_RSA_WITH_AES_128_GCM_SHA256", false, 16, false),
	0xc030: gcmSuite("ECDHE_RSA_WITH_AES_256_GCM_SHA384", false, 32, true),
	0xcca8: chachaSuite("ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256"),
	0xcca9: chachaSuite("ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256"),
	0xccaa: chachaSuite("DHE_RSA_WITH_CHACHA20_POLY1305_SHA256"),
	0x0013: desSuite("DHE_DSS_WITH_3DES_EDE_CBC_SHA", false),
	0x0032: cbcSuite("DHE_DSS_WITH_AES_128_CBC_SHA", false, 16, sha1.New, 20, false),
	0x0038: cbcSuite("DHE_DSS_WITH_AES_256_CBC_SHA", false, 32, sha1.New, 20, false),
	0x0040: cbcSuite("DHE_DSS_WITH_AES_128_CBC_SHA256", false, 16, sha256.New, 32, false),
	0x006a: cbcSuite("DHE_DSS_WITH_AES_256_CBC_SHA256", false, 32, sha256.New, 32, false),
	0x00a2: gcmSuite("DHE_DSS_WITH_AES_128_GCM_SHA256", false, 16, false),
	0x00a3: gcmSuite("DHE_DSS_WITH_AES_256_GCM_SHA384", false, 32, true),
	0xc002: rc4Suite("ECDH_ECDSA_WITH_RC4_128_SHA", false, sha1.New, 20),
	0xc003: desSuite("ECDH_ECDSA_WITH_3DES_EDE_CBC_SHA", false),
	0xc004: cbcSuite("ECDH_ECDSA_WITH_AES_128_CBC_SHA", false, 16, sha1.New, 20, false),
	0xc005: cbcSuite("ECDH_ECDSA_WITH_AES_256_CBC_SHA", false, 32, sha1.New, 20, false),
	0xc00c: rc4Suite("ECDH_RSA_WITH_RC4_128_SHA", false, sha1.New, 20),
	0xc00d: desSuite("ECDH_RSA_WITH_3DES_EDE_CBC_SHA", false),
	0xc00e: cbcSuite("ECDH_RSA_WITH_AES_128_CBC_SHA", false, 16, sha1.New, 20, false),
	0xc00f: cbcSuite("ECDH_RSA_WITH_AES_256_CBC_SHA", false, 32, sha1.New, 20, false),
	0xc025: cbcSuite("ECDH_ECDSA_WITH_AES_128_CBC_SHA256", false, 16, sha256.New, 32, false),
	0xc026: cbcSuite("ECDH_ECDSA_WITH_AES_256_CBC_SHA384", false, 32, sha512.New384, 48, true),
	0xc029: cbcSuite("ECDH_RSA_WITH_AES_128_CBC_SHA256", false, 16, sha256.New, 32, false),
	0xc02a: cbcSuite("ECDH_RSA_WITH_AES_256_CBC_SHA384", false, 32, sha512.New384, 48, true),
	0xc02d: gcmSuite("ECDH_ECDSA_WITH_AES_128_GCM_SHA256", false, 16, false),
	0xc02e: gcmSuite("ECDH_ECDSA_WITH_AES_256_GCM_SHA384", false, 32, true),
	0xc031: gcmSuite("ECDH_RSA_WITH_AES_128_GCM_SHA256", false, 16, false),
	0xc032: gcmSuite("ECDH_RSA_WITH_AES_256_GCM_SHA384", false, 32, true),
	0x0009: singleDES("RSA_WITH_DES_CBC_SHA", true),
	0x0012: singleDES("DHE_DSS_WITH_DES_CBC_SHA", false),
	0x0015: singleDES("DHE_RSA_WITH_DES_CBC_SHA", false),
	0x1301: {name: "AES_128_GCM_SHA256", kind: kindGCM, keyLen: 16, ivLen: 12, tls13: true},
	0x1302: {name: "AES_256_GCM_SHA384", kind: kindGCM, keyLen: 32, ivLen: 12, sha384: true, tls13: true},
	0x1303: {name: "CHACHA20_POLY1305_SHA256", kind: kindChaCha, keyLen: 32, ivLen: 12, tls13: true},
}

var errMAC = errors.New("Prüfsumme falsch: falscher Schlüssel")

func (s *suite) hash() func() hash.Hash {
	if s.sha384 {
		return sha512.New384
	}
	return sha256.New
}

// --- TLS 1.0–1.2 key schedule ---

func pHash(h func() hash.Hash, secret, seed []byte, n int) []byte {
	out := make([]byte, 0, n+64)
	mac := hmac.New(h, secret)
	mac.Write(seed)
	a := mac.Sum(nil)
	for len(out) < n {
		mac.Reset()
		mac.Write(a)
		mac.Write(seed)
		out = mac.Sum(out)
		mac.Reset()
		mac.Write(a)
		a = mac.Sum(nil)
	}
	return out[:n]
}

func prf(version uint16, s *suite, secret []byte, label string, seed []byte, n int) []byte {
	if version == 0x0300 {
		return ssl3Derive(secret, seed, n) // SSL 3.0 has no labels
	}
	ls := append([]byte(label), seed...)
	if version >= 0x0303 {
		return pHash(s.hash(), secret, ls, n)
	}
	half := (len(secret) + 1) / 2
	a := pHash(md5.New, secret[:half], ls, n)
	b := pHash(sha1.New, secret[len(secret)-half:], ls, n)
	for i := range a {
		a[i] ^= b[i]
	}
	return a
}

// sessionHash is the transcript hash for the extended master secret.
func sessionHash(version uint16, s *suite, transcript []byte) []byte {
	if version >= 0x0303 {
		h := s.hash()()
		h.Write(transcript)
		return h.Sum(nil)
	}
	m, x := md5.Sum(transcript), sha1.Sum(transcript)
	return append(m[:], x[:]...)
}

func masterFromPMS(version uint16, s *suite, pms, cr, sr, transcript []byte, ems bool) []byte {
	if ems {
		return prf(version, s, pms, "extended master secret", sessionHash(version, s, transcript), 48)
	}
	return prf(version, s, pms, "master secret", append(append([]byte{}, cr...), sr...), 48)
}

// keys12 derives both directions' record ciphers from the master secret.
func keys12(version uint16, s *suite, master, cr, sr []byte, etm bool) (client, server *recCipher, err error) {
	n := 2*s.macLen + 2*s.keyLen + 2*s.ivLen
	kb := prf(version, s, master, "key expansion", append(append([]byte{}, sr...), cr...), n)
	take := func(k int) []byte { v := kb[:k]; kb = kb[k:]; return v }
	cMac, sMac := take(s.macLen), take(s.macLen)
	cKey, sKey := take(s.keyLen), take(s.keyLen)
	cIV, sIV := take(s.ivLen), take(s.ivLen)
	if client, err = newRecCipher(s, cKey, cIV, cMac, etm); err != nil {
		return nil, nil, err
	}
	server, err = newRecCipher(s, sKey, sIV, sMac, etm)
	if err == nil && version == 0x0300 {
		client.ssl3, server.ssl3 = true, true
	}
	return client, server, err
}

// --- TLS 1.3 key schedule ---

func expandLabel(h func() hash.Hash, secret []byte, label string, n int) ([]byte, error) {
	full := "tls13 " + label
	info := binary.BigEndian.AppendUint16(nil, uint16(n))
	info = append(info, byte(len(full)))
	info = append(info, full...)
	info = append(info, 0) // empty context
	return hkdf.Expand(h, secret, string(info), n)
}

func keys13(s *suite, secret []byte) (*recCipher, error) {
	h := s.hash()
	key, err := expandLabel(h, secret, "key", s.keyLen)
	if err != nil {
		return nil, err
	}
	iv, err := expandLabel(h, secret, "iv", 12)
	if err != nil {
		return nil, err
	}
	rc, err := newRecCipher(s, key, iv, nil, false)
	if err != nil {
		return nil, err
	}
	rc.secret = secret
	return rc, nil
}

// next is the key after a KeyUpdate.
func (rc *recCipher) next() (*recCipher, error) {
	sec, err := expandLabel(rc.s.hash(), rc.secret, "traffic upd", len(rc.secret))
	if err != nil {
		return nil, err
	}
	return keys13(rc.s, sec)
}

// --- records ---

// recCipher opens the records of one direction.
type recCipher struct {
	s      *suite
	iv     []byte
	macKey []byte
	aead   cipher.AEAD
	block  cipher.Block
	stream cipher.Stream
	seq    uint64
	etm    bool // encrypt-then-MAC (RFC 7366)
	ssl3   bool
	secret []byte // TLS 1.3 traffic secret, for key updates
}

func newRecCipher(s *suite, key, iv, macKey []byte, etm bool) (*recCipher, error) {
	rc := &recCipher{s: s, iv: append([]byte{}, iv...), macKey: macKey, etm: etm}
	var err error
	switch s.kind {
	case kindGCM:
		var b cipher.Block
		if b, err = aes.NewCipher(key); err == nil {
			rc.aead, err = cipher.NewGCM(b)
		}
	case kindChaCha:
		rc.aead, err = chacha20poly1305.New(key)
	case kindCBC:
		switch {
		case s.des && len(key) == 8:
			rc.block, err = des.NewCipher(key)
		case s.des:
			rc.block, err = des.NewTripleDESCipher(key)
		default:
			rc.block, err = aes.NewCipher(key)
		}
	case kindRC4:
		rc.stream, err = rc4.NewCipher(key)
	}
	if err != nil {
		return nil, err
	}
	return rc, nil
}

func (rc *recCipher) seqBytes() []byte { return binary.BigEndian.AppendUint64(nil, rc.seq) }

// nonceXOR is iv with the sequence number xored into its last 8 bytes.
func (rc *recCipher) nonceXOR() []byte {
	n := append([]byte{}, rc.iv...)
	seq := rc.seqBytes()
	for i := range 8 {
		n[len(n)-8+i] ^= seq[i]
	}
	return n
}

func (rc *recCipher) aad(typ byte, ver uint16, n int) []byte {
	a := append(rc.seqBytes(), typ)
	a = binary.BigEndian.AppendUint16(a, ver)
	return binary.BigEndian.AppendUint16(a, uint16(n))
}

// open decrypts one record body. hdr is the 5-byte record header.
// It returns the inner content type (TLS 1.3 hides it) and the plaintext.
func (rc *recCipher) open(hdr, body []byte) (byte, []byte, error) {
	typ, ver := hdr[0], binary.BigEndian.Uint16(hdr[1:])
	if rc.s.tls13 {
		inner, p, err := rc.open13(hdr, body)
		if err == nil {
			rc.seq++
		}
		return inner, p, err
	}
	defer func() { rc.seq++ }()
	switch {
	case rc.aead != nil:
		p, err := rc.openAEAD12(typ, ver, body)
		return typ, p, err
	case rc.block != nil:
		p, err := rc.openCBC(typ, ver, body)
		return typ, p, err
	}
	data := make([]byte, len(body))
	rc.stream.XORKeyStream(data, body)
	p, err := rc.checkMAC(typ, ver, data)
	return typ, p, err
}

func (rc *recCipher) open13(hdr, body []byte) (byte, []byte, error) {
	p, err := rc.aead.Open(nil, rc.nonceXOR(), body, hdr)
	if err != nil {
		return 0, nil, errMAC
	}
	i := len(p) - 1
	for i >= 0 && p[i] == 0 {
		i--
	}
	if i < 0 {
		return 0, nil, errors.New("leerer Datensatz")
	}
	return p[i], p[:i], nil
}

func (rc *recCipher) openAEAD12(typ byte, ver uint16, body []byte) ([]byte, error) {
	var nonce, ct []byte
	if rc.s.kind == kindGCM {
		if len(body) < 8+rc.aead.Overhead() {
			return nil, errors.New("Datensatz zu kurz")
		}
		nonce, ct = append(append([]byte{}, rc.iv...), body[:8]...), body[8:]
	} else {
		if len(body) < rc.aead.Overhead() {
			return nil, errors.New("Datensatz zu kurz")
		}
		nonce, ct = rc.nonceXOR(), body
	}
	p, err := rc.aead.Open(nil, nonce, ct, rc.aad(typ, ver, len(ct)-rc.aead.Overhead()))
	if err != nil {
		return nil, errMAC
	}
	return p, nil
}

func (rc *recCipher) openCBC(typ byte, ver uint16, body []byte) ([]byte, error) {
	bs := rc.block.BlockSize()
	if rc.etm {
		if len(body) < rc.s.macLen {
			return nil, errors.New("Datensatz zu kurz")
		}
		ct, tag := body[:len(body)-rc.s.macLen], body[len(body)-rc.s.macLen:]
		if !hmac.Equal(rc.mac(typ, ver, ct), tag) {
			return nil, errMAC
		}
		body = ct
	}
	iv := rc.iv
	if ver >= 0x0302 { // TLS 1.1+: explicit IV per record
		if len(body) < bs {
			return nil, errors.New("Datensatz zu kurz")
		}
		iv, body = body[:bs], body[bs:]
	}
	if len(body) == 0 || len(body)%bs != 0 {
		return nil, errors.New("Datensatz passt nicht zur Blockgröße")
	}
	p := make([]byte, len(body))
	cipher.NewCBCDecrypter(rc.block, iv).CryptBlocks(p, body)
	if ver < 0x0302 { // TLS 1.0: the next IV is this record's last block
		rc.iv = append(rc.iv[:0], body[len(body)-bs:]...)
	}
	pad := int(p[len(p)-1])
	if pad+1 > len(p) || (rc.ssl3 && pad >= bs) {
		return nil, errMAC
	}
	for _, b := range p[len(p)-pad-1:] {
		if int(b) != pad && !rc.ssl3 { // SSL 3.0 padding bytes are arbitrary
			return nil, errMAC
		}
	}
	p = p[:len(p)-pad-1]
	if rc.etm {
		return p, nil
	}
	return rc.checkMAC(typ, ver, p)
}

func (rc *recCipher) mac(typ byte, ver uint16, data []byte) []byte {
	if rc.ssl3 {
		return ssl3MAC(rc.s.mac, rc.macKey, rc.seqBytes(), typ, data)
	}
	m := hmac.New(rc.s.mac, rc.macKey)
	m.Write(rc.aad(typ, ver, len(data)))
	m.Write(data)
	return m.Sum(nil)
}

func (rc *recCipher) checkMAC(typ byte, ver uint16, p []byte) ([]byte, error) {
	if len(p) < rc.s.macLen {
		return nil, errMAC
	}
	data, tag := p[:len(p)-rc.s.macLen], p[len(p)-rc.s.macLen:]
	if !hmac.Equal(rc.mac(typ, ver, data), tag) {
		return nil, errMAC
	}
	return data, nil
}
