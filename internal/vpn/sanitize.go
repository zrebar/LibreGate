package vpn

import (
	"bufio"
	"bytes"
	"strings"
)

// blockedDirectives lists OpenVPN directives that can execute arbitrary commands,
// load native plugins, tamper with the management channel, or write arbitrary files.
var blockedDirectives = map[string]bool{
	"script-security":            true,
	"up":                         true,
	"down":                       true,
	"down-pre":                   true,
	"route-up":                   true,
	"route-pre-down":             true,
	"ipchange":                   true,
	"client-connect":             true,
	"client-disconnect":          true,
	"learn-address":              true,
	"auth-user-pass-verify":      true,
	"tls-verify":                 true,
	"plugin":                     true,
	"setenv":                     true,
	"setenv-safe":                true,
	"management":                 true,
	"management-client":          true,
	"management-hold":            true,
	"management-query-passwords": true,
	"management-signal":          true,
	"log":                        true,
	"log-append":                 true,
	"writepid":                   true,
	"cd":                         true,
	"chroot":                     true,
	"daemon":                     true,
	"user":                       true,
	"group":                      true,
	"status":                     true,
	"ifconfig-pool-persist":      true,
	"config":                     true,
}

// SanitizeOpenVPNConfig removes potentially dangerous directives from an untrusted
// OpenVPN profile while preserving inline certificate/key blocks.
// It returns the sanitized profile and the list of stripped directive names.
func SanitizeOpenVPNConfig(raw []byte) ([]byte, []string) {
	var out bytes.Buffer
	var stripped []string
	inBlock := false
	blockEnd := ""

	scanner := bufio.NewScanner(bytes.NewReader(raw))
	// Allow long inline certificate lines.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if inBlock {
			out.WriteString(line)
			out.WriteByte('\n')
			if strings.EqualFold(trimmed, blockEnd) {
				inBlock = false
				blockEnd = ""
			}
			continue
		}

		// Preserve inline XML-like blocks (<ca>, <cert>, <key>, <tls-auth>, etc.)
		if strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">") && !strings.HasPrefix(trimmed, "</") {
			tag := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			if tag != "" && !strings.ContainsAny(tag, " \t") {
				inBlock = true
				blockEnd = "</" + tag + ">"
				out.WriteString(line)
				out.WriteByte('\n')
				continue
			}
		}

		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			out.WriteString(line)
			out.WriteByte('\n')
			continue
		}

		fields := strings.Fields(trimmed)
		if len(fields) > 0 {
			directive := strings.ToLower(strings.TrimPrefix(fields[0], "--"))
			if blockedDirectives[directive] {
				stripped = append(stripped, directive)
				continue
			}
		}

		out.WriteString(line)
		out.WriteByte('\n')
	}

	return out.Bytes(), stripped
}
