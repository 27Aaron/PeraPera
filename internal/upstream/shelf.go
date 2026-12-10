package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// ShelfBook holds the shelf-entry fields we care about; responses also include
// progress and grouping fields, which can be added as needed.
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

// ShelfSync fetches the shelf. It is a mobile endpoint: credentials go in the
// vid/accessToken headers and no signature is needed.
func (c *Client) ShelfSync(ctx context.Context, creds *Credentials) (*ShelfSync, error) {
	if creds == nil || creds.AccessToken == "" {
		return nil, fmt.Errorf("凭据不完整,无法获取书架")
	}
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	body, status, err := c.getJSON(ctx, BaseURL+"/shelf/sync", headers)
	if err != nil {
		return nil, fmt.Errorf("获取书架失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("获取书架失败: HTTP %d", status)
	}
	if err := checkBusinessCode(body); err != nil {
		return nil, err
	}
	var shelf ShelfSync
	if err := json.Unmarshal(body, &shelf); err != nil {
		return nil, fmt.Errorf("书架响应解析失败: %w", err)
	}
	// Responses may mix in non-book entries such as audiobook albums (no bookId);
	// filter them out.
	books := make([]ShelfBook, 0, len(shelf.Books))
	for _, b := range shelf.Books {
		if b.BookID != "" {
			books = append(books, b)
		}
	}
	shelf.Books = books
	return &shelf, nil
}
