// Package putty converts saved PuTTY sessions into easyTTY sessions.
package putty

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"easytty/internal/store"
)

// Values are the registry values of one PuTTY session (string or uint64).
type Values map[string]any

func (v Values) str(key string) string {
	s, _ := v[key].(string)
	return strings.TrimSpace(s)
}

func (v Values) num(key string) int {
	n, _ := v[key].(uint64)
	return int(n)
}

var parity = map[int]string{0: "none", 1: "odd", 2: "even", 3: "mark", 4: "space"}

var stopBits = map[int]string{2: "1", 3: "1.5", 4: "2"}

// DecodeName undoes PuTTY's %XX escaping of session names. PuTTY escapes the
// bytes of the ANSI code page ("Büro" is "B%FCro"), so a name that is no
// valid UTF-8 afterwards is read as Windows-1252.
func DecodeName(raw string) string {
	n, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	if !utf8.ValidString(n) {
		if dec, err := charmap.Windows1252.NewDecoder().String(n); err == nil {
			return dec
		}
	}
	return n
}

// isNetworkPath: a UNC path – Windows would log in to that share on connect.
func isNetworkPath(p string) bool {
	return strings.HasPrefix(p, `\`) || strings.HasPrefix(p, "//")
}

// Convert maps one PuTTY session; ok=false for unsupported ones (raw, rlogin, defaults).
func Convert(rawName string, v Values) (store.Session, bool) {
	name := DecodeName(rawName)
	if name == "Default Settings" {
		return store.Session{}, false
	}
	s := store.Session{Name: name}
	switch v.str("Protocol") {
	case "ssh", "":
		host := v.str("HostName")
		if at := strings.LastIndex(host, "@"); at >= 0 {
			s.User, host = host[:at], host[at+1:]
		}
		if host == "" {
			return store.Session{}, false
		}
		s.Protocol = store.ProtocolSSH
		s.Host = host
		s.Port = v.num("PortNumber")
		if u := v.str("UserName"); u != "" {
			s.User = u
		}
		s.Auth = store.AuthAuto
		if key := v.str("PublicKeyFile"); key != "" {
			if isNetworkPath(key) {
				s.Notes = "PuTTY-Schlüssel auf einer Netzwerkfreigabe nicht übernommen (Windows würde sich beim Verbinden dort anmelden): " + key
			} else if strings.HasSuffix(strings.ToLower(key), ".ppk") {
				s.Notes = "PuTTY-Schlüssel (.ppk) nicht direkt nutzbar – mit PuTTYgen nach OpenSSH exportieren: " + key
			} else {
				s.Auth = store.AuthKey
				s.KeyPath = key
			}
		}
		if ka := v.num("PingIntervalSecs"); ka > 0 {
			s.KeepAlive = ka
		}
	case "telnet":
		host := v.str("HostName")
		if at := strings.LastIndex(host, "@"); at >= 0 {
			s.User, host = host[:at], host[at+1:]
		}
		if host == "" {
			return store.Session{}, false
		}
		s.Protocol, s.Host, s.Port = store.ProtocolTelnet, host, v.num("PortNumber")
		if u := v.str("UserName"); u != "" {
			s.User = u
		}
	case "serial":
		s.Protocol = store.ProtocolSerial
		s.SerialPort = v.str("SerialLine")
		s.Baud = v.num("SerialSpeed")
		s.DataBits = v.num("SerialDataBits")
		s.Parity = parity[v.num("SerialParity")]
		s.StopBits = stopBits[v.num("SerialStopHalfbits")]
	default:
		return store.Session{}, false
	}
	return s, true
}
