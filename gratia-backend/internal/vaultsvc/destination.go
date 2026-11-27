package vaultsvc

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ValidateDestination enforces mandatory HTTPS origins, methods, and path prefixes.
func ValidateDestination(d DestinationPolicy) error {
	if len(d.Origins) == 0 {
		return fmt.Errorf("%w: at least one destination origin required", ErrValidation)
	}
	if len(d.Methods) == 0 {
		return fmt.Errorf("%w: at least one method required", ErrValidation)
	}
	if len(d.PathPrefix) == 0 {
		return fmt.Errorf("%w: at least one path prefix required", ErrValidation)
	}
	for _, o := range d.Origins {
		if err := validateOrigin(o); err != nil {
			return err
		}
	}
	for _, m := range d.Methods {
		switch strings.ToUpper(strings.TrimSpace(m)) {
		case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD":
		default:
			return fmt.Errorf("%w: method %q not allowed", ErrValidation, m)
		}
	}
	for _, p := range d.PathPrefix {
		if !strings.HasPrefix(p, "/") {
			return fmt.Errorf("%w: path prefix must start with /", ErrValidation)
		}
		if strings.Contains(p, "..") {
			return fmt.Errorf("%w: path prefix traversal", ErrValidation)
		}
	}
	return nil
}

func validateOrigin(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%w: origin must be https://host[:port]", ErrValidation)
	}
	host := u.Hostname()
	if host == "" || net.ParseIP(host) != nil {
		return fmt.Errorf("%w: IP literals not allowed in origin", ErrValidation)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	if port != "443" && port != "8443" {
		// Keep narrow by default; operators can extend later.
		return fmt.Errorf("%w: port must be 443 or 8443 in v1", ErrValidation)
	}
	return nil
}

// MatchDestination checks a request URL against policy (exact host/port, method, path prefix).
func MatchDestination(d DestinationPolicy, method, rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Hostname() == "" {
		return fmt.Errorf("%w: only https URLs without userinfo/fragment allowed", ErrValidation)
	}
	if net.ParseIP(u.Hostname()) != nil {
		return fmt.Errorf("%w: IP literals not allowed", ErrValidation)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	hostport := u.Hostname() + ":" + port
	okOrigin := false
	for _, o := range d.Origins {
		ou, _ := url.Parse(o)
		op := ou.Port()
		if op == "" {
			op = "443"
		}
		if strings.EqualFold(ou.Hostname(), u.Hostname()) && op == port {
			okOrigin = true
			break
		}
	}
	if !okOrigin {
		return fmt.Errorf("%w: destination %s not allowed", ErrValidation, hostport)
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	okMethod := false
	for _, m := range d.Methods {
		if strings.ToUpper(strings.TrimSpace(m)) == method {
			okMethod = true
			break
		}
	}
	if !okMethod {
		return fmt.Errorf("%w: method not allowed", ErrValidation)
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	okPath := false
	for _, p := range d.PathPrefix {
		if strings.HasPrefix(path, p) {
			okPath = true
			break
		}
	}
	if !okPath {
		return fmt.Errorf("%w: path not allowed", ErrValidation)
	}
	return nil
}
