package browser

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
)

const (
	// iconMaxBytes caps the PNG a page hands back; a 32px one is a few KB.
	iconMaxBytes = 64 << 10
	// iconsKept bounds the cache; past it, it starts over.
	iconsKept = 256
)

var errNoIcon = errors.New("no such icon; the page's icon changed or was dropped from the cache")

// iconCache holds the icons pages declared, by key, for every browser of the
// backend.
type iconCache struct {
	mu   sync.Mutex
	pngs map[string][]byte
}

var icons = &iconCache{pngs: map[string][]byte{}}

// store keeps a page's icon PNG and returns the key BrowserIcon reads it by.
func (c *iconCache) store(pngData []byte) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pngs) >= iconsKept {
		clear(c.pngs)
	}
	sum := sha256.Sum256(pngData)
	key := hex.EncodeToString(sum[:8])
	c.pngs[key] = pngData
	return key
}

func (c *iconCache) png(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.pngs[key]
	return b, ok
}
