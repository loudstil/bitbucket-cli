package httpclient

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// maxBodyLog is how much of a failed response body verbose mode prints.
const maxBodyLog = 1024

// SetVerbose turns request logging on (w != nil) or off (w == nil) for the
// shared Client. Each request is logged with its method, URL, the kind of
// authentication sent (never the secret), redirects, status and timing; for
// non-2xx responses the auth-related headers and the start of the body are
// printed too, since that is where servers explain why they refused.
func SetVerbose(w io.Writer) {
	if w == nil {
		if lt, ok := Client.Transport.(*loggingTransport); ok {
			Client.Transport = lt.next
		}
		Client.CheckRedirect = nil
		logf = func(string, ...any) {}
		return
	}
	next := Client.Transport
	if lt, ok := next.(*loggingTransport); ok {
		next = lt.next
	}
	if next == nil {
		next = http.DefaultTransport
	}
	Client.Transport = &loggingTransport{next: next, w: w}
	Client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		prev := via[len(via)-1]
		fmt.Fprintf(w, "* redirect: %s -> %s\n", prev.URL.Redacted(), req.URL.Redacted())
		// Go drops the Authorization header when a redirect goes to another host.
		if prev.Header.Get("Authorization") != "" && req.Header.Get("Authorization") == "" {
			fmt.Fprintf(w, "* warning: Authorization header was dropped on this redirect (host changed: %s -> %s); "+
				"use the final URL as your base URL\n", prev.URL.Host, req.URL.Host)
		}
		return nil
	}
	logf = func(format string, args ...any) { fmt.Fprintf(w, "* "+format+"\n", args...) }
}

// logf prints a verbose note; it does nothing unless verbose mode is on.
var logf = func(string, ...any) {}

type loggingTransport struct {
	next http.RoundTripper
	w    io.Writer
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	fmt.Fprintf(t.w, "> %s %s\n", req.Method, req.URL.Redacted())
	fmt.Fprintf(t.w, "> auth: %s\n", describeAuth(req.Header.Get("Authorization")))

	start := time.Now()
	resp, err := t.next.RoundTrip(req)
	elapsed := time.Since(start).Round(time.Millisecond)
	if err != nil {
		fmt.Fprintf(t.w, "< error after %s: %v\n", elapsed, err)
		return nil, err
	}
	fmt.Fprintf(t.w, "< %s (%s)\n", resp.Status, elapsed)

	if resp.StatusCode >= 300 {
		for _, h := range []string{"Location", "WWW-Authenticate", "X-AUSERNAME", "X-AREQUESTID", "Server", "Content-Type"} {
			if v := resp.Header.Get(h); v != "" {
				fmt.Fprintf(t.w, "< %s: %s\n", h, v)
			}
		}
	}
	if resp.StatusCode >= 400 && resp.Body != nil {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > maxBodyLog {
			snippet = snippet[:maxBodyLog] + "…"
		}
		if snippet != "" {
			fmt.Fprintf(t.w, "< body: %s\n", snippet)
		}
	}
	return resp, nil
}

// describeAuth says what kind of credentials a request carries, without the secret.
func describeAuth(h string) string {
	switch {
	case h == "":
		return "none"
	case strings.HasPrefix(h, "Bearer "):
		return fmt.Sprintf("Bearer token (%d chars)", len(h)-len("Bearer "))
	case strings.HasPrefix(h, "Basic "):
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(h, "Basic "))
		if err != nil {
			return "Basic (could not decode)"
		}
		user, pass, _ := strings.Cut(string(raw), ":")
		return fmt.Sprintf("Basic as %q (secret %d chars)", user, len(pass))
	default:
		scheme, _, _ := strings.Cut(h, " ")
		return scheme
	}
}
