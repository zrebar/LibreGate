package vpn

import (
	"bytes"
	"context"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// openVPNVersion describes the installed OpenVPN binary, read once from `openvpn --version`.
type openVPNVersion struct {
	major, minor int
	// dnsUpdown is true when OpenVPN applies pushed DNS settings itself through its built-in
	// dns-updown helper (OpenVPN 2.7+, unless built with it disabled).
	dnsUpdown bool
	firstLine string
}

func (v openVPNVersion) known() bool { return v.major > 0 }

func (v openVPNVersion) atLeast(major, minor int) bool {
	return v.major > major || (v.major == major && v.minor >= minor)
}

var (
	versionRe    = regexp.MustCompile(`OpenVPN (\d+)\.(\d+)`)
	versionCache sync.Map // binary path -> openVPNVersion
)

func parseOpenVPNVersion(out string) openVPNVersion {
	var v openVPNVersion
	v.firstLine, _, _ = strings.Cut(strings.TrimSpace(out), "\n")
	v.firstLine = strings.TrimSpace(v.firstLine)
	m := versionRe.FindStringSubmatch(out)
	if m == nil {
		return v
	}
	v.major, _ = strconv.Atoi(m[1])
	v.minor, _ = strconv.Atoi(m[2])
	v.dnsUpdown = v.atLeast(2, 7) && !strings.Contains(out, "enable_dns_updown_by_default=no")
	return v
}

// detectOpenVPNVersion runs `openvpn --version` the first time a binary is used and caches
// the result for the rest of the process.
func detectOpenVPNVersion(bin string) openVPNVersion {
	if v, ok := versionCache.Load(bin); ok {
		return v.(openVPNVersion)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// `openvpn --version` exits with status 1, so only the output matters.
	out, _ := buildOpenVPNCmd(ctx, bin, "--version").CombinedOutput()
	v := parseOpenVPNVersion(string(bytes.TrimSpace(out)))
	if v.known() {
		versionCache.Store(bin, v)
	}
	return v
}

// DNSProtectionStatus reports whether DNS leak protection can work with the configured
// OpenVPN binary on this system, with a short explanation for the user.
func DNSProtectionStatus(customPath string) (bool, string) {
	bin, err := FindOpenVPN(customPath)
	if err != nil {
		return false, err.Error()
	}
	if _, warning := platformSecurityArgs(true, detectOpenVPNVersion(bin)); warning != "" {
		return false, warning
	}
	return true, "DNS leak protection is available"
}
