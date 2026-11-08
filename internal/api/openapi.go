package api

import (
	"encoding/json"
	"net/http"
	"path"
	"reflect"
	"strconv"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3gen"
)

type openAPIParam struct {
	Name        string
	In          string
	Description string
	Required    bool
	Schema      *openapi3.Schema
}

type openAPIOperation struct {
	ID          string
	Method      string
	Path        string
	Tag         string
	Summary     string
	Description string
	Params      []openAPIParam
	Body        any
	Response    any
	ResponseIs  reflect.Kind
	Secure      bool
	Binary      bool
	Redirect    int
}

type openAPIBuilder struct {
	generator  *openapi3gen.Generator
	components openapi3.Components
}

func (s *server) openapiJSON(w http.ResponseWriter, _ *http.Request) {
	doc, err := buildOpenAPI()
	if err != nil {
		s.logger.Error("openapi build failed", "err", err.Error())
		s.fail(w, appError{status: http.StatusInternalServerError, message: "Internal server error"})
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=600")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func buildOpenAPI() (*openapi3.T, error) {
	builder := &openAPIBuilder{
		generator: openapi3gen.NewGenerator(
			openapi3gen.CreateComponentSchemas(openapi3gen.ExportComponentSchemasOptions{ExportComponentSchemas: true, ExportTopLevelSchema: true}),
			openapi3gen.CreateTypeNameGenerator(qualifiedTypeName),
		),
		components: openapi3.NewComponents(),
	}
	builder.components.Schemas = openapi3.Schemas{}
	builder.components.SecuritySchemes = openapi3.SecuritySchemes{
		"bearerAuth": &openapi3.SecuritySchemeRef{Value: openapi3.NewSecurityScheme().WithType("http").WithScheme("bearer")},
	}

	builder.addErrorSchema()

	doc := &openapi3.T{
		OpenAPI:    "3.1.0",
		Info:       &openapi3.Info{Title: "NeoWatch API", Version: Version, Description: "Russian-language media catalog, playback and tracking API."},
		Servers:    openapi3.Servers{{URL: "/"}},
		Paths:      openapi3.NewPaths(),
		Components: &builder.components,
		Tags: []*openapi3.Tag{
			{Name: "Catalog", Description: "Search, feeds and browse"},
			{Name: "Playback", Description: "Unified sources"},
			{Name: "Media", Description: "Details, credits, seasons and recommendations"},
			{Name: "Calendar", Description: "Release calendar"},
			{Name: "Collections", Description: "Editorial Kinopoisk collections"},
			{Name: "People", Description: "Actors and crew"},
			{Name: "Accounts", Description: "Neo ID sign-in, profile and tracking"},
			{Name: "System", Description: "Health and API description"},
		},
	}

	for _, operation := range append(contentOperations(), accountOperations()...) {
		if err := builder.addOperation(doc, operation); err != nil {
			return nil, err
		}
	}
	if err := openapi3.NewLoader().ResolveRefsIn(doc, nil); err != nil {
		return nil, err
	}
	return doc, nil
}

// Qualified names keep same-named types from different packages apart
// (media.Season vs playback.Season).
func qualifiedTypeName(value reflect.Type) string {
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Name() == "" {
		return ""
	}
	return path.Base(value.PkgPath()) + "." + value.Name()
}

func (b *openAPIBuilder) addErrorSchema() {
	schema := openapi3.NewObjectSchema()
	schema.Properties["success"] = &openapi3.SchemaRef{Value: openapi3.NewBoolSchema()}
	schema.Properties["error"] = &openapi3.SchemaRef{Value: openapi3.NewStringSchema()}
	schema.Required = []string{"success", "error"}
	b.components.Schemas["ErrorResponse"] = &openapi3.SchemaRef{Value: schema}
}

type openAPIPathItem struct {
	item *openapi3.PathItem
}

func (b *openAPIBuilder) addOperation(doc *openapi3.T, operation openAPIOperation) error {
	successSchema, err := b.successSchema(operation)
	if err != nil {
		return err
	}

	responses := openapi3.NewResponses()
	if operation.Redirect > 0 {
		responses.Set(strconv.Itoa(operation.Redirect), &openapi3.ResponseRef{Value: openapi3.NewResponse().WithDescription("Redirect to the client")})
	}
	if operation.Binary {
		imageResponse := openapi3.NewResponse().
			WithDescription("Image bytes").
			WithContent(openapi3.Content{"image/*": &openapi3.MediaType{Schema: &openapi3.SchemaRef{Value: openapi3.NewStringSchema().WithFormat("binary")}}})
		responses.Set(strconv.Itoa(http.StatusOK), &openapi3.ResponseRef{Value: imageResponse})
	} else {
		responses.Set(strconv.Itoa(http.StatusOK), &openapi3.ResponseRef{Value: jsonResponse("Successful response", successSchema)})
	}
	responses.Set(strconv.Itoa(http.StatusBadRequest), &openapi3.ResponseRef{Value: jsonResponse("Invalid request", b.ref("ErrorResponse"))})
	responses.Set(strconv.Itoa(http.StatusNotFound), &openapi3.ResponseRef{Value: jsonResponse("Not found", b.ref("ErrorResponse"))})
	responses.Set(strconv.Itoa(http.StatusBadGateway), &openapi3.ResponseRef{Value: jsonResponse("Upstream service unavailable", b.ref("ErrorResponse"))})

	parameters := make([]*openapi3.ParameterRef, 0, len(operation.Params))
	for _, param := range operation.Params {
		parameters = append(parameters, &openapi3.ParameterRef{Value: &openapi3.Parameter{
			Name:        param.Name,
			In:          param.In,
			Description: param.Description,
			Required:    param.Required,
			Schema:      &openapi3.SchemaRef{Value: param.Schema},
		}})
	}

	op := &openapi3.Operation{
		OperationID: operation.ID,
		Summary:     operation.Summary,
		Description: operation.Description,
		Tags:        []string{operation.Tag},
		Parameters:  parameters,
		Responses:   responses,
	}
	if operation.Secure {
		op.Security = &openapi3.SecurityRequirements{{"bearerAuth": []string{}}}
	}

	if operation.Body != nil {
		bodySchema, err := b.schemaRef(operation.Body)
		if err != nil {
			return err
		}
		op.RequestBody = &openapi3.RequestBodyRef{Value: &openapi3.RequestBody{
			Required: true,
			Content:  openapi3.Content{"application/json": &openapi3.MediaType{Schema: bodySchema}},
		}}
	}

	path := doc.Paths.Find(operation.Path)
	if path == nil {
		path = &openapi3.PathItem{}
		doc.Paths.Set(operation.Path, path)
	}
	path.SetOperation(operation.Method, op)
	return nil
}

func (b *openAPIBuilder) successSchema(operation openAPIOperation) (*openapi3.SchemaRef, error) {
	var data *openapi3.SchemaRef
	var err error

	switch {
	case operation.Response == nil:
		data = &openapi3.SchemaRef{Value: openapi3.NewObjectSchema()}
	case operation.ResponseIs == reflect.Slice:
		items, itemErr := b.schemaRefForType(reflect.TypeOf(operation.Response).Elem())
		err = itemErr
		array := openapi3.NewArraySchema()
		array.Items = items
		data = &openapi3.SchemaRef{Value: array}
	default:
		data, err = b.schemaRef(operation.Response)
	}
	if err != nil {
		return nil, err
	}

	schema := openapi3.NewObjectSchema()
	schema.Properties["success"] = &openapi3.SchemaRef{Value: openapi3.NewBoolSchema()}
	schema.Properties["data"] = data
	schema.Required = []string{"success", "data"}

	name := operation.ID + "Response"
	b.components.Schemas[name] = &openapi3.SchemaRef{Value: schema}
	return b.ref(name), nil
}

func (b *openAPIBuilder) ref(name string) *openapi3.SchemaRef {
	return openapi3.NewSchemaRef("#/components/schemas/"+name, nil)
}

func (b *openAPIBuilder) schemaRef(value any) (*openapi3.SchemaRef, error) {
	return b.schemaRefForType(reflect.TypeOf(value))
}

func (b *openAPIBuilder) schemaRefForType(value reflect.Type) (*openapi3.SchemaRef, error) {
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	return b.generator.NewSchemaRefForValue(reflect.Zero(value).Interface(), b.components.Schemas)
}

func jsonResponse(description string, schema *openapi3.SchemaRef) *openapi3.Response {
	response := openapi3.NewResponse().WithDescription(description)
	response.Content = openapi3.Content{"application/json": &openapi3.MediaType{Schema: schema}}
	return response
}
