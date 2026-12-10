package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type ShelfBook struct {
	BookID string `json:"bookId"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Cover  string `json:"cover"`
	Intro  string `json:"intro"`
	Format string `json:"format"`
}

type ShelfSync struct {
	Books []ShelfBook `json:"books"`
}

// ShelfSync fetches the shelf in a single JSON pass (checking errCode and decoding books together).
func (c *Client) ShelfSync(ctx context.Context, creds *Credentials) (*ShelfSync, error) {
	if creds == nil || creds.AccessToken == "" {
		return nil, fmt.Errorf("凭据不完整,无法获取书架")
	}
	body, status, err := c.mobileRaw(ctx, creds, http.MethodGet, "/shelf/sync", nil, "获取书架失败")
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("获取书架失败: HTTP %d", status)
	}
	var resp struct {
		errEnvelope
		Books []ShelfBook `json:"books"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("书架响应解析失败: %w", err)
	}
	if err := resp.errEnvelope.check(); err != nil {
		return nil, err
	}
	// Filter out non-book entries (e.g. audiobook albums with empty bookId) in place.
	books := resp.Books[:0]
	for _, b := range resp.Books {
		if b.BookID != "" {
			books = append(books, b)
		}
	}
	return &ShelfSync{Books: books}, nil
}
