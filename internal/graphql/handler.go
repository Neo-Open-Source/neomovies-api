package graphql

import (
	"context"
	_ "embed"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	gql "github.com/graph-gophers/graphql-go"

	"openruntimes/handler/internal/calendar"
	"openruntimes/handler/internal/catalog"
	"openruntimes/handler/internal/media"
	"openruntimes/handler/internal/pages"
	"openruntimes/handler/internal/playback"
)

//go:embed schema.gql
var schemaText string

const (
	maxBodyBytes    = 1 << 20
	defaultDeadline = 20 * time.Second
)

type Handler struct {
	schema *gql.Schema
	logger *slog.Logger
}

func NewHandler(catalogService *catalog.Service, pageReader *pages.Reader, player *playback.Service, mediaService *media.Service, calendarService *calendar.Service, logger *slog.Logger) (*Handler, error) {
	schema, err := gql.ParseSchema(schemaText, &Resolver{
		CatalogService:  catalogService,
		Pages:           pageReader,
		MediaService:    mediaService,
		PlaybackService: player,
		CalendarService: calendarService,
	}, gql.UseFieldResolvers())
	if err != nil {
		return nil, err
	}
	return &Handler{schema: schema, logger: logger}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.fail(w, http.StatusMethodNotAllowed, "GraphQL accepts POST")
		return
	}

	var request struct {
		Query         string         `json:"query"`
		OperationName *string        `json:"operationName"`
		Variables     map[string]any `json:"variables"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&request); err != nil {
		h.fail(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if request.Query == "" {
		h.fail(w, http.StatusBadRequest, "query is required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), defaultDeadline)
	defer cancel()

	operationName := ""
	if request.OperationName != nil {
		operationName = *request.OperationName
	}

	response := h.schema.Exec(ctx, request.Query, operationName, request.Variables)
	w.Header().Set("Content-Type", "application/json")
	if len(response.Errors) > 0 {
		w.WriteHeader(http.StatusOK)
	}
	_ = json.NewEncoder(w).Encode(response)
}

func (h *Handler) fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": message}}})
}
