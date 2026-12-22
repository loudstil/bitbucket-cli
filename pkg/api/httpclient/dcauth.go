package httpclient

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

// DCAuth sends authenticated requests to Bitbucket Data Center / Server.
//
// It tries a Bearer token first (the documented way to use HTTP access
// tokens). If the server answers 401 and a username is set, it retries the
// same request with HTTP Basic Auth (username:token). That covers servers
// that don't accept Bearer: older Bitbucket Server versions, instances with
// HTTP access tokens disabled, proxies or SSO layers that strip the Bearer
// header, and users who log in with a password instead of a token.
//
// Once Basic Auth works, later requests from the same DCAuth use it directly,
// so a session doesn't make two requests per call.
type DCAuth struct {
	Username string
	Token    string

	useBasic  bool
	triedBoth bool
}

// NewDCAuth returns a DCAuth for the given username and token.
func NewDCAuth(username, token string) *DCAuth {
	return &DCAuth{Username: username, Token: token}
}

// Do sends a request and returns the response. body may be nil. The caller
// must close the response body.
func (a *DCAuth) Do(method, url string, body []byte) (*http.Response, error) {
	if a.useBasic {
		return a.send(method, url, body, true)
	}

	resp, err := a.send(method, url, body, false)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}
	if a.Username == "" {
		logf("Bearer token rejected (401); no username saved, so not trying Basic auth")
		return resp, nil
	}

	// Bearer was rejected: discard that response and retry with Basic Auth.
	logf("Bearer token rejected (401); retrying with Basic auth as %q", a.Username)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	resp, err = a.send(method, url, body, true)
	if err != nil {
		return nil, err
	}
	a.triedBoth = true
	if resp.StatusCode != http.StatusUnauthorized {
		a.useBasic = true
		logf("Basic auth accepted; using it for the rest of this command")
	} else {
		logf("Basic auth also rejected (401)")
	}
	return resp, nil
}

func (a *DCAuth) send(method, url string, body []byte, basic bool) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if basic {
		req.SetBasicAuth(a.Username, a.Token)
	} else {
		req.Header.Set("Authorization", "Bearer "+a.Token)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	return resp, nil
}

// CheckStatus works like the package-level CheckStatus, but on a 401 it says
// which authentication methods were tried.
func (a *DCAuth) CheckStatus(resp *http.Response) error {
	if resp.StatusCode != http.StatusUnauthorized {
		return CheckStatus(resp)
	}
	if a.triedBoth {
		return fmt.Errorf("authentication failed (HTTP 401) – tried Bearer token and Basic auth as %q; "+
			"check the username and that the token (or password) is correct and has not expired", a.Username)
	}
	if a.Username == "" {
		return fmt.Errorf("authentication failed (HTTP 401) – Bearer token was rejected and no username is " +
			"saved for Basic auth fallback; run: bb auth login")
	}
	return fmt.Errorf("authentication failed (HTTP 401) – check that the token is correct and has not expired")
}
