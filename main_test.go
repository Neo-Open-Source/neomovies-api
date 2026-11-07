package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/open-runtimes/types-for-go/v4/openruntimes"
)

func TestRequestFromPrefersRawRequest(t *testing.T) {
	raw := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/search?q=test", nil)

	request := requestFrom(openruntimes.Context{Req: openruntimes.ContextRequest{Raw: raw}})
	if request != raw {
		t.Fatal("raw request must be used as-is")
	}
}

func TestRequestFromBuildsFallbackRequest(t *testing.T) {
	ctx := openruntimes.Context{Req: openruntimes.ContextRequest{
		Method:      http.MethodPost,
		Path:        "/api/v1/graphql",
		QueryString: "a=1",
		Headers:     map[string]string{"content-type": "application/json"},
	}}
	ctx.Req.SetBodyBinary([]byte(`{"query":"{ health }"}`))

	request := requestFrom(ctx)
	if request.Method != http.MethodPost || request.URL.Path != "/api/v1/graphql" || request.URL.RawQuery != "a=1" {
		t.Fatalf("request = %s %s?%s", request.Method, request.URL.Path, request.URL.RawQuery)
	}
	body := make([]byte, 64)
	n, _ := request.Body.Read(body)
	if !strings.Contains(string(body[:n]), "query") {
		t.Errorf("body = %q", body[:n])
	}
}

func TestRecorderKeepsStatusAndHeaders(t *testing.T) {
	recorder := newRecorder()
	recorder.Header().Set("Content-Type", "application/json")
	recorder.WriteHeader(http.StatusCreated)
	recorder.Write([]byte(`{"ok":true}`))

	if recorder.status != http.StatusCreated || recorder.body.String() != `{"ok":true}` {
		t.Fatalf("recorder = %+v", recorder)
	}
}
