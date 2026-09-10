package handlers

import (
	"net/http"
)

const securityTxtBody = `Contact: https://github.com/Guestbyte/gratiamesh/security/advisories/new
Preferred-Languages: en, es
Canonical: https://github.com/Guestbyte/gratiamesh/security/policy
Policy: https://github.com/Guestbyte/gratiamesh/blob/main/SECURITY.md
`

// SecurityTxt serves RFC 9116 security contact metadata.
func SecurityTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(securityTxtBody))
}
