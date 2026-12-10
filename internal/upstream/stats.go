// Reading data queries: book-coin balance.
package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// PayBalance queries the book-coin balance (balance for regular coins,
// giftBalance for gifted ones). The parameters are the official app's fixed
// combination; missing ones are rejected with -2003. An expired session
// returns ErrSessionExpired.
func (c *Client) PayBalance(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	payload := map[string]any{
		"pf":            weeklyPF,
		"zoneid":        1,
		"release":       1,
		"noSnapshot":    0,
		"requireExpiry": 1,
	}
	data, status, err := c.postJSON(ctx, BaseURL+"/pay/balance", headers, payload)
	if err != nil {
		return nil, fmt.Errorf("书币余额请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("书币余额请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}
