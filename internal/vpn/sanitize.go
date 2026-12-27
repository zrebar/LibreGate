package vpn

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Profiles come from volunteer relays, mirrors and user imports, and OpenVPN runs them as
// root. SanitizeOpenVPNConfig therefore keeps only an allowlist of client directives and
// re-emits every kept line in a canonical form, so the text OpenVPN parses is exactly the
// text that was checked here. The tokenizer below mirrors OpenVPN's parse_line and its
// inline-block handling (options_parse.c, OpenVPN 2.6/2.7); any input it cannot read
// unambiguously is refused instead of guessed at.

const (
	// OpenVPN reads profile lines in 255-byte chunks (OPTION_LINE_SIZE). A longer line is
	// split, and the remainder could end an inline block early, so stay well below that.
	maxProfileLineLen = 250
	maxProfileSize    = 1 << 20
	// OpenVPN keeps at most MAX_PARMS (16) tokens per line and silently ignores the rest.
	maxProfileTokens = 16
)

// ErrUnsafeProfile is wrapped by every error SanitizeOpenVPNConfig returns.
var ErrUnsafeProfile = errors.New("unsafe or malformed OpenVPN profile")

type directiveRule struct {
	min, max int
	// freeText allows spaces and slashes in arguments. Only used for directives whose
	// arguments are names or match strings, never file paths.
	freeText bool
	check    func(args []string) bool
}

var (
	strictArgRe = regexp.MustCompile(`^[A-Za-z0-9._:+@=,%!*-]+$`)
	devNameRe   = regexp.MustCompile(`^(tun|tap|utun)[0-9]*$`)
	hostRe      = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)
)

var validProtos = []string{"udp", "tcp", "udp4", "udp6", "tcp4", "tcp6", "tcp-client", "tcp4-client", "tcp6-client"}

func oneOf(values ...string) func([]string) bool {
	return func(args []string) bool { return slices.Contains(values, strings.ToLower(args[0])) }
}

func isPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0 && n <= 65535
}

func checkRemote(args []string) bool {
	if !hostRe.MatchString(args[0]) {
		return false
	}
	if len(args) >= 2 && !isPort(args[1]) {
		return false
	}
	return len(args) < 3 || slices.Contains(validProtos, strings.ToLower(args[2]))
}

func checkPort(args []string) bool { return isPort(args[0]) }

func checkProxy(args []string) bool {
	return hostRe.MatchString(args[0]) && (len(args) < 2 || isPort(args[1]))
}

// connectionDirectives may appear both at the top level and inside <connection> blocks.
var connectionDirectives = map[string]directiveRule{
	"remote":               {min: 1, max: 3, check: checkRemote},
	"proto":                {min: 1, max: 1, check: oneOf(validProtos...)},
	"port":                 {min: 1, max: 1, check: checkPort},
	"rport":                {min: 1, max: 1, check: checkPort},
	"nobind":               {},
	"float":                {},
	"connect-retry":        {min: 1, max: 2},
	"connect-retry-max":    {min: 1, max: 1},
	"connect-timeout":      {min: 1, max: 1},
	"server-poll-timeout":  {min: 1, max: 1},
	"explicit-exit-notify": {min: 0, max: 1},
	"tun-mtu":              {min: 1, max: 1},
	"tun-mtu-extra":        {min: 1, max: 1},
	"link-mtu":             {min: 1, max: 1},
	"mssfix":               {min: 0, max: 2},
	"fragment":             {min: 1, max: 2},
	"mtu-disc":             {min: 1, max: 1},
	// Proxies are allowed without an auth file only: OpenVPN would read that file as root
	// and send its first two lines to whatever proxy the profile names.
	"http-proxy":  {min: 2, max: 2, check: checkProxy},
	"socks-proxy": {min: 1, max: 2, check: checkProxy},
}

var topLevelDirectives = func() map[string]directiveRule {
	m := map[string]directiveRule{
		"client":                 {},
		"tls-client":             {},
		"pull":                   {},
		"persist-key":            {},
		"persist-tun":            {},
		"persist-remote-ip":      {},
		"persist-local-ip":       {},
		"auth-nocache":           {},
		"mute-replay-warnings":   {},
		"remote-random":          {},
		"remote-random-hostname": {},
		"route-nopull":           {},
		"block-outside-dns":      {},
		"block-ipv6":             {},
		"ping-timer-rem":         {},
		"suppress-timestamps":    {},
		"disable-dco":            {},
		"fast-io":                {},
		"register-dns":           {},
		// Without an argument OpenVPN asks for credentials; with one it reads a file as root.
		"auth-user-pass":        {min: 0, max: 0},
		"auth-retry":            {min: 1, max: 1, check: oneOf("none", "nointeract", "interact")},
		"dev":                   {min: 1, max: 1, check: func(a []string) bool { return devNameRe.MatchString(a[0]) }},
		"dev-type":              {min: 1, max: 1, check: oneOf("tun", "tap")},
		"resolv-retry":          {min: 1, max: 1},
		"cipher":                {min: 1, max: 1},
		"data-ciphers":          {min: 1, max: 1},
		"data-ciphers-fallback": {min: 1, max: 1},
		"ncp-ciphers":           {min: 1, max: 1},
		"auth":                  {min: 1, max: 1},
		"tls-cipher":            {min: 1, max: 1},
		"tls-ciphersuites":      {min: 1, max: 1},
		"tls-groups":            {min: 1, max: 1},
		"ecdh-curve":            {min: 1, max: 1},
		"tls-cert-profile":      {min: 1, max: 1},
		"tls-version-min":       {min: 1, max: 2},
		"tls-version-max":       {min: 1, max: 1},
		"remote-cert-tls":       {min: 1, max: 1, check: oneOf("server")},
		"ns-cert-type":          {min: 1, max: 1, check: oneOf("server")},
		"remote-cert-ku":        {min: 1, max: maxProfileTokens - 1},
		"remote-cert-eku":       {min: 1, max: 1, freeText: true},
		"verify-x509-name":      {min: 1, max: 2, freeText: true},
		"key-direction":         {min: 1, max: 1, check: oneOf("0", "1")},
		"keepalive":             {min: 2, max: 2},
		"ping":                  {min: 1, max: 1},
		"ping-restart":          {min: 1, max: 1},
		"ping-exit":             {min: 1, max: 1},
		"inactive":              {min: 1, max: 2},
		"reneg-sec":             {min: 1, max: 2},
		"reneg-bytes":           {min: 1, max: 1},
		"reneg-pkts":            {min: 1, max: 1},
		"hand-window":           {min: 1, max: 1},
		"tls-timeout":           {min: 1, max: 1},
		"tran-window":           {min: 1, max: 1},
		"replay-window":         {min: 1, max: 2},
		"sndbuf":                {min: 1, max: 1},
		"rcvbuf":                {min: 1, max: 1},
		"txqueuelen":            {min: 1, max: 1},
		"compress":              {min: 0, max: 1},
		"comp-lzo":              {min: 0, max: 1},
		"allow-compression":     {min: 1, max: 1},
		"redirect-gateway":      {min: 0, max: 8},
		"redirect-private":      {min: 0, max: 8},
		"route":                 {min: 1, max: 4},
		"route-ipv6":            {min: 1, max: 3},
		"route-metric":          {min: 1, max: 1},
		"route-delay":           {min: 0, max: 2},
		"topology":              {min: 1, max: 1},
		"dhcp-option":           {min: 1, max: 2},
		"pull-filter":           {min: 2, max: 2, freeText: true, check: oneOf("accept", "ignore", "reject")},
		"static-challenge":      {min: 2, max: 3, freeText: true},
		"verb":                  {min: 1, max: 1},
		"mute":                  {min: 1, max: 1},
		"windows-driver":        {min: 1, max: 1},
	}
	for k, v := range connectionDirectives {
		m[k] = v
	}
	return m
}()

// inlineTags lists the <tag> blocks allowed at the top level. Their content is data
// (certificates and keys), never parsed as options. <connection> is handled separately.
var inlineTags = map[string]bool{
	"ca":           true,
	"cert":         true,
	"key":          true,
	"tls-auth":     true,
	"tls-crypt":    true,
	"tls-crypt-v2": true,
	"extra-certs":  true,
	"pkcs12":       true,
}

// SanitizeOpenVPNConfig returns a canonical copy of an untrusted OpenVPN profile that
// contains only allowlisted client directives and inline certificate/key blocks, plus the
// names of the directives it dropped. It returns an error wrapping ErrUnsafeProfile when
// the profile cannot be parsed the same way OpenVPN would parse it.
func SanitizeOpenVPNConfig(raw []byte) ([]byte, []string, error) {
	lines, err := splitProfileLines(raw)
	if err != nil {
		return nil, nil, err
	}
	s := sanitizer{}
	if err := s.run(lines, topLevelDirectives, true); err != nil {
		return nil, nil, err
	}
	return s.out.Bytes(), s.dropped, nil
}

type sanitizer struct {
	out     bytes.Buffer
	dropped []string
}

func (s *sanitizer) drop(name string) {
	if name == "" {
		name = "(empty)"
	}
	if !slices.Contains(s.dropped, name) {
		s.dropped = append(s.dropped, name)
	}
}

func (s *sanitizer) run(lines []string, rules map[string]directiveRule, allowBlocks bool) error {
	for i := 0; i < len(lines); i++ {
		toks, err := tokenizeProfileLine(lines[i])
		if err != nil {
			return fmt.Errorf("%w: line %d: %v", ErrUnsafeProfile, i+1, err)
		}
		if len(toks) == 0 {
			continue
		}
		name := toks[0]
		if len(name) >= 3 && strings.HasPrefix(name, "--") {
			name = name[2:]
		}

		// Inline block, exactly as OpenVPN's check_inline_file decides it: a single token
		// that starts with '<' and ends with '>'. The block ends at the first line whose
		// left-trimmed text starts with "</tag>" (case-sensitive, trailing text ignored).
		if len(toks) == 1 && len(name) >= 2 && name[0] == '<' && name[len(name)-1] == '>' {
			tag := name[1 : len(name)-1]
			closeTag := "</" + tag + ">"
			end := -1
			for j := i + 1; j < len(lines); j++ {
				if strings.HasPrefix(strings.TrimLeft(lines[j], cSpaceChars), closeTag) {
					end = j
					break
				}
			}
			if end < 0 {
				return fmt.Errorf("%w: line %d: missing %s", ErrUnsafeProfile, i+1, closeTag)
			}
			body := lines[i+1 : end]
			i = end
			switch {
			case !allowBlocks:
				s.drop("<" + tag + ">")
			case tag == "connection":
				inner := sanitizer{}
				if err := inner.run(body, connectionDirectives, false); err != nil {
					return err
				}
				for _, d := range inner.dropped {
					s.drop("connection/" + d)
				}
				s.out.WriteString("<connection>\n")
				s.out.Write(inner.out.Bytes())
				s.out.WriteString("</connection>\n")
			case inlineTags[tag]:
				s.out.WriteString("<" + tag + ">\n")
				for _, l := range body {
					s.out.WriteString(strings.TrimRight(l, "\r"))
					s.out.WriteByte('\n')
				}
				s.out.WriteString(closeTag + "\n")
			default:
				s.drop("<" + tag + ">")
			}
			continue
		}

		rule, ok := rules[name]
		args := toks[1:]
		if !ok || !rule.accepts(args) {
			s.drop(name)
			continue
		}
		s.out.WriteString(name)
		for _, a := range args {
			s.out.WriteByte(' ')
			s.out.WriteString(quoteProfileArg(a))
		}
		s.out.WriteByte('\n')
	}
	return nil
}

func (r directiveRule) accepts(args []string) bool {
	if len(args) < r.min || len(args) > r.max {
		return false
	}
	for _, a := range args {
		if r.freeText {
			if a == "" || strings.IndexFunc(a, func(c rune) bool { return c < 0x20 || c == 0x7f }) >= 0 {
				return false
			}
		} else if !strictArgRe.MatchString(a) {
			return false
		}
	}
	return r.check == nil || len(args) == 0 || r.check(args)
}

func splitProfileLines(raw []byte) ([]string, error) {
	if len(raw) > maxProfileSize {
		return nil, fmt.Errorf("%w: larger than %d bytes", ErrUnsafeProfile, maxProfileSize)
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return nil, fmt.Errorf("%w: contains NUL bytes", ErrUnsafeProfile)
	}
	raw = bytes.TrimPrefix(raw, []byte("\xEF\xBB\xBF"))
	lines := strings.Split(string(raw), "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	for i, l := range lines {
		if len(l) > maxProfileLineLen {
			return nil, fmt.Errorf("%w: line %d is longer than %d bytes", ErrUnsafeProfile, i+1, maxProfileLineLen)
		}
	}
	return lines, nil
}

// cSpaceChars matches C isspace(), which OpenVPN uses for separators and trimming.
const cSpaceChars = " \t\n\v\f\r"

func isCSpace(c byte) bool { return c == 0 || strings.IndexByte(cSpaceChars, c) >= 0 }

// tokenizeProfileLine is a direct port of OpenVPN's parse_line state machine.
func tokenizeProfileLine(line string) ([]string, error) {
	const (
		stInitial = iota
		stQuoted
		stUnquoted
		stDone
		stSQuoted
	)
	state := stInitial
	backslash := false
	var toks []string
	var parm []byte

	// OpenVPN processes the terminating NUL as one last (space) character.
	in := append([]byte(line), 0)
	for _, c := range in {
		var out byte
		if !backslash && c == '\\' && state != stSQuoted {
			backslash = true
		} else {
			switch state {
			case stInitial:
				if !isCSpace(c) {
					if c == ';' || c == '#' {
						goto end
					}
					switch {
					case !backslash && c == '"':
						state = stQuoted
					case !backslash && c == '\'':
						state = stSQuoted
					default:
						out = c
						state = stUnquoted
					}
				}
			case stUnquoted:
				if !backslash && isCSpace(c) {
					state = stDone
				} else {
					out = c
				}
			case stQuoted:
				if !backslash && c == '"' {
					state = stDone
				} else {
					out = c
				}
			case stSQuoted:
				if c == '\'' {
					state = stDone
				} else {
					out = c
				}
			}
			if state == stDone {
				toks = append(toks, string(parm))
				parm = parm[:0]
				state = stInitial
			}
			if backslash && out != 0 && !(out == '\\' || out == '"' || isCSpace(out)) {
				return nil, errors.New("bad backslash usage")
			}
			backslash = false
		}
		if out != 0 {
			parm = append(parm, out)
		}
		if len(toks) >= maxProfileTokens {
			return nil, errors.New("too many parameters")
		}
	}
end:
	switch state {
	case stQuoted:
		return nil, errors.New(`no closing quotation (")`)
	case stSQuoted:
		return nil, errors.New(`no closing single quotation (')`)
	case stInitial:
		return toks, nil
	default:
		return nil, errors.New("residual parse state")
	}
}

// quoteProfileArg writes an argument so OpenVPN reads back exactly the same token.
func quoteProfileArg(a string) string {
	if strictArgRe.MatchString(a) {
		return a
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(a) + `"`
}
