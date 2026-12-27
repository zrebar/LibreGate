package vpn

import (
	"slices"
	"testing"
)

func TestParseOpenVPNVersion(t *testing.T) {
	cases := []struct {
		out              string
		major, minor     int
		dnsUpdown, known bool
	}{
		{"OpenVPN 2.7.10 x86_64-redhat-linux-gnu [SSL (OpenSSL)]\nenable_dns_updown_by_default=yes", 2, 7, true, true},
		{"OpenVPN 2.7.0 arm64-apple-darwin\nenable_dns_updown_by_default=no", 2, 7, false, true},
		{"OpenVPN 2.6.14 x86_64-pc-linux-gnu", 2, 6, false, true},
		{"OpenVPN 2.4.12 x86_64", 2, 4, false, true},
		{"command not found", 0, 0, false, false},
	}
	for _, c := range cases {
		v := parseOpenVPNVersion(c.out)
		if v.major != c.major || v.minor != c.minor || v.dnsUpdown != c.dnsUpdown || v.known() != c.known {
			t.Fatalf("%q: got %+v", c.out, v)
		}
	}
	if !(openVPNVersion{major: 2, minor: 7}).atLeast(2, 5) || (openVPNVersion{major: 2, minor: 4}).atLeast(2, 5) {
		t.Fatal("atLeast is wrong")
	}
}

func TestPlatformSecurityArgsNeverDisablesBuiltIns(t *testing.T) {
	for _, dns := range []bool{false, true} {
		for _, v := range []openVPNVersion{{}, {major: 2, minor: 6}, {major: 2, minor: 7, dnsUpdown: true}} {
			args, _ := platformSecurityArgs(dns, v)
			i := slices.Index(args, "--script-security")
			if i < 0 || i+1 >= len(args) || args[i+1] == "0" {
				t.Fatalf("dns=%v version=%+v: args %v must allow built-in helpers (level >= 1)", dns, v, args)
			}
		}
	}
}
