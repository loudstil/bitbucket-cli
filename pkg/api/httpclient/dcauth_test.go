package httpclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// basicOnlyServer accepts only Basic user:tok and counts requests by auth type.
func basicOnlyServer(t *testing.T, bearerHits, basicHits *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			*bearerHits++
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		*basicHits++
		if u, p, ok := r.BasicAuth(); !ok || u != "user" || p != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		w.Write(body)
	}))
}

func TestDCAuth_BearerAccepted(t *testing.T) {
	var basicHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			basicHits++
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a := NewDCAuth("user", "tok")
	resp, err := a.Do(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d, want 200", resp.StatusCode)
	}
	if basicHits != 0 {
		t.Errorf("expected no Basic retry, got %d", basicHits)
	}
}

func TestDCAuth_FallsBackToBasicAndRemembers(t *testing.T) {
	var bearerHits, basicHits int
	srv := basicOnlyServer(t, &bearerHits, &basicHits)
	defer srv.Close()

	a := NewDCAuth("user", "tok")
	for i := 0; i < 2; i++ {
		resp, err := a.Do(http.MethodPost, srv.URL, []byte(`{"x":1}`))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("call %d status: got %d, want 200", i, resp.StatusCode)
		}
		if string(got) != `{"x":1}` {
			t.Errorf("call %d: body not resent on retry, server got %q", i, got)
		}
	}
	if bearerHits != 1 || basicHits != 2 {
		t.Errorf("hits: bearer=%d basic=%d, want bearer=1 basic=2", bearerHits, basicHits)
	}
}

func TestDCAuth_BothRejected(t *testing.T) {
	var bearerHits, basicHits int
	srv := basicOnlyServer(t, &bearerHits, &basicHits)
	defer srv.Close()

	a := NewDCAuth("user", "wrong")
	resp, err := a.Do(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	err = a.CheckStatus(resp)
	if err == nil || !strings.Contains(err.Error(), "tried Bearer token and Basic auth") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDCAuth_NoUsernameNoFallback(t *testing.T) {
	var bearerHits, basicHits int
	srv := basicOnlyServer(t, &bearerHits, &basicHits)
	defer srv.Close()

	a := NewDCAuth("", "tok")
	resp, err := a.Do(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if basicHits != 0 {
		t.Errorf("expected no Basic retry without username, got %d", basicHits)
	}
	if err := a.CheckStatus(resp); err == nil || !strings.Contains(err.Error(), "no username") {
		t.Errorf("unexpected error: %v", err)
	}
}
