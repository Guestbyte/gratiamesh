package server

import (
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

// registerWebhookRoutes wires inbound hook (public HMAC) and admin CRUD.
func (s *Server) registerWebhookRoutes(deps routeDeps) {
	triggerID := docs.PathParam("id", "UUID del webhook trigger")
	deliveryID := docs.PathParam("id", "UUID de la delivery")

	// Public inbound — no JWT; HMAC via X-Gratia-Signature + X-Gratia-Timestamp.
	s.registerRoute(http.MethodPost, "/api/v1/hooks/{id}", http.HandlerFunc(handlers.InboundWebhook), &docs.Route{
		Summary:     "Inbound webhook (HMAC)",
		Description: "Verifica firma Gratia, registra delivery e encola agent run async. Responde 202.",
		OperationID: "inboundWebhook",
		Tags:        []string{"Webhooks"},
		Parameters:  openapi3.Parameters{triggerID},
		Responses: map[int]docs.Response{
			http.StatusAccepted:     {Description: "Delivery accepted", Value: docs.GenericObject()},
			http.StatusUnauthorized: {Description: "Firma inválida", Value: docs.ErrorSchema()},
			http.StatusNotFound:     {Description: "Trigger no encontrado", Value: docs.ErrorSchema()},
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/webhooks/summary", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.WebhooksSummary)), &docs.Route{
		Summary:     "Resumen webhooks",
		OperationID: "webhooksSummary",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "KPIs", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/webhooks/triggers", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.ListWebhookTriggers)), &docs.Route{
		Summary:     "Listar webhook triggers",
		OperationID: "listWebhookTriggers",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/webhooks/triggers", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.CreateWebhookTrigger)), &docs.Route{
		Summary:     "Crear webhook trigger",
		Description: "Genera secret whsec_ (plaintext solo en esta respuesta).",
		OperationID: "createWebhookTrigger",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{
			http.StatusCreated:      {Description: "Trigger + secret", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/webhooks/triggers/{id}", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.GetWebhookTrigger)), &docs.Route{
		Summary:     "Detalle webhook trigger",
		OperationID: "getWebhookTrigger",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{triggerID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Trigger", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPatch, "/api/v1/webhooks/triggers/{id}", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.PatchWebhookTrigger)), &docs.Route{
		Summary:     "Actualizar webhook trigger",
		OperationID: "patchWebhookTrigger",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{triggerID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Trigger", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodPost, "/api/v1/webhooks/triggers/{id}/rotate-secret", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.RotateWebhookTriggerSecret)), &docs.Route{
		Summary:     "Rotar secret del trigger",
		OperationID: "rotateWebhookTriggerSecret",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{triggerID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Trigger + nuevo secret", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodDelete, "/api/v1/webhooks/triggers/{id}", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.DeleteWebhookTrigger)), &docs.Route{
		Summary:     "Eliminar webhook trigger",
		OperationID: "deleteWebhookTrigger",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{triggerID},
		Responses: map[int]docs.Response{
			http.StatusNoContent:    {Description: "Eliminado"},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/webhooks/triggers/{id}/deliveries", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.ListWebhookDeliveries)), &docs.Route{
		Summary:     "Deliveries de un trigger",
		OperationID: "listWebhookDeliveries",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{triggerID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Lista", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	s.registerRoute(http.MethodGet, "/api/v1/webhooks/deliveries/{id}", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.GetWebhookDelivery)), &docs.Route{
		Summary:     "Detalle delivery",
		OperationID: "getWebhookDelivery",
		Tags:        []string{"Webhooks"},
		Security:    []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Parameters:  openapi3.Parameters{deliveryID},
		Responses: map[int]docs.Response{
			http.StatusOK:           {Description: "Delivery", Value: docs.GenericObject()},
			http.StatusUnauthorized: docs.AuthRequired(),
		},
	})

	subID := docs.PathParam("id", "UUID de la subscription outbound")
	outDeliveryID := docs.PathParam("id", "UUID de la outbound delivery")

	s.registerRoute(http.MethodGet, "/api/v1/webhooks/subscriptions", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.ListWebhookSubscriptions)), &docs.Route{
		Summary: "Listar subscriptions outbound", OperationID: "listWebhookSubscriptions", Tags: []string{"Webhooks"},
		Security:  []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Lista", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/webhooks/subscriptions", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.CreateWebhookSubscription)), &docs.Route{
		Summary: "Crear subscription outbound", OperationID: "createWebhookSubscription", Tags: []string{"Webhooks"},
		Security:  []openapi3.SecurityRequirement{docs.BearerRequirement()},
		Responses: map[int]docs.Response{http.StatusCreated: {Description: "Subscription + secret", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/webhooks/subscriptions/{id}", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.GetWebhookSubscription)), &docs.Route{
		Summary: "Detalle subscription", OperationID: "getWebhookSubscription", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{subID},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Subscription", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPatch, "/api/v1/webhooks/subscriptions/{id}", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.PatchWebhookSubscription)), &docs.Route{
		Summary: "Actualizar subscription", OperationID: "patchWebhookSubscription", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{subID},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Subscription", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/webhooks/subscriptions/{id}/rotate-secret", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.RotateWebhookSubscriptionSecret)), &docs.Route{
		Summary: "Rotar secret subscription", OperationID: "rotateWebhookSubscriptionSecret", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{subID},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Nuevo secret", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodDelete, "/api/v1/webhooks/subscriptions/{id}", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.DeleteWebhookSubscription)), &docs.Route{
		Summary: "Eliminar subscription", OperationID: "deleteWebhookSubscription", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{subID},
		Responses: map[int]docs.Response{http.StatusNoContent: {Description: "Eliminado"}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/webhooks/subscriptions/{id}/test", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.TestWebhookSubscription)), &docs.Route{
		Summary: "Test subscription (webhook.test)", OperationID: "testWebhookSubscription", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{subID},
		Responses: map[int]docs.Response{http.StatusAccepted: {Description: "Accepted", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/webhooks/subscriptions/{id}/deliveries", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.ListWebhookOutboundDeliveries)), &docs.Route{
		Summary: "Deliveries outbound", OperationID: "listWebhookOutboundDeliveries", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{subID},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Lista", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodGet, "/api/v1/webhooks/outbound-deliveries/{id}", deps.withPerm("webhooks.read")(http.HandlerFunc(handlers.GetWebhookOutboundDelivery)), &docs.Route{
		Summary: "Detalle outbound delivery", OperationID: "getWebhookOutboundDelivery", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{outDeliveryID},
		Responses: map[int]docs.Response{http.StatusOK: {Description: "Delivery", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
	s.registerRoute(http.MethodPost, "/api/v1/webhooks/outbound-deliveries/{id}/retry", deps.withPerm("webhooks.manage")(http.HandlerFunc(handlers.RetryWebhookOutboundDelivery)), &docs.Route{
		Summary: "Reintentar outbound delivery", OperationID: "retryWebhookOutboundDelivery", Tags: []string{"Webhooks"},
		Security: []openapi3.SecurityRequirement{docs.BearerRequirement()}, Parameters: openapi3.Parameters{outDeliveryID},
		Responses: map[int]docs.Response{http.StatusAccepted: {Description: "Reencolado", Value: docs.GenericObject()}, http.StatusUnauthorized: docs.AuthRequired()},
	})
}
