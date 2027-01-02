package utils

import (
	"errors"
	"log/slog"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dunglas/go-urlpattern"
)

// ValidateCallbackURLPattern checks if the given callback URL pattern
// is valid according to the rules defined in this package.
func ValidateCallbackURLPattern(pattern string) error {
	if pattern == "*" {
		return nil
	}

	pattern, _, _ = strings.Cut(pattern, "#")
	if err := validateCallbackURLPatternURL(pattern); err != nil {
		return err
	}

	// The query is matched separately from the rest of the URL, so only the part before it goes through urlpattern
	pattern, _, err := extractQueryParams(pattern)
	if err != nil {
		return err
	}

	_, err = urlpattern.New(normalizeToURLPatternStandard(pattern), "", nil)
	return err
}

func validateCallbackURLPatternURL(pattern string) error {
	parseablePattern := callbackURLPatternForURLParse(pattern)
	u, err := url.Parse(parseablePattern)
	if err != nil {
		return err
	}
	if u.Scheme == "" {
		return errors.New("callback URL pattern must include a scheme")
	}

	if IsActiveContentScheme(u.Scheme) {
		return errors.New("callback URL pattern scheme is not allowed")
	}
	return nil
}

// IsActiveContentScheme reports whether the URL scheme can carry executable content, so it must never be accepted where a URL might later be rendered as a link
func IsActiveContentScheme(scheme string) bool {
	switch strings.ToLower(scheme) {
	case "javascript", "data":
		return true
	default:
		return false
	}
}

func callbackURLPatternForURLParse(pattern string) string {
	if after, ok := strings.CutPrefix(pattern, "*://"); ok {
		pattern = "https://" + after
	}

	scheme, rest, ok := strings.Cut(pattern, "://")
	if !ok {
		return pattern
	}

	authority := rest
	suffix := ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
		suffix = rest[i:]
	}

	userinfo := ""
	hostport := authority
	if i := strings.LastIndex(authority, "@"); i >= 0 {
		userinfo = authority[:i+1]
		hostport = authority[i+1:]
	}

	if strings.HasPrefix(hostport, "[") {
		end := strings.Index(hostport, "]")
		if end == -1 {
			return pattern
		}
		if len(hostport) > end+1 && hostport[end+1] == ':' && strings.Contains(hostport[end+2:], "*") {
			hostport = hostport[:end+2] + "443"
		}
	} else if i := strings.LastIndex(hostport, ":"); i >= 0 && strings.Contains(hostport[i+1:], "*") {
		hostport = hostport[:i+1] + "443"
	}

	return scheme + "://" + userinfo + hostport + suffix
}

// GetCallbackURLFromList returns the first callback URL that matches the input callback URL.
func GetCallbackURLFromList(urls []string, inputCallbackURL string) (callbackURL string, err error) {
	// Special case for Loopback Interface Redirection. Quoting from RFC 8252 section 7.3:
	// https://datatracker.ietf.org/doc/html/rfc8252#section-7.3
	//
	//	 The authorization server MUST allow any port to be specified at the
	//   time of the request for loopback IP redirect URIs, to accommodate
	//   clients that obtain an available ephemeral port from the operating
	//   system at the time of the request.
	loopbackCallbackURLWithoutPort := loopbackURLWithWildcardPort(inputCallbackURL)

	for _, pattern := range urls {
		// Try the original callback first
		matches, err := matchCallbackURL(pattern, inputCallbackURL)
		if err != nil {
			return "", err
		}
		if matches {
			return inputCallbackURL, nil
		}

		// If we have a loopback variant, try that too
		if loopbackCallbackURLWithoutPort != "" {
			matches, err = matchCallbackURL(pattern, loopbackCallbackURLWithoutPort)
			if err != nil {
				return "", err
			}
			if matches {
				return inputCallbackURL, nil
			}
		}
	}

	return "", nil
}

// MatchesAnyURLPattern reports whether input matches any pattern in the list,
// using the same wildcard rules as callback URLs. An empty list never matches.
func MatchesAnyURLPattern(patterns []string, input string) bool {
	for _, pattern := range patterns {
		matches, err := matchCallbackURL(pattern, input)
		if err == nil && matches {
			return true
		}
	}
	return false
}

func loopbackURLWithWildcardPort(input string) string {
	u, _ := url.Parse(input)

	if u == nil || u.Scheme != "http" {
		return ""
	}

	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		u.Host = "localhost"
		return u.String()
	}

	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return ""
	}

	// For IPv6 loopback hosts, brackets are required when serializing without a port.
	if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
	return u.String()
}

const maxCallbackURLLength = 2048

// matchCallbackURL checks if the input callback URL matches the given pattern.
// It supports wildcard matching for paths and query parameters.
//
// The base URL (scheme, userinfo, host, port) and query parameters supports single '*' wildcards only,
// while the path supports both single '*' and double '**' wildcards.
func matchCallbackURL(pattern string, inputCallbackURL string) (matches bool, err error) {
	if pattern == inputCallbackURL {
		return true, nil
	}

	// The WHATWG parser behind urlpattern, and the callers that parse a matched URL again, take quadratic time for a URL with many path segments
	// A URL longer than any real one can therefore only match a pattern it equals
	if len(inputCallbackURL) > maxCallbackURLLength {
		return false, nil
	}

	// Patterns can't name these schemes, but wildcards such as "*" or "*://*" would still match them
	u, err := url.Parse(inputCallbackURL)
	if err != nil || IsActiveContentScheme(u.Scheme) {
		//nolint:nilerr
		return false, nil
	}

	if pattern == "*" {
		return true, nil
	}

	// Strip fragment part.
	// The endpoint URI MUST NOT include a fragment component.
	// https://datatracker.ietf.org/doc/html/rfc6749#section-3.1.2
	pattern, _, _ = strings.Cut(pattern, "#")
	inputCallbackURL, _, _ = strings.Cut(inputCallbackURL, "#")

	// Store and strip query part
	pattern, patternQuery, err := extractQueryParams(pattern)
	if err != nil {
		return false, err
	}

	inputCallbackURL, inputQuery, err := extractQueryParams(inputCallbackURL)
	if err != nil {
		return false, err
	}

	pattern = normalizeToURLPatternStandard(pattern)

	// Validate query params
	v := validateQueryParams(patternQuery, inputQuery)
	if !v {
		return false, nil
	}

	// Validate the rest of the URL using urlpattern
	p, err := urlpattern.New(pattern, "", nil)
	if err != nil {
		// The pattern can come from a client metadata document, and urlpattern's error repeats it once per character
		//nolint:nilerr
		slog.Warn("invalid callback URL pattern, skipping", "pattern", Truncate(pattern, 200), "error", Truncate(err.Error(), 200))
		return false, nil
	}

	result := p.Exec(inputCallbackURL, "")
	if result == nil {
		return false, nil
	}

	// Callers redirect to net/url's reading of the input, so it must name the same host and path as the WHATWG reading urlpattern matched
	// Otherwise spellings such as backslashes, dot segments, a missing "//" or a signed IPv4 number match one URL and send the browser to another
	u, err = url.Parse(inputCallbackURL)
	if err != nil {
		//nolint:nilerr
		return false, nil
	}
	matchedHost := strings.TrimSuffix(strings.TrimPrefix(result.Hostname.Input, "["), "]")
	if !strings.EqualFold(u.Hostname(), matchedHost) {
		return false, nil
	}
	usedPath := u.EscapedPath()
	if u.Opaque != "" {
		usedPath = u.Opaque
	}
	matchedPath := result.Pathname.Input
	if usedPath != matchedPath && (usedPath != "" || matchedPath != "/") {
		return false, nil
	}

	// A server that decodes the path or drops path parameters before it resolves dot segments would leave the path a wildcard stands for with "..%2f" or "..;"
	pathSegments := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' || r == '\\' })
	if slices.ContainsFunc(pathSegments, func(segment string) bool { return segment == ".." || strings.HasPrefix(segment, "..;") }) {
		return false, nil
	}

	// urlpattern matches any path when the pattern has none, while a callback URL without a path only stands for the root
	_, patternPath := extractPath(pattern)
	if patternPath == "" && strings.Contains(pattern, "://") && matchedPath != "" && matchedPath != "/" {
		return false, nil
	}

	return true, nil
}

// urlPatternSyntax lists the characters besides * and : that urlpattern reads as syntax, such as regexp groups and modifiers
// The only wildcards this package supports are * and **, so these are always escaped to literals
const urlPatternSyntax = `\(){}+?`

// normalizeToURLPatternStandard converts patterns with single asterisk wildcards and globstar wildcards
// into a format that can be parsed by the urlpattern package, which uses :param for single segment wildcards
// and ** for multi-segment wildcards.
// Additionally, it escapes every other character urlpattern would read as syntax
func normalizeToURLPatternStandard(pattern string) string {
	patternBase, patternPath := extractPath(pattern)

	var result strings.Builder
	result.Grow(len(pattern) + 5) // Add 5 for some extra capacity, hoping to avoid many re-allocations

	writeNormalizedBase(&result, patternBase)
	writeNormalizedPath(&result, patternPath)

	return result.String()
}

// writeNormalizedBase escapes the colons and other characters in the scheme and authority that urlpattern would otherwise read as syntax
func writeNormalizedBase(result *strings.Builder, patternBase string) {
	// 0 = scheme
	// 1 = hostname (optionally with username/password) - before IPv6 start (no `[` found)
	// 2 = is matching IPv6 (until `]`)
	// 3 = after hostname
	var step int
	for i := 0; i < len(patternBase); i++ {
		switch step {
		case 0:
			if i > 3 && patternBase[i] == '/' && patternBase[i-1] == '/' && patternBase[i-2] == ':' {
				// We just passed the scheme
				step = 1
			} else if patternBase[i] == ':' && !strings.HasPrefix(patternBase[i+1:], "/") {
				// A scheme ends at its first colon, so one followed by a name would be read by urlpattern as a wildcard inside the scheme
				result.WriteByte('\\')
			}
		case 1:
			switch patternBase[i] {
			case '/', ']':
				// No IPv6, skip to end of this logic
				step = 3
			case '[':
				// Start of IPv6 match
				step = 2
			case ':':
				// urlpattern reads ":name" as a single-segment wildcard, but the only wildcards this package supports are * and **
				// A colon that introduces a port is followed by a digit, so it stays structural and everything else is escaped to a literal
				if !isPortSeparator(patternBase, i) {
					result.WriteByte('\\')
				}
			}
		case 2:
			if patternBase[i] == '/' || patternBase[i] == ']' || patternBase[i] == '[' {
				// End of IPv6 match
				step = 3
			}

			switch patternBase[i] {
			case ':':
				// We are matching an IPv6 block and there's a colon, so escape that
				result.WriteByte('\\')
			case '/', ']', '[':
				// End of IPv6 match
				step = 3
			}
		}

		if strings.IndexByte(urlPatternSyntax, patternBase[i]) >= 0 {
			result.WriteByte('\\')
		}
		result.WriteByte(patternBase[i])
	}
}

// writeNormalizedPath converts * and ** into the wildcards urlpattern understands, leaving every other character literal
func writeNormalizedPath(result *strings.Builder, patternPath string) {
	for i := 0; i < len(patternPath); i++ {
		if patternPath[i] == '*' {
			// Replace globstar with a single asterisk
			if i+1 < len(patternPath) && patternPath[i+1] == '*' {
				result.WriteString("*")
				i++ // skip next *
			} else {
				// Replace single asterisk with {:p{index}}, whose braces keep the characters that follow out of the name
				result.WriteString("{:p")
				result.WriteString(strconv.Itoa(i))
				result.WriteByte('}')
			}
		} else {
			// A literal colon or other urlpattern syntax in the path would otherwise widen what the pattern matches
			if patternPath[i] == ':' || strings.IndexByte(urlPatternSyntax, patternPath[i]) >= 0 {
				result.WriteByte('\\')
			}
			// Add the byte
			result.WriteByte(patternPath[i])
		}
	}
}

// isPortSeparator reports whether the colon at index i separates the host from a port
func isPortSeparator(s string, i int) bool {
	return i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9'
}

func extractPath(url string) (base string, path string) {
	pathStart := -1

	// Look for scheme:// first
	i := strings.Index(url, "://")
	if i >= 0 {
		// Look for the next slash after scheme://
		rest := url[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			pathStart = i + 3 + j
		}
	} else {
		// Otherwise, first slash is path start
		pathStart = strings.IndexByte(url, '/')
	}

	if pathStart >= 0 {
		path = url[pathStart:]
		base = url[:pathStart]
	} else {
		path = ""
		base = url
	}

	return base, path
}

func extractQueryParams(rawUrl string) (base string, query url.Values, err error) {
	if i := strings.IndexByte(rawUrl, '?'); i >= 0 {
		query, err = url.ParseQuery(rawUrl[i+1:])
		if err != nil {
			return "", nil, err
		}
		rawUrl = rawUrl[:i]
	}

	return rawUrl, query, nil
}

func validateQueryParams(patternQuery, inputQuery url.Values) bool {
	if len(patternQuery) != len(inputQuery) {
		return false
	}

	for patternKey, patternValues := range patternQuery {
		inputValues, exists := inputQuery[patternKey]
		if !exists {
			return false
		}

		if len(patternValues) != len(inputValues) {
			return false
		}

		// In a query value * matches any run of characters except "/" and everything else is literal
		for i := range patternValues {
			literals := strings.Split(patternValues[i], "*")
			for j, literal := range literals {
				literals[j] = regexp.QuoteMeta(literal)
			}
			if !regexp.MustCompile("^" + strings.Join(literals, "[^/]*") + "$").MatchString(inputValues[i]) {
				return false
			}
		}
	}

	return true
}
