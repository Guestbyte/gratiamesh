package runstep

import (
	"strings"
	"unicode"
)

// Normalize maps a locale tag to "en" or "es". Anything else is empty.
func Normalize(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return ""
	}
	if i := strings.IndexAny(tag, "-_"); i > 0 {
		tag = tag[:i]
	}
	switch tag {
	case "es", "en":
		return tag
	default:
		return ""
	}
}

// ResolveLocale picks en or es from the user message, then preference, then Accept-Language.
func ResolveLocale(message, preference, acceptLanguage string) string {
	fb := Normalize(preference)
	if fb == "" {
		fb = Normalize(firstAccept(acceptLanguage))
	}
	if fb == "" {
		fb = "en"
	}
	return Detect(message, fb)
}

func firstAccept(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	part := header
	if i := strings.Index(part, ","); i >= 0 {
		part = part[:i]
	}
	if i := strings.Index(part, ";"); i >= 0 {
		part = part[:i]
	}
	return strings.TrimSpace(part)
}

// Detect scores function words and Spanish letters. Low confidence keeps fallback.
func Detect(text, fallback string) string {
	fb := Normalize(fallback)
	if fb == "" {
		fb = "en"
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return fb
	}
	var es, en int
	for _, r := range text {
		switch r {
		case 'ñ', 'Ñ', '¿', '¡', 'á', 'é', 'í', 'ó', 'ú', 'Á', 'É', 'Í', 'Ó', 'Ú', 'ü', 'Ü':
			es += 2
		}
	}
	for _, w := range words(text) {
		if _, ok := esWords[w]; ok {
			es++
		}
		if _, ok := enWords[w]; ok {
			en++
		}
	}
	if es == 0 && en == 0 {
		return fb
	}
	if es >= en+1 && es >= 2 {
		return "es"
	}
	if en >= es+1 && en >= 2 {
		return "en"
	}
	if es > en {
		return "es"
	}
	if en > es {
		return "en"
	}
	return fb
}

func words(text string) []string {
	var b strings.Builder
	var out []string
	flush := func() {
		if b.Len() == 0 {
			return
		}
		out = append(out, b.String())
		b.Reset()
	}
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

var esWords = map[string]struct{}{
	"el": {}, "la": {}, "los": {}, "las": {}, "una": {}, "unos": {}, "unas": {},
	"de": {}, "que": {}, "en": {}, "para": {}, "por": {}, "con": {}, "del": {}, "al": {},
	"es": {}, "son": {}, "esta": {}, "este": {}, "como": {}, "pero": {},
	"hola": {}, "gracias": {}, "quiero": {}, "consulta": {}, "necesito": {},
	"donde": {}, "cual": {}, "tambien": {}, "hay": {}, "tiene": {}, "puedes": {},
	"favor": {}, "sobre": {}, "cuando": {}, "porque": {}, "mensaje": {},
}

var enWords = map[string]struct{}{
	"the": {}, "an": {}, "of": {}, "to": {}, "and": {}, "in": {}, "for": {},
	"with": {}, "is": {}, "are": {}, "was": {}, "this": {}, "that": {}, "from": {},
	"on": {}, "please": {}, "what": {}, "where": {}, "how": {}, "can": {}, "you": {},
	"need": {}, "want": {}, "about": {}, "when": {}, "because": {}, "message": {},
}

// Label renders platform copy for a step kind.
func Label(locale string, step Step) string {
	name := strings.TrimSpace(step.Display)
	if name == "" {
		name = Prettify(step.Tool)
	}
	if name == "" {
		name = strings.TrimSpace(step.Agent)
	}
	if name == "" {
		name = "step"
	}
	if Normalize(locale) == "es" {
		return spanishLabel(step.Kind, name)
	}
	return englishLabel(step.Kind, name)
}

func englishLabel(kind, name string) string {
	switch kind {
	case "tool_start":
		return "Running " + name + "…"
	case "tool_end":
		return "Finished " + name
	case "tool_error":
		return name + " failed"
	case "tool_invalid_args":
		return "Invalid arguments for " + name
	case "delegate_start":
		return "Delegating to " + name + "…"
	case "delegate_end":
		return name + " finished"
	case "hitl_pending":
		return "Waiting for approval to run " + name + "…"
	case "hitl_approved":
		return name + " approved"
	case "hitl_rejected":
		return name + " was rejected"
	case "hitl_expired":
		return "Approval for " + name + " timed out"
	case "guardrail_stop":
		return "Stopped: " + name
	default:
		return name
	}
}

func spanishLabel(kind, name string) string {
	switch kind {
	case "tool_start":
		return "Ejecutando " + name + "…"
	case "tool_end":
		return name + " completada"
	case "tool_error":
		return "Error en " + name
	case "tool_invalid_args":
		return "Argumentos no válidos para " + name
	case "delegate_start":
		return "Delegando en " + name + "…"
	case "delegate_end":
		return name + " ha terminado"
	case "hitl_pending":
		return "Esperando confirmación para " + name + "…"
	case "hitl_approved":
		return name + " aprobada"
	case "hitl_rejected":
		return name + " rechazada"
	case "hitl_expired":
		return "La confirmación de " + name + " ha caducado"
	case "guardrail_stop":
		return "Detenido: " + name
	default:
		return name
	}
}
