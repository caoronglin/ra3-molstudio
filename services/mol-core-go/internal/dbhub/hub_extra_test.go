package dbhub

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestQueryUpstreamWithoutNetwork(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    r,
		}, nil
	})
	status, ct, data, err := QueryUpstream("uniprot", "Q1W5S8")
	if err != nil || status != 200 || !strings.Contains(ct, "json") || string(data) != `{"ok":true}` {
		t.Fatalf("unexpected upstream result: %d %s %q %v", status, ct, data, err)
	}
	if _, _, _, err := QueryUpstream("unknown", "x"); err == nil {
		t.Fatal("unknown database should fail")
	}
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, io.ErrUnexpectedEOF
	})
	status, _, _, err = QueryUpstream("pdb", "5DXL")
	if err == nil || status != 502 {
		t.Fatalf("transport error should map to 502, got %d %v", status, err)
	}
}
