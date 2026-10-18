package configbundle

import (
	"sync"
	"time"
)

// Ephemeral passphrase store for mode-C exports that run as background jobs
// on the same process that accepted the HTTP request. Never persisted to DB.
// Cross-pod: prefer running encrypted exports inline on the API (see handlers).

type pendingPass struct {
	value     string
	expiresAt time.Time
}

var (
	passMu   sync.Mutex
	passByID = map[string]pendingPass{}
)

const passTTL = 15 * time.Minute

// RememberPassphrase stores a passphrase until TakePassphrase or expiry.
func RememberPassphrase(exportID, passphrase string) {
	if exportID == "" || passphrase == "" {
		return
	}
	passMu.Lock()
	defer passMu.Unlock()
	sweepExpiredPassphrases()
	passByID[exportID] = pendingPass{value: passphrase, expiresAt: time.Now().Add(passTTL)}
}

// TakePassphrase returns and deletes the stored passphrase.
func TakePassphrase(exportID string) (string, bool) {
	passMu.Lock()
	defer passMu.Unlock()
	sweepExpiredPassphrases()
	p, ok := passByID[exportID]
	if !ok {
		return "", false
	}
	delete(passByID, exportID)
	if time.Now().After(p.expiresAt) {
		return "", false
	}
	return p.value, true
}

// sweepExpiredPassphrases drops entries whose TTL passed. Callers hold passMu.
// Bounded map (exports are rare); an O(n) sweep is cheaper than a timer.
func sweepExpiredPassphrases() {
	now := time.Now()
	for id := range passByID {
		if now.After(passByID[id].expiresAt) {
			delete(passByID, id)
		}
	}
}
