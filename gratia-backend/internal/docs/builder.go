package docs

import (
	"encoding/json"
	"errors"
	"gratia/internal/httpx"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3gen"
)

// BearerSecurityName es el identificador del esquema de seguridad Bearer JWT.
const BearerSecurityName = "bearerAuth"

// Builder mantiene la especificación OpenAPI en memoria y permite registrar rutas dinámicamente.
type Builder struct {
	mu        sync.RWMutex
	document  *openapi3.T
	generator *openapi3gen.Generator
}

// Route describe la metadata necesaria para documentar un endpoint HTTP.
type Route struct {
	Method      string
	Path        string
	Summary     string
	Description string
	OperationID string
	Tags        []string
	RequestBody *RequestBody
	Responses   map[int]Response
	Security    []openapi3.SecurityRequirement
	Parameters  openapi3.Parameters
}

// RequestBody describe el cuerpo de una petición HTTP.
type RequestBody struct {
	Description string
	Required    bool
	Value       interface{}
	ContentType string
}

// Response representa una respuesta HTTP documentada en OpenAPI.
type Response struct {
	Description string
	Value       interface{}
	ContentType string
}

// Option representa una opción de configuración del Builder.
type Option func(*Builder)

// WithServer añade un servidor documentado a la especificación OpenAPI.
func WithServer(url, description string) Option {
	return func(b *Builder) {
		if strings.TrimSpace(url) == "" {
			return
		}
		b.document.AddServer(&openapi3.Server{URL: url, Description: description})
	}
}

// NewBuilder crea una instancia de Builder con título y versión especificados.
func NewBuilder(title, version string, opts ...Option) *Builder {
	if title == "" {
		title = "GratiaMesh API"
	}
	if version == "" {
		version = "dev"
	}

	doc := &openapi3.T{
		OpenAPI: "3.0.3",
		Info: &openapi3.Info{
			Title:   title,
			Version: version,
		},
		Components: &openapi3.Components{
			SecuritySchemes: openapi3.SecuritySchemes{},
		},
		Paths: openapi3.NewPaths(),
	}

	builder := &Builder{
		document:  doc,
		generator: openapi3gen.NewGenerator(openapi3gen.UseAllExportedFields()),
	}

	for _, opt := range opts {
		opt(builder)
	}

	return builder
}

// EnableBearerAuth documenta un esquema de seguridad HTTP Bearer JWT.
func (b *Builder) EnableBearerAuth() {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.document.Components == nil {
		b.document.Components = &openapi3.Components{}
	}
	if b.document.Components.SecuritySchemes == nil {
		b.document.Components.SecuritySchemes = openapi3.SecuritySchemes{}
	}

	b.document.Components.SecuritySchemes[BearerSecurityName] = &openapi3.SecuritySchemeRef{
		Value: &openapi3.SecurityScheme{
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
			Description:  "Admite token Bearer o cookie gratia_access_token.",
		},
	}
}

// RegisterRoute agrega la metadata de un endpoint a la especificación OpenAPI.
func (b *Builder) RegisterRoute(route Route) error {
	method := strings.ToUpper(strings.TrimSpace(route.Method))
	if method == "" {
		return errors.New("docs: route method is required")
	}
	if route.Path == "" {
		return errors.New("docs: route path is required")
	}

	operation := &openapi3.Operation{
		Summary:     route.Summary,
		Description: route.Description,
		OperationID: route.OperationID,
		Tags:        append([]string(nil), route.Tags...),
	}

	if len(route.Security) > 0 {
		reqs := make(openapi3.SecurityRequirements, len(route.Security))
		copy(reqs, route.Security)
		operation.Security = &reqs
	}

	if len(route.Parameters) > 0 {
		operation.Parameters = append(operation.Parameters, route.Parameters...)
	}

	if route.RequestBody != nil {
		schemaRef, err := b.schemaRef(route.RequestBody.Value)
		if err != nil {
			return err
		}

		if schemaRef != nil {
			contentType := route.RequestBody.ContentType
			if contentType == "" {
				contentType = "application/json"
			}
			content := openapi3.NewContent()
			content[contentType] = &openapi3.MediaType{Schema: schemaRef}

			operation.RequestBody = &openapi3.RequestBodyRef{
				Value: &openapi3.RequestBody{
					Description: route.RequestBody.Description,
					Required:    route.RequestBody.Required,
					Content:     content,
				},
			}
		}
	}

	responses := openapi3.NewResponsesWithCapacity(len(route.Responses))
	if len(route.Responses) == 0 {
		responses.Set("200", &openapi3.ResponseRef{Value: openapi3.NewResponse().WithDescription("Success")})
	}

	for status, resp := range route.Responses {
		schemaRef, err := b.schemaRef(resp.Value)
		if err != nil {
			return err
		}

		description := resp.Description
		if strings.TrimSpace(description) == "" {
			description = "Success"
		}

		response := openapi3.NewResponse().WithDescription(description)
		if schemaRef != nil {
			contentType := resp.ContentType
			if contentType == "" {
				contentType = "application/json"
			}
			content := openapi3.NewContent()
			content[contentType] = &openapi3.MediaType{Schema: schemaRef}
			response.Content = content
		}

		responses.Set(strconv.Itoa(status), &openapi3.ResponseRef{Value: response})
	}

	operation.Responses = responses

	if method != http.MethodGet && method != http.MethodPost && method != http.MethodPut && method != http.MethodDelete && method != http.MethodPatch && method != http.MethodOptions && method != http.MethodHead {
		return errors.New("docs: unsupported method " + method)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.document.AddOperation(route.Path, method, operation)
	return nil
}

// Document devuelve una copia de la especificación OpenAPI actual.
func (b *Builder) Document() *openapi3.T {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.document
}

// JSONHandler expone la especificación OpenAPI como JSON.
func (b *Builder) JSONHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		b.mu.RLock()
		defer b.mu.RUnlock()

		data, err := json.MarshalIndent(b.document, "", "  ")
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "spec marshal failed")
			return
		}
		_, _ = w.Write(data)
	}
}

// schemaRef resuelve un SchemaRef a partir de un valor.
func (b *Builder) schemaRef(value interface{}) (*openapi3.SchemaRef, error) {
	if value == nil {
		return nil, nil
	}

	switch v := value.(type) {
	case *openapi3.SchemaRef:
		return v, nil
	case openapi3.SchemaRef:
		return &v, nil
	case *openapi3.Schema:
		return &openapi3.SchemaRef{Value: v}, nil
	case openapi3.Schema:
		schema := v
		return &openapi3.SchemaRef{Value: &schema}, nil
	default:
		return b.generator.NewSchemaRefForValue(value, nil)
	}
}

// BearerRequirement devuelve una requirement list para esquemas Bearer.
func BearerRequirement() openapi3.SecurityRequirement {
	return openapi3.SecurityRequirement{BearerSecurityName: []string{}}
}

// GenericObject devuelve un SchemaRef para un objeto JSON genérico.
func GenericObject() *openapi3.SchemaRef {
	schema := openapi3.NewObjectSchema()
	schema.WithAnyAdditionalProperties()
	return &openapi3.SchemaRef{Value: schema}
}

// GenericArray devuelve un SchemaRef para un arreglo de objetos JSON genéricos.
func GenericArray() *openapi3.SchemaRef {
	item := openapi3.NewObjectSchema()
	item.WithAnyAdditionalProperties()
	schema := openapi3.NewArraySchema()
	schema.Items = &openapi3.SchemaRef{Value: item}
	return &openapi3.SchemaRef{Value: schema}
}

// ErrorSchema devuelve un SchemaRef estandarizado para respuestas de error.
func ErrorSchema() *openapi3.SchemaRef {
	schema := openapi3.NewObjectSchema()
	schema.Properties = map[string]*openapi3.SchemaRef{
		"error": openapi3.NewStringSchema().NewRef(),
	}
	return &openapi3.SchemaRef{Value: schema}
}

// PathParam construye un parámetro de ruta obligatorio tipo string.
func PathParam(name, description string) *openapi3.ParameterRef {
	return &openapi3.ParameterRef{
		Value: &openapi3.Parameter{
			Name:        name,
			In:          openapi3.ParameterInPath,
			Required:    true,
			Description: description,
			Schema:      openapi3.NewStringSchema().NewRef(),
		},
	}
}

// HeaderParam construye un parámetro de header opcional tipo string.
func HeaderParam(name, description string) *openapi3.ParameterRef {
	return &openapi3.ParameterRef{
		Value: &openapi3.Parameter{
			Name:        name,
			In:          openapi3.ParameterInHeader,
			Required:    false,
			Description: description,
			Schema:      openapi3.NewStringSchema().NewRef(),
		},
	}
}
