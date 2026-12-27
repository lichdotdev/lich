// Package catalog downloads the catalog files lich reads from a server.
package catalog

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// Fetch reads url, at most limit bytes of it, and answers with its body and
// ETag. current is true, with no body, when the server says the copy etag
// names still is the one it has.
func Fetch(ctx context.Context, client *http.Client, url, etag string, limit int64) (body []byte, tag string, current bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", false, err
	}
	req.Header.Set("User-Agent", "lich")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified {
		return nil, "", true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", false, err
	}
	if int64(len(body)) > limit {
		return nil, "", false, fmt.Errorf("larger than the %d MiB lich accepts", limit>>20)
	}
	return body, resp.Header.Get("ETag"), false, nil
}
