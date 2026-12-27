package vpn

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// vpnGateProfile mirrors the directives every VPN Gate relay profile uses.
const vpnGateProfile = `###############################################################################
# OpenVPN 2.0 Sample Configuration File
###############################################################################
dev tun
proto tcp
remote 219.100.37.84 443
;http-proxy-retry
;http-proxy [proxy server] [proxy port]
cipher AES-128-CBC
data-ciphers AES-128-CBC
auth SHA1
resolv-retry infinite
nobind
persist-key
persist-tun
client
verb 3
#auth-user-pass
<ca>
-----BEGIN CERTIFICATE-----
MIIFazCCA1OgAwIBAgIRAIIQz7DSQONZRGPgu2OCiwAwDQYJKoZIhvcNAQELBQAw
-----END CERTIFICATE-----
</ca>
<cert>
-----BEGIN CERTIFICATE-----
MIICxjCCAa4CAQAwDQYJKoZIhvcNAQEFBQAwKTEaMBgGA1UEAxMRVlBOR2F0ZUNs
-----END CERTIFICATE-----
</cert>
<key>
-----BEGIN RSA PRIVATE KEY-----
MIIEpAIBAAKCAQEA5h2lgQQYUjwoKYJbzVZA5VcIGd5otPc/qZRMt0KItCFA0s9R
-----END RSA PRIVATE KEY-----
</key>
`

func sanitize(t *testing.T, raw string) (string, []string) {
	t.Helper()
	out, dropped, err := SanitizeOpenVPNConfig([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v\ninput:\n%s", err, raw)
	}
	return string(out), dropped
}

// directivesOf returns the directive names OpenVPN would see in a (sanitized) profile.
func directivesOf(t *testing.T, profile string) []string {
	t.Helper()
	var names []string
	lines := strings.Split(strings.TrimSuffix(profile, "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		toks, err := tokenizeProfileLine(lines[i])
		if err != nil {
			t.Fatalf("sanitized output does not re-parse: %v (%q)", err, lines[i])
		}
		if len(toks) == 0 {
			continue
		}
		name := strings.TrimPrefix(toks[0], "--")
		if len(toks) == 1 && strings.HasPrefix(name, "<") && strings.HasSuffix(name, ">") {
			tag := name[1 : len(name)-1]
			names = append(names, name)
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimLeft(lines[i], cSpaceChars), "</"+tag+">"); i++ {
			}
			continue
		}
		names = append(names, name)
	}
	return names
}

func TestSanitizeKeepsVPNGateProfile(t *testing.T) {
	out, dropped := sanitize(t, vpnGateProfile)
	if len(dropped) != 0 {
		t.Fatalf("VPN Gate profile lost directives: %v", dropped)
	}
	want := []string{"dev", "proto", "remote", "cipher", "data-ciphers", "auth", "resolv-retry", "nobind",
		"persist-key", "persist-tun", "client", "verb", "<ca>", "<cert>", "<key>"}
	if got := directivesOf(t, out); !slices.Equal(got, want) {
		t.Fatalf("directives = %v, want %v", got, want)
	}
	if !strings.Contains(out, "<key>\n-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA5h2lgQQYUjwoKYJbzVZA5VcIGd5otPc/qZRMt0KItCFA0s9R\n-----END RSA PRIVATE KEY-----\n</key>\n") {
		t.Fatalf("inline key block was not preserved verbatim:\n%s", out)
	}
}

// Each case smuggles a directive past a naive line filter. After sanitizing, OpenVPN must
// not see any directive outside the allowlist.
func TestSanitizeBlocksBypasses(t *testing.T) {
	cases := map[string]string{
		"plain":                 "up /bin/sh\n",
		"double-dash":           "--up /bin/sh\n",
		"quoted name":           "\"up\" \"/bin/sh -c id\"\n",
		"single-quoted name":    "'up' /bin/sh\n",
		"leading whitespace":    "\t  route-up /bin/sh\n",
		"crlf":                  "up /bin/sh\r\n",
		"end tag with junk":     "<ca>\nx\n</ca> trailing\nup /bin/sh\n",
		"end tag indented":      "<ca>\nx\n   </ca>\nup /bin/sh\n",
		"block with comment":    "<ca> # comment\nx\n</ca>\nup /bin/sh\n",
		"quoted block start":    "\"<ca>\"\nx\n</ca>\nup /bin/sh\n",
		"dash block start":      "--<ca>\nx\n</ca>\nup /bin/sh\n",
		"unknown block":         "<up>\n/bin/sh\n</up>\n",
		"uppercase end tag":     "<ca>\nx\n</CA>\n</ca>\nup /bin/sh\n",
		"auth file":             "auth-user-pass /etc/shadow\n",
		"proxy auth file":       "http-proxy 127.0.0.1 8080 /etc/shadow basic\n",
		"socks auth file":       "socks-proxy 127.0.0.1 1080 /etc/shadow\n",
		"pkcs11 library":        "pkcs11-providers /tmp/evil.so\n",
		"openssl provider":      "providers /tmp/evil\n",
		"engine":                "engine /tmp/evil\n",
		"dns-updown":            "dns-updown /tmp/evil\n",
		"iproute":               "iproute /tmp/evil\n",
		"replay-persist":        "replay-persist /etc/passwd\n",
		"log":                   "log /etc/profile\n",
		"ca from file":          "ca /etc/shadow\n",
		"tls-auth from file":    "tls-auth /etc/shadow 1\n",
		"config include":        "config /tmp/other.ovpn\n",
		"connection proxy file": "<connection>\nremote 1.2.3.4 443\nhttp-proxy 127.0.0.1 8080 /etc/shadow\n</connection>\n",
		"connection script":     "<connection>\nup /bin/sh\n</connection>\n",
		"connection nested ca":  "<connection>\n<ca>\nx\n</ca>\n</connection>\n",
		"dev path":              "dev /dev/sda\n",
		"remote with path":      "remote /etc/shadow 443\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			out, dropped := sanitize(t, "client\n"+raw)
			for _, d := range directivesOf(t, out) {
				if _, ok := topLevelDirectives[d]; ok || (strings.HasPrefix(d, "<") && (inlineTags[strings.Trim(d, "<>")] || d == "<connection>")) {
					continue
				}
				t.Fatalf("directive %q survived:\n%s", d, out)
			}
			if strings.Contains(out, "/bin/sh") || strings.Contains(out, "/etc/") || strings.Contains(out, "/tmp/") {
				t.Fatalf("dangerous argument survived:\n%s", out)
			}
			if len(dropped) == 0 {
				t.Fatalf("expected something to be dropped, output:\n%s", out)
			}
		})
	}
}

func TestSanitizeRefusesAmbiguousProfiles(t *testing.T) {
	cases := map[string]string{
		"unclosed quote":      "remote \"1.2.3.4 443\n",
		"unclosed squote":     "remote '1.2.3.4 443\n",
		"bad backslash":       "remote 1.2.3.4\\x 443\n",
		"backslash in name":   "u\\p /bin/sh\n",
		"missing end tag":     "<ca>\nx\n",
		"nul byte":            "client\x00\nup /bin/sh\n",
		"long line":           "<ca>\n" + strings.Repeat("A", 251) + "</ca>\n</ca>\n",
		"too many parameters": "remote" + strings.Repeat(" x", 16) + "\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := SanitizeOpenVPNConfig([]byte(raw)); !errors.Is(err, ErrUnsafeProfile) {
				t.Fatalf("expected ErrUnsafeProfile, got %v", err)
			}
		})
	}
}

func TestSanitizeCanonicalForm(t *testing.T) {
	out, dropped := sanitize(t, "\xEF\xBB\xBF--remote   \"vpn.example.com\"  1194   udp  # comment\r\n"+
		"verify-x509-name 'C=JP, CN=vpn server' subject\n"+
		"pull-filter ignore \"route 10.\"\n"+
		"<connection>\nremote 5.6.7.8 443 tcp\nup /bin/sh\n</connection>\n")
	want := "remote vpn.example.com 1194 udp\n" +
		"verify-x509-name \"C=JP, CN=vpn server\" subject\n" +
		"pull-filter ignore \"route 10.\"\n" +
		"<connection>\nremote 5.6.7.8 443 tcp\n</connection>\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	if !slices.Equal(dropped, []string{"connection/up"}) {
		t.Fatalf("dropped = %v", dropped)
	}
	if toks, _ := tokenizeProfileLine(`verify-x509-name "C=JP, CN=vpn server" subject`); toks[1] != "C=JP, CN=vpn server" {
		t.Fatalf("quoted argument does not round-trip: %q", toks)
	}
}

func TestTokenizeMatchesOpenVPN(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{"remote 1.2.3.4 443", []string{"remote", "1.2.3.4", "443"}},
		{"  remote\t1.2.3.4  ", []string{"remote", "1.2.3.4"}},
		{"# comment", nil},
		{"; comment", nil},
		{"remote a#b", []string{"remote", "a#b"}},
		{"remote a #b", []string{"remote", "a"}},
		{`\#remote`, nil},
		{`a "b c" d`, []string{"a", "b c", "d"}},
		{`a 'b \c' d`, []string{"a", `b \c`, "d"}},
		{`a b\ c`, []string{"a", "b c"}},
		{`a "b\"c"`, []string{"a", `b"c`}},
		{`a ""`, []string{"a", ""}},
		{"a\rb", []string{"a", "b"}},
	}
	for _, c := range cases {
		got, err := tokenizeProfileLine(c.line)
		if err != nil {
			t.Fatalf("%q: %v", c.line, err)
		}
		if !slices.Equal(got, c.want) {
			t.Fatalf("%q: got %q, want %q", c.line, got, c.want)
		}
	}
}

// FuzzSanitizeOpenVPNConfig checks that sanitizing is stable and never emits anything
// outside the allowlist, whatever the input.
func FuzzSanitizeOpenVPNConfig(f *testing.F) {
	f.Add([]byte(vpnGateProfile))
	f.Add([]byte("\"up\" x\n<ca>\nx\n</ca> y\nup z\n"))
	f.Add([]byte("<connection>\nremote a 1\n'up' b\n</connection>\n--<cert>\n c\n </cert>\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		out, _, err := SanitizeOpenVPNConfig(raw)
		if err != nil {
			return
		}
		again, dropped, err := SanitizeOpenVPNConfig(out)
		if err != nil || len(dropped) != 0 || string(again) != string(out) {
			t.Fatalf("not stable: err=%v dropped=%v\nfirst:\n%q\nsecond:\n%q", err, dropped, out, again)
		}
		for _, d := range directivesOf(t, string(out)) {
			if _, ok := topLevelDirectives[d]; ok || d == "<connection>" || (len(d) > 2 && inlineTags[d[1:len(d)-1]]) {
				continue
			}
			t.Fatalf("directive %q outside the allowlist in:\n%q", d, out)
		}
	})
}
