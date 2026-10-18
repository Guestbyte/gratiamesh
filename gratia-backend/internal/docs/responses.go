package docs

// Reusable Response builders for OpenAPI route documentation.
//
// These helpers exist to keep route registration in internal/server/
// concise: a typical handler shares the same error responses (401, 403,
// 502 toward Bifrost). Centralising the wording also keeps OpenAPI output
// consistent across domains.

// AuthRequired returns the standard 401 response used by every authenticated route.
func AuthRequired() Response {
	return Response{Description: "Sesi?n inv?lida", Value: ErrorSchema()}
}

// AdminRequired returns the standard 403 response for endpoints restricted to admins.
func AdminRequired() Response {
	return Response{Description: "Requiere admin", Value: ErrorSchema()}
}

// BadRequest returns the standard 400 response for malformed payloads.
func BadRequest() Response {
	return Response{Description: "Solicitud inv?lida", Value: ErrorSchema()}
}

// BifrostBadGateway returns the standard 502 response when upstream Bifrost fails.
func BifrostBadGateway() Response {
	return Response{Description: "Error al contactar Bifrost", Value: ErrorSchema()}
}
