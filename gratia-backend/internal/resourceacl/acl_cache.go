package resourceacl

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

const aclCacheTTL = 30 * time.Second

type aclCountHit struct {
	n   int64
	exp time.Time
}

var aclCountCache sync.Map

func resourceKey(resourceType string, resourceID uuid.UUID) string {
	return fmt.Sprintf("%s|%s", resourceType, resourceID.String())
}

func cachedACLCount(resourceType string, resourceID uuid.UUID) (int64, bool) {
	key := resourceKey(resourceType, resourceID)
	v, ok := aclCountCache.Load(key)
	if !ok {
		return 0, false
	}
	h := v.(aclCountHit)
	if time.Now().After(h.exp) {
		aclCountCache.Delete(key)
		return 0, false
	}
	return h.n, true
}

func storeACLCount(resourceType string, resourceID uuid.UUID, n int64) {
	aclCountCache.Store(resourceKey(resourceType, resourceID), aclCountHit{
		n:   n,
		exp: time.Now().Add(aclCacheTTL),
	})
}

// InvalidateResourceACL drops cached ACL row counts (call after PutResourceACL).
func InvalidateResourceACL(resourceType string, resourceID uuid.UUID) {
	aclCountCache.Delete(resourceKey(resourceType, resourceID))
}

// InvalidateAllResourceACL clears the in-process ACL count cache.
func InvalidateAllResourceACL() {
	aclCountCache.Range(func(k, _ any) bool {
		aclCountCache.Delete(k)
		return true
	})
}
