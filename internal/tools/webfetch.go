package tools

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/stephen-mcelhose/markov-oracle/internal/provenance"
)

var (
	// ErrInvalidURL reports an empty or invalid URL scheme.
	ErrInvalidURL = errors.New("webfetch: invalid url")
	// ErrBlockedHost reports a URL targeting a disallowed host or non-public IP range.
	ErrBlockedHost = errors.New("webfetch: host or IP blocked by SSRF policy")
	// ErrFetchFailed reports an HTTP retrieval failure or non-2xx status.
	ErrFetchFailed = errors.New("webfetch: request failed")
)

const (
	defaultMaxBytes  = 256 * 1024 // 256 KB max raw fetch
	defaultMaxChars  = 8000
	maxWebFetchChars = 64000
	defaultTimeout   = 15 * time.Second
	maxRedirects     = 5
)

// WebFetchPolicy controls outbound URL access for Service.WebFetch.
// By default (zero value), all loopback, RFC1918 private, link-local/metadata,
// CGNAT, multicast, and unspecified IP addresses are blocked at dial time.
type WebFetchPolicy struct {
	// AllowedDomains optionally restricts fetches to exact or subdomain matches
	// (e.g. "arxiv.org", "github.com"). When empty, any public global host is allowed.
	AllowedDomains []string
	// AllowLoopbackForTesting disables private/loopback IP blocking for local httptest servers.
	// MUST remain false in production.
	AllowLoopbackForTesting bool
}

// WebFetchInput specifies the target URL and optional maximum content length.
type WebFetchInput struct {
	// URL is the web address to fetch (http or https required).
	URL string `json:"url" jsonschema:"Public http or https URL to fetch; private, loopback, and metadata addresses are blocked."`
	// MaxLength is the maximum number of characters of extracted text to return (default 8000).
	MaxLength int `json:"max_length,omitempty" jsonschema:"Maximum number of extracted text characters to return (default 8000)."`
}

// WebFetchOutput contains the fetched and sanitized web page content.
type WebFetchOutput struct {
	URL        string `json:"url"`
	Title      string `json:"title,omitempty"`
	Content    string `json:"content"`
	StatusCode int    `json:"status_code"`
	Truncated  bool   `json:"truncated"`
}

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// WebFetch retrieves content from a validated public URL, blocks SSRF at both
// URL-parse and TCP dial time (including across redirects), strips HTML/CSS/JS
// boilerplate, and wraps returned text in untrusted-content delimiters.
func (s *Service) WebFetch(ctx context.Context, in WebFetchInput) (out WebFetchOutput, retErr error) {
	start := time.Now()
	defer func() {
		status := provenance.StatusRead
		errMsg := ""
		if retErr != nil {
			status = provenance.StatusError
			errMsg = retErr.Error()
		}
		s.provenance.Record(provenance.ToolCallRecord{
			SessionID: provenance.SessionIDFromContext(ctx),
			ToolName:  "web_fetch",
			Status:    status,
			Duration:  time.Since(start),
			Error:     errMsg,
		})
	}()

	ctx = effectiveContext(ctx)
	if err := ctx.Err(); err != nil {
		return WebFetchOutput{}, err
	}

	targetURL := strings.TrimSpace(in.URL)
	if targetURL == "" {
		return WebFetchOutput{}, fmt.Errorf("%w: URL must not be empty", ErrInvalidURL)
	}

	parsed, err := validateFetchURL(targetURL, s.webFetchPolicy)
	if err != nil {
		return WebFetchOutput{}, err
	}

	client, transport := newSafeHTTPClient(s.webFetchPolicy)
	defer transport.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return WebFetchOutput{}, fmt.Errorf("webfetch: create request: %w", err)
	}
	req.Header.Set("User-Agent", "Markov-Oracle/1.0 (+https://github.com/stephen-mcelhose/markov-oracle)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain,text/markdown;q=0.9,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlockedHost) || errors.Is(err, ErrInvalidURL) {
			return WebFetchOutput{}, err
		}
		return WebFetchOutput{}, fmt.Errorf("%w: %w", ErrFetchFailed, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return WebFetchOutput{
			URL:        targetURL,
			StatusCode: resp.StatusCode,
		}, fmt.Errorf("%w: status %d %s", ErrFetchFailed, resp.StatusCode, resp.Status)
	}

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, defaultMaxBytes+1))
	if err != nil {
		return WebFetchOutput{}, fmt.Errorf("webfetch: read response: %w", err)
	}
	rawTruncated := len(rawBytes) > defaultMaxBytes
	if rawTruncated {
		rawBytes = rawBytes[:defaultMaxBytes]
	}

	title, text := extractCleanText(string(rawBytes))

	maxLen := in.MaxLength
	if maxLen <= 0 {
		maxLen = defaultMaxChars
	} else if maxLen > maxWebFetchChars {
		maxLen = maxWebFetchChars
	}

	text, textTruncated := truncateRunes(text, maxLen)
	truncated := rawTruncated || textTruncated
	if truncated {
		text += "\n\n...[content truncated]"
	}

	framed := frameUntrustedWebContent(resp.Request.URL.String(), text)

	return WebFetchOutput{
		URL:        resp.Request.URL.String(),
		Title:      title,
		Content:    framed,
		StatusCode: resp.StatusCode,
		Truncated:  truncated,
	}, nil
}

func validateFetchURL(rawURL string, policy WebFetchPolicy) (*url.URL, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%w: %q (must be http or https with valid host)", ErrInvalidURL, rawURL)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: userinfo credentials are not permitted in URL", ErrInvalidURL)
	}

	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" {
		return nil, fmt.Errorf("%w: empty hostname in %q", ErrInvalidURL, rawURL)
	}

	if !policy.AllowLoopbackForTesting {
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return nil, fmt.Errorf("%w: local hostname %q is not permitted", ErrBlockedHost, host)
		}
		if ip, err := netip.ParseAddr(host); err == nil {
			if isBlockedIP(ip) {
				return nil, fmt.Errorf("%w: non-public IP %s is not permitted", ErrBlockedHost, ip)
			}
		}
	}

	if len(policy.AllowedDomains) > 0 && !matchesAllowedDomain(host, policy.AllowedDomains) {
		return nil, fmt.Errorf("%w: host %q is outside allowed domains", ErrBlockedHost, host)
	}
	return parsed, nil
}

func matchesAllowedDomain(host string, allowed []string) bool {
	for _, raw := range allowed {
		dom := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "."))
		if dom == "" {
			continue
		}
		if host == dom || strings.HasSuffix(host, "."+dom) {
			return true
		}
	}
	return false
}

func isBlockedIP(addr netip.Addr) bool {
	ip := addr.Unmap()
	if !ip.IsValid() {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || !ip.IsGlobalUnicast() {
		return true
	}
	if ip.Is4() && cgnatPrefix.Contains(ip) {
		return true
	}
	return false
}

func newSafeHTTPClient(policy WebFetchPolicy) (*http.Client, *http.Transport) {
	dialer := &net.Dialer{
		Timeout:   defaultTimeout,
		KeepAlive: 30 * time.Second,
	}
	if !policy.AllowLoopbackForTesting {
		dialer.Control = func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid dial address %q", ErrBlockedHost, address)
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || isBlockedIP(ip) {
				return fmt.Errorf("%w: resolved IP %q is not a public unicast address", ErrBlockedHost, host)
			}
			return nil
		}
	}

	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &http.Client{
		Timeout:   defaultTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: exceeded maximum redirects (%d)", ErrFetchFailed, maxRedirects)
			}
			if _, err := validateFetchURL(req.URL.String(), policy); err != nil {
				return err
			}
			return nil
		},
	}, transport
}

func frameUntrustedWebContent(sourceURL, content string) string {
	return fmt.Sprintf(
		"--- BEGIN UNTRUSTED EXTERNAL WEB CONTENT (%s) ---\n%s\n--- END UNTRUSTED EXTERNAL WEB CONTENT ---",
		sourceURL,
		content,
	)
}

var (
	reTitle     = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reScript    = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reStyle     = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reSvg       = regexp.MustCompile(`(?is)<svg[^>]*>.*?</svg>`)
	reNoscript  = regexp.MustCompile(`(?is)<noscript[^>]*>.*?</noscript>`)
	reHeader    = regexp.MustCompile(`(?is)<header[^>]*>.*?</header>`)
	reFooter    = regexp.MustCompile(`(?is)<footer[^>]*>.*?</footer>`)
	reNav       = regexp.MustCompile(`(?is)<nav[^>]*>.*?</nav>`)
	reBlockTags = regexp.MustCompile(`(?is)</?(?:p|div|h[1-6]|li|tr|br)[^>]*>`)
	reTags      = regexp.MustCompile(`(?is)<[^>]+>`)
	reSpaces    = regexp.MustCompile(`[ \t]+`)
	reNewlines  = regexp.MustCompile(`\n{3,}`)
)

func extractCleanText(htmlStr string) (string, string) {
	title := ""
	if match := reTitle.FindStringSubmatch(htmlStr); len(match) > 1 {
		title = strings.TrimSpace(match[1])
	}

	// Remove script, style, svg, header, footer, nav
	noScript := reScript.ReplaceAllString(htmlStr, " ")
	noScript = reStyle.ReplaceAllString(noScript, " ")
	noScript = reSvg.ReplaceAllString(noScript, " ")
	noScript = reNoscript.ReplaceAllString(noScript, " ")
	noScript = reHeader.ReplaceAllString(noScript, " ")
	noScript = reFooter.ReplaceAllString(noScript, " ")
	noScript = reNav.ReplaceAllString(noScript, " ")

	// Replace common block tags with newlines using precompiled regex.
	noScript = reBlockTags.ReplaceAllString(noScript, "\n")

	// Strip remaining HTML tags
	text := reTags.ReplaceAllString(noScript, " ")

	// Unescape HTML entities using stdlib html.UnescapeString.
	text = html.UnescapeString(strings.ReplaceAll(text, "&nbsp;", " "))

	// Clean up whitespace
	lines := strings.Split(text, "\n")
	cleanedLines := make([]string, 0, len(lines))
	for _, l := range lines {
		cleaned := strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
		if cleaned != "" {
			cleanedLines = append(cleanedLines, cleaned)
		}
	}

	res := strings.Join(cleanedLines, "\n")
	res = reNewlines.ReplaceAllString(res, "\n\n")

	return title, res
}
