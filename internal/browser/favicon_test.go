package browser

import "testing"

func TestIconCacheAnswersAStoredIconByItsKey(t *testing.T) {
	c := &iconCache{pngs: map[string][]byte{}}
	key := c.store([]byte("png"))
	if again := c.store([]byte("png")); again != key || key == "" {
		t.Fatalf("keys %q and %q for the same icon", key, again)
	}
	if data, ok := c.png(key); !ok || string(data) != "png" {
		t.Fatalf("png(%q) = %q, %v", key, data, ok)
	}
	if _, ok := c.png("missing"); ok {
		t.Fatal("an unknown key answered an icon")
	}
}
