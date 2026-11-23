// Package cache contains provider's cache instance
package cache

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/akamai/terraform-provider-akamai/v12/pkg/log"
	"github.com/allegro/bigcache/v2"
)

var deletedSentinel = []byte("__deleted__")

var (
	// ErrDisabled is returned when Get or Set is called on a disabled cache
	ErrDisabled = errors.New("cache disabled")
	// ErrEntryNotFound is returned when object under the given key does not exist
	ErrEntryNotFound = errors.New("cache entry not found")
)

var defaultCache = newCache(10 * time.Minute)

// Cache stores provider cache entries and controls whether caching is enabled.
type Cache struct {
	cache   *bigcache.BigCache
	enabled atomic.Bool
}

// BucketName can be used as a bucket argument to Set and Get functions
type BucketName string

// Name returns BucketID as a string
func (b BucketName) Name() string {
	return string(b)
}

// Bucket defines a contract for a bucket used to form a key
type Bucket interface {
	Name() string
}

func newCache(eviction time.Duration) *Cache {
	c, err := bigcache.NewBigCache(bigcache.DefaultConfig(eviction))
	if err != nil {
		panic(err)
	}

	return &Cache{cache: c}
}

// New returns an independent cache instance.
func New() *Cache {
	return newCache(10 * time.Minute)
}

// Default returns the process-global cache used by production code.
func Default() *Cache {
	return defaultCache
}

// Enable enables or disables this cache instance.
func (c *Cache) Enable(enabled bool) {
	c.enabled.Store(enabled)
}

// IsEnabled reports whether this cache instance is enabled.
func (c *Cache) IsEnabled() bool {
	return c.enabled.Load()
}

// Set sets the given value under the key in this cache instance.
func (c *Cache) Set(bucket Bucket, key string, val any) error {
	log := log.Get("cache", "CacheSet")

	if !c.enabled.Load() {
		log.Debug("cache disabled")
		return ErrDisabled
	}

	key = fmt.Sprintf("%s:%s", key, bucket.Name())

	data, err := json.Marshal(val)
	if err != nil {
		return fmt.Errorf("failed to marshal object to cache: %w", err)
	}

	log.Debugf("cache set for key %s [%d bytes]", key, len(data))

	return c.cache.Set(key, data)
}

// Del removes the value stored under the key from this cache instance.
func (c *Cache) Del(bucket Bucket, key string) error {
	log := log.Get("cache", "CacheDel")

	if !c.enabled.Load() {
		log.Debug("cache disabled")
		return ErrDisabled
	}

	key = fmt.Sprintf("%s:%s", key, bucket.Name())
	log.Debugf("cache delete for key %s", key)

	if err := c.cache.Delete(key); err != nil {
		if errors.Is(err, bigcache.ErrEntryNotFound) {
			return ErrEntryNotFound
		}
		return err
	}
	return nil
}

// Delete marks the value stored under key as deleted in this cache instance.
func (c *Cache) Delete(bucket Bucket, key string) error {
	log := log.Get("cache", "CacheDelete")

	if !c.enabled.Load() {
		log.Debug("cache disabled")
		return ErrDisabled
	}

	key = fmt.Sprintf("%s:%s", key, bucket.Name())
	log.Debugf("cache soft-delete for key %s", key)

	return c.cache.Set(key, deletedSentinel)
}

// Get returns value stored under the key from this cache instance.
func (c *Cache) Get(bucket Bucket, key string, out any) error {
	log := log.Get("cache", "CacheGet")

	if !c.enabled.Load() {
		log.Debug("cache disabled")
		return ErrDisabled
	}

	key = fmt.Sprintf("%s:%s", key, bucket.Name())

	data, err := c.cache.Get(key)
	if err != nil {
		if errors.Is(err, bigcache.ErrEntryNotFound) {
			log.Debugf("cache miss for key %s", key)
			return ErrEntryNotFound
		}
		return err
	}

	if bytes.Equal(data, deletedSentinel) {
		log.Debugf("cache entry deleted for key %s", key)
		return ErrEntryNotFound
	}

	log.Debugf("cache get for for key %s: [%d bytes]", key, len(data))

	return json.Unmarshal(data, out)
}
