// Reading data queries: book-coin balance.
package upstream

import (
	"context"
	"encoding/json"
	"net/http"
)

func (c *Client) PayBalance(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	return c.mobileAPI(ctx, creds, http.MethodPost, "/pay/balance", map[string]any{
		"pf": weeklyPF, "zoneid": 1, "release": 1, "noSnapshot": 0, "requireExpiry": 1,
	}, "书币余额请求失败")
}
