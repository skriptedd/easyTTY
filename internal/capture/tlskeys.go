package capture

import (
	"bufio"
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// maxKeyFile is the largest key log or key file we read.
const maxKeyFile = 32 << 20

// secrets of one TLS connection from a key log, found by its client random.
type secrets struct {
	master                 []byte // TLS 1.2 and older (CLIENT_RANDOM)
	pms                    []byte // NSS PMS_CLIENT_RANDOM
	clientHS, serverHS     []byte // TLS 1.3 handshake traffic secrets
	clientApp0, serverApp0 []byte // TLS 1.3 application traffic secrets
}

// Keys is everything that can open TLS: key log lines and RSA server keys.
// It never leaves the process: nothing of it goes to the UI or to disk.
type Keys struct {
	byRandom map[[32]byte]*secrets
	rsaPMS   map[[8]byte][]byte // "RSA" lines: first 8 bytes of the encrypted pre-master
	rsa      []*rsa.PrivateKey
}

func newKeys() *Keys {
	return &Keys{byRandom: map[[32]byte]*secrets{}, rsaPMS: map[[8]byte][]byte{}}
}

// count tells how many secrets are known, for the UI.
func (k *Keys) count() (lines, rsaKeys int) {
	return len(k.byRandom) + len(k.rsaPMS), len(k.rsa)
}

// parseKeys reads a key log (SSLKEYLOGFILE) or PEM private keys.
func parseKeys(data []byte) (*Keys, error) {
	if len(data) > maxKeyFile {
		return nil, errors.New("Schlüsseldatei ist zu groß")
	}
	k := newKeys()
	if bytes.Contains(data, []byte("-----BEGIN")) {
		if err := k.addPEM(data); err != nil {
			return nil, err
		}
	}
	k.addKeyLog(data)
	if lines, n := k.count(); lines+n == 0 {
		return nil, errors.New("keine TLS-Schlüssel gefunden: erwartet wird eine Keylog-Datei (SSLKEYLOGFILE) oder ein privater RSA-Schlüssel (PEM)")
	}
	return k, nil
}

func (k *Keys) addPEM(data []byte) error {
	var lastErr error
	for rest := data; ; {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if !strings.Contains(b.Type, "PRIVATE KEY") {
			continue
		}
		if b.Type == "ENCRYPTED PRIVATE KEY" || b.Headers["Proc-Type"] != "" {
			lastErr = errors.New("der Schlüssel ist mit einem Passwort geschützt. Bitte ohne Passwort exportieren (openssl rsa -in key.pem -out offen.pem)")
			continue
		}
		key, err := parsePrivateKey(b.Bytes)
		if err != nil {
			lastErr = err
			continue
		}
		k.rsa = append(k.rsa, key)
	}
	if len(k.rsa) == 0 && lastErr != nil {
		return lastErr
	}
	return nil
}

func parsePrivateKey(der []byte) (*rsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("privater Schlüssel nicht lesbar: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("nur RSA-Schlüssel helfen beim Entschlüsseln. Für ECDHE und TLS 1.3 braucht es eine Keylog-Datei")
	}
	return key, nil
}

// addKeyLog reads NSS key log lines. Unknown labels and junk are skipped.
func (k *Keys) addKeyLog(data []byte) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 3 || len(k.byRandom)+len(k.rsaPMS) >= maxTracked {
			continue
		}
		id, err1 := hex.DecodeString(f[1])
		secret, err2 := hex.DecodeString(f[2])
		if err1 != nil || err2 != nil || len(secret) == 0 || len(secret) > 64 {
			continue
		}
		if f[0] == "RSA" {
			if len(id) == 8 {
				k.rsaPMS[[8]byte(id)] = secret
			}
			continue
		}
		if len(id) != 32 {
			continue
		}
		s := k.byRandom[[32]byte(id)]
		if s == nil {
			s = &secrets{}
		}
		if s.set(f[0], secret) {
			k.byRandom[[32]byte(id)] = s
		}
	}
}

func (s *secrets) set(label string, v []byte) bool {
	switch label {
	case "CLIENT_RANDOM":
		s.master = v
	case "PMS_CLIENT_RANDOM":
		s.pms = v
	case "CLIENT_HANDSHAKE_TRAFFIC_SECRET":
		s.clientHS = v
	case "SERVER_HANDSHAKE_TRAFFIC_SECRET":
		s.serverHS = v
	case "CLIENT_TRAFFIC_SECRET_0":
		s.clientApp0 = v
	case "SERVER_TRAFFIC_SECRET_0":
		s.serverApp0 = v
	default:
		return false
	}
	return true
}

func setIf(dst *[]byte, src []byte) {
	if src != nil {
		*dst = src
	}
}

// merge adds the secrets of o to k.
func (k *Keys) merge(o *Keys) {
	for id, s := range o.byRandom {
		old := k.byRandom[id]
		if old == nil {
			k.byRandom[id] = s
			continue
		}
		setIf(&old.master, s.master)
		setIf(&old.pms, s.pms)
		setIf(&old.clientHS, s.clientHS)
		setIf(&old.serverHS, s.serverHS)
		setIf(&old.clientApp0, s.clientApp0)
		setIf(&old.serverApp0, s.serverApp0)
	}
	for id, v := range o.rsaPMS {
		k.rsaPMS[id] = v
	}
	k.rsa = append(k.rsa, o.rsa...)
}
