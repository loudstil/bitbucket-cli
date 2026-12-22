package httpclient

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerbose_LogsFallbackWithoutSecrets(t *testing.T) {
	var bearerHits, basicHits int
	srv := basicOnlyServer(t, &bearerHits, &basicHits)
	defer srv.Close()

	var buf bytes.Buffer
	SetVerbose(&buf)
	defer SetVerbose(nil)

	const secret = "s3cr3t-token-value"
	a := NewDCAuth("user", secret)
	resp, err := a.Do(http.MethodGet, srv.URL+"/rest/api/1.0/repos", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	out := buf.String()
	t.Log("\n" + out)
	for _, want := range []string{
		"> GET " + srv.URL + "/rest/api/1.0/repos",
		"> auth: Bearer token (18 chars)",
		"< 401 Unauthorized",
		"retrying with Basic auth as \"user\"",
		"> auth: Basic as \"user\" (secret 18 chars)",
		"Basic auth also rejected",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose output missing %q", want)
		}
	}
	if strings.Contains(out, secret) {
		t.Error("verbose output contains the token")
	}
}

func TestVerbose_LogsErrorBody(t *testing.T) {
	srv := httptestServer(http.StatusUnauthorized, `{"errors":[{"message":"Authentication failed. Please check your credentials and try again."}]}`)
	defer srv.Close()

	var buf bytes.Buffer
	SetVerbose(&buf)
	defer SetVerbose(nil)

	resp, err := DoBearerGet(srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	out := buf.String()
	if !strings.Contains(out, "< body: {\"errors\"") || !strings.Contains(out, "< WWW-Authenticate: Bearer") {
		t.Errorf("unexpected verbose output:\n%s", out)
	}
}

func TestVerbose_OffByDefault(t *testing.T) {
	if _, ok := Client.Transport.(*loggingTransport); ok {
		t.Fatal("logging transport installed without SetVerbose")
	}
}

func httptestServer(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="Atlassian Bitbucket"`)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
}
