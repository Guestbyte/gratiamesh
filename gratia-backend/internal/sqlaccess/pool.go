package sqlaccess

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gratia/internal/datasources"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	poolIdleTTL     = 10 * time.Minute
	poolMaxLifetime = 30 * time.Minute
	schemaCacheTTL  = 5 * time.Minute
)

type poolEntry struct {
	configHash string
	maxConns   int
	pool       *pgxpool.Pool
	lastUsed   time.Time
}

// PoolManager maintains bounded per-datasource pgxpool.Pool instances with
// config-hash invalidation and idle eviction.
type PoolManager struct {
	mu      sync.Mutex
	entries map[uuid.UUID]*poolEntry
}

var DefaultPoolManager = NewPoolManager()

func NewPoolManager() *PoolManager {
	return &PoolManager{entries: map[uuid.UUID]*poolEntry{}}
}

func (m *PoolManager) GetOrCreate(ctx context.Context, dsID uuid.UUID, decryptedConfig []byte, limits Limits) (*pgxpool.Pool, error) {
	sum := sha256.Sum256(decryptedConfig)
	cfgHash := hex.EncodeToString(sum[:])
	maxConns := limits.MaxConcurrent
	if maxConns <= 0 {
		maxConns = DefaultMaxConcurrent
	}
	if maxConns > CeilingMaxConcurrent {
		maxConns = CeilingMaxConcurrent
	}

	m.mu.Lock()
	m.evictIdleLocked(time.Now())
	if e, ok := m.entries[dsID]; ok {
		if e.configHash == cfgHash && e.maxConns == maxConns {
			e.lastUsed = time.Now()
			pool := e.pool
			m.mu.Unlock()
			return pool, nil
		}
		e.pool.Close()
		delete(m.entries, dsID)
	}
	m.mu.Unlock()

	params, err := datasources.ParsePostgresConfig(decryptedConfig)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ErrCodeConnectionUnavailable, err)
	}
	connCfg, err := datasources.BuildPostgresConnConfig(
		params,
		time.Duration(limits.ConnectTimeoutMs)*time.Millisecond,
		limits.StatementTimeoutMs,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ErrCodeConnectionUnavailable, err)
	}
	poolCfg, err := pgxpool.ParseConfig(connCfg.ConnString())
	if err != nil {
		return nil, fmt.Errorf("%s: invalid pool config", ErrCodeConnectionUnavailable)
	}
	poolCfg.ConnConfig = connCfg
	poolCfg.MaxConns = int32(maxConns)
	poolCfg.MinConns = 0
	poolCfg.MaxConnLifetime = poolMaxLifetime
	poolCfg.MaxConnIdleTime = poolIdleTTL

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ErrCodeConnectionUnavailable, err)
	}

	m.mu.Lock()
	if prev, ok := m.entries[dsID]; ok {
		prev.pool.Close()
	}
	m.entries[dsID] = &poolEntry{
		configHash: cfgHash,
		maxConns:   maxConns,
		pool:       pool,
		lastUsed:   time.Now(),
	}
	m.mu.Unlock()
	return pool, nil
}

func (m *PoolManager) Invalidate(dsID uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.entries[dsID]; ok {
		e.pool.Close()
		delete(m.entries, dsID)
	}
}

func (m *PoolManager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.entries {
		e.pool.Close()
		delete(m.entries, id)
	}
}

func (m *PoolManager) evictIdleLocked(now time.Time) {
	for id, e := range m.entries {
		if now.Sub(e.lastUsed) > poolIdleTTL {
			e.pool.Close()
			delete(m.entries, id)
		}
	}
}

type schemaCacheEntry struct {
	data      *IntrospectedSchema
	expiresAt time.Time
}

type SchemaCache struct {
	mu      sync.Mutex
	entries map[string]*schemaCacheEntry
}

var DefaultSchemaCache = NewSchemaCache()

func NewSchemaCache() *SchemaCache {
	return &SchemaCache{entries: map[string]*schemaCacheEntry{}}
}

func schemaCacheKey(dsID uuid.UUID, schemas []string, includeViews bool) string {
	cp := append([]string(nil), schemas...)
	for i := range cp {
		cp[i] = strings.ToLower(strings.TrimSpace(cp[i]))
	}
	sort.Strings(cp)
	v := "0"
	if includeViews {
		v = "1"
	}
	return dsID.String() + "|" + v + "|" + strings.Join(cp, ",")
}

func (c *SchemaCache) Get(dsID uuid.UUID, schemas []string, includeViews bool) (*IntrospectedSchema, bool) {
	key := schemaCacheKey(dsID, schemas, includeViews)
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Now().After(e.expiresAt) {
		delete(c.entries, key)
		return nil, false
	}
	return e.data, true
}

func (c *SchemaCache) Set(dsID uuid.UUID, schemas []string, includeViews bool, data *IntrospectedSchema) {
	key := schemaCacheKey(dsID, schemas, includeViews)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = &schemaCacheEntry{
		data:      data,
		expiresAt: time.Now().Add(schemaCacheTTL),
	}
}

func (c *SchemaCache) Invalidate(dsID uuid.UUID) {
	prefix := dsID.String() + "|"
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if strings.HasPrefix(k, prefix) {
			delete(c.entries, k)
		}
	}
}
