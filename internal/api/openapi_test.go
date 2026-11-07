package api

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
)

func TestOpenAPIIncludesEveryOperation(t *testing.T) {
	doc, err := buildOpenAPI()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("validate: %v", err)
	}

	for _, operation := range append(contentOperations(), accountOperations()...) {
		pathItem := doc.Paths.Value(operation.Path)
		if pathItem == nil {
			t.Errorf("%s %s: path missing", operation.Method, operation.Path)
			continue
		}
		if operationFor(pathItem, operation.Method) == nil {
			t.Errorf("%s %s: operation missing", operation.Method, operation.Path)
		}
	}

	if count := doc.Paths.Len(); count < 30 {
		t.Errorf("paths = %d, want all API routes", count)
	}
}

func TestOpenAPIHasTypedDataSchemas(t *testing.T) {
	doc, err := buildOpenAPI()
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if _, ok := doc.Components.Schemas["catalog.SearchResult"]; !ok {
		t.Error("catalog.SearchResult schema missing")
	}
	if _, ok := doc.Components.Schemas["playback.Media"]; !ok {
		t.Error("playback.Media schema missing")
	}
	if _, ok := doc.Components.Schemas["searchResponse"]; !ok {
		t.Error("search response envelope missing")
	}
}

func operationFor(pathItem *openapi3.PathItem, method string) *openapi3.Operation {
	switch method {
	case "GET":
		return pathItem.Get
	case "POST":
		return pathItem.Post
	case "PUT":
		return pathItem.Put
	case "PATCH":
		return pathItem.Patch
	case "DELETE":
		return pathItem.Delete
	}
	return nil
}

func TestRoutesAndOpenAPIAgree(t *testing.T) {
	handler := NewHandler(nil, nil, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router, ok := handler.(chi.Router)
	if !ok {
		t.Fatal("handler is not a chi router")
	}

	doc, err := buildOpenAPI()
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	spec := map[string]bool{}
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			spec[strings.ToUpper(method)+" "+path] = true
		}
	}

	for _, route := range router.Routes() {
		for method := range route.Handlers {
			key := method + " " + route.Pattern
			if !spec[key] {
				t.Errorf("route %s has no OpenAPI operation", key)
			}
			delete(spec, key)
		}
	}
	for key := range spec {
		t.Errorf("OpenAPI operation %s has no route", key)
	}
}
