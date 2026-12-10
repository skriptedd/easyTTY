package capture

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/binary"
	"hash"
)

// SSL 3.0 predates the TLS PRF: master and key block come from nested MD5
// and SHA-1 with the salts "A", "BB", "CCC" …, and the MAC is its own.

func ssl3Derive(secret, seed []byte, n int) []byte {
	out := make([]byte, 0, n+md5.Size)
	for i := 0; len(out) < n; i++ {
		s := sha1.New()
		s.Write(bytes.Repeat([]byte{byte('A' + i)}, i+1))
		s.Write(secret)
		s.Write(seed)
		m := md5.New()
		m.Write(secret)
		m.Write(s.Sum(nil))
		out = m.Sum(out)
	}
	return out[:n]
}

func ssl3MAC(h func() hash.Hash, secret, seq []byte, typ byte, data []byte) []byte {
	padLen := 40
	if h().Size() == md5.Size {
		padLen = 48
	}
	in := h()
	in.Write(secret)
	in.Write(bytes.Repeat([]byte{0x36}, padLen))
	in.Write(seq)
	in.Write([]byte{typ})
	in.Write(binary.BigEndian.AppendUint16(nil, uint16(len(data))))
	in.Write(data)
	out := h()
	out.Write(secret)
	out.Write(bytes.Repeat([]byte{0x5c}, padLen))
	out.Write(in.Sum(nil))
	return out.Sum(nil)
}
