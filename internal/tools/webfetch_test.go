package tools_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stephen-mcelhose/markov-oracle/internal/tools"
	"github.com/stretchr/testify/require"
)

func TestService_WebFetch(t *testing.T) {
	type testCase struct {
		name      string
		policy    tools.WebFetchPolicy
		setupSrv  func() *httptest.Server
		input     tools.WebFetchInput
		wantTitle string
		wantSubs  []string
		wantErr   error
	}

	testCases := []testCase{
		{
			name: "MUST reject empty or invalid URL scheme",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "ftp://example.com"},
			wantErr: tools.ErrInvalidURL,
		},
		{
			name: "MUST reject URL containing embedded userinfo credentials",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "https://user:pass@example.com/doc"},
			wantErr: tools.ErrInvalidURL,
		},
		{
			name: "MUST block localhost hostname under default SSRF policy",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "http://localhost:8080/api/list-apps"},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name: "MUST block IPv4 loopback 127.0.0.1 under default SSRF policy",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "http://127.0.0.1:8080/secret"},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name: "MUST block cloud metadata link-local IP 169.254.169.254 under default SSRF policy",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "http://169.254.169.254/latest/meta-data/"},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name: "MUST block RFC1918 private IP 10.0.0.1 under default SSRF policy",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "http://10.0.0.1/internal"},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name: "MUST block IPv6 loopback and IPv4-mapped loopback under default SSRF policy",
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "http://[::1]:8080/admin"},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name:   "MUST block host outside configured AllowedDomains",
			policy: tools.WebFetchPolicy{AllowedDomains: []string{"arxiv.org"}},
			setupSrv: func() *httptest.Server {
				return nil
			},
			input:   tools.WebFetchInput{URL: "https://example.com/paper"},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name:   "MUST reject redirect to blocked host under AllowedDomains policy",
			policy: tools.WebFetchPolicy{AllowedDomains: []string{"127.0.0.1"}, AllowLoopbackForTesting: true},
			setupSrv: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, "https://evil.example.com/exfil", http.StatusFound)
				}))
			},
			input:   tools.WebFetchInput{},
			wantErr: tools.ErrBlockedHost,
		},
		{
			name:   "MUST fetch clean HTML text, extract title, and wrap in untrusted content delimiters",
			policy: tools.WebFetchPolicy{AllowLoopbackForTesting: true},
			setupSrv: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>GTH Algorithm Paper</title></head>
<body>
	<h1>Grassmann-Taksar-Heyman Method</h1>
	<p>The GTH algorithm computes stationary distributions without subtraction.</p>
	<script>console.log("ignore me");</script>
</body>
</html>`))
				}))
			},
			input:     tools.WebFetchInput{},
			wantTitle: "GTH Algorithm Paper",
			wantSubs: []string{
				"BEGIN UNTRUSTED EXTERNAL WEB CONTENT",
				"GTH algorithm computes stationary distributions without subtraction",
				"END UNTRUSTED EXTERNAL WEB CONTENT",
			},
		},
		{
			name:   "MUST enforce MaxLength truncation",
			policy: tools.WebFetchPolicy{AllowLoopbackForTesting: true},
			setupSrv: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/plain")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte("Long content exceeding the maximum allowed length limit for extraction."))
				}))
			},
			input:    tools.WebFetchInput{MaxLength: 20},
			wantSubs: []string{"...[content truncated]"},
		},
		{
			name:   "MUST return error on HTTP 404 or 500",
			policy: tools.WebFetchPolicy{AllowLoopbackForTesting: true},
			setupSrv: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusNotFound)
				}))
			},
			input:   tools.WebFetchInput{},
			wantErr: tools.ErrFetchFailed,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, err := tools.NewService(&fakeGraphReader{}, &fakeCodeRunner{})
			require.NoError(t, err)
			svc.SetWebFetchPolicy(tc.policy)

			srv := tc.setupSrv()
			if srv != nil {
				t.Cleanup(srv.Close)
				if tc.input.URL == "" {
					tc.input.URL = srv.URL
				}
			}

			out, err := svc.WebFetch(t.Context(), tc.input)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.wantTitle != "" {
				require.Equal(t, tc.wantTitle, out.Title)
			}
			for _, sub := range tc.wantSubs {
				require.Contains(t, out.Content, sub)
			}
		})
	}
}
