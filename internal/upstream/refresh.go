package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// refreshTimeout caps a single refresh request, independent of the caller's ctx.
	refreshTimeout = 20 * time.Second
)

// Refresh exchanges refreshToken for a new accessToken.
//
// The server may rotate refreshToken as well: an empty RefreshToken in the
// result means the old one is kept, a non-empty one means it was rotated.
// Callers must persist the returned credentials immediately; losing a rotated
// value means the user has to scan the QR code again.
func (c *Client) Refresh(ctx context.Context, creds *Credentials) (*Credentials, error) {
	if creds == nil || creds.RefreshToken == "" || creds.DeviceID == "" {
		return nil, errors.New("凭据不完整,无法刷新")
	}

	// Only one refresh per account may run at a time. The service may rotate
	// refreshToken, and consuming an old token twice lets a later request
	// overwrite the new credentials just saved by an earlier one.
	source := cloneCredentials(creds)
	for {
		c.refreshMu.Lock()
		if c.refreshes == nil {
			c.refreshes = make(map[string]*refreshCall)
		}
		call := c.refreshes[creds.Vid]
		if call != nil {
			select {
			case <-call.done:
				// The previous refresh finished successfully: if the caller's
				// credentials are not the latest generation, their refreshToken was
				// most likely consumed by that chain, so never send it to /login
				// again. Return the latest generation instead (all in-process
				// rotations go through this client and are persisted).
				// If the caller already holds the latest generation, this is a
				// normal expiry renewal, so perform a real refresh.
				if call.err == nil && !sameCredentials(call.next, source) {
					c.refreshMu.Unlock()
					return cloneCredentials(call.next), nil
				}
				call = nil
			default:
			}
		}
		if call != nil {
			c.refreshMu.Unlock()
			select {
			case <-call.done:
				if sameCredentials(call.source, source) {
					return cloneCredentials(call.next), call.err
				}
				// The current credentials have changed, meaning the earlier refresh
				// may have completed a rotation; retry after it exits so the account
				// never refreshes concurrently.
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		call = &refreshCall{source: source, done: make(chan struct{})}
		c.refreshes[creds.Vid] = call
		c.refreshMu.Unlock()

		// The server may rotate refreshToken once the request is sent: even if the
		// caller cancels midway (e.g. the browser disconnects), wait for the result
		// and persist it via OnRefresh; otherwise the new token is lost and the
		// user must rescan.
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
		next, err := c.refresh(rctx, creds)
		cancel()
		if err == nil && c.OnRefresh != nil {
			c.OnRefresh(cloneCredentials(next))
		}
		c.refreshMu.Lock()
		call.next, call.err, call.finished = cloneCredentials(next), err, time.Now()
		close(call.done)
		c.refreshMu.Unlock()
		return next, err
	}
}

func (c *Client) refresh(ctx context.Context, creds *Credentials) (*Credentials, error) {
	ts := unixMilli()
	random := randIntn(1000) + 1 // reference implementation draws 1..1000 for the refresh signature
	body, status, err := c.postJSON(ctx, BaseURL+"/login", versionHeaders(), map[string]any{
		"deviceId":     creds.DeviceID,
		"deviceName":   deviceName,
		"inBackground": 0,
		"kickType":     1,
		"random":       random,
		"refCgi":       "",
		"refreshToken": creds.RefreshToken,
		"signature":    sign(ts, creds.DeviceID, random),
		"timestamp":    ts,
		"trackId":      "",
		"deviceType":   deviceType,
	})
	if err != nil {
		return nil, fmt.Errorf("刷新请求失败: %w", err)
	}
	var resp loginResp
	_ = json.Unmarshal(body, &resp)
	if status != http.StatusOK || resp.AccessToken == "" {
		return nil, fmt.Errorf("刷新失败,refreshToken 可能已失效需要重新扫码: errCode=%s errMsg=%q (HTTP %d)",
			strings.TrimSpace(string(resp.ErrCode)), resp.ErrMsg, status)
	}
	next := &Credentials{
		Vid:          rawString(resp.Vid),
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		DeviceID:     creds.DeviceID,
	}
	if next.Vid == "" {
		next.Vid = creds.Vid
	}
	if next.Vid != creds.Vid {
		return nil, errors.New("刷新返回了另一个账号的凭据,拒绝写入")
	}
	if next.RefreshToken == "" {
		next.RefreshToken = creds.RefreshToken
	}
	return next, nil
}

func cloneCredentials(creds *Credentials) *Credentials {
	if creds == nil {
		return nil
	}
	copy := *creds
	return &copy
}

func sameCredentials(a, b *Credentials) bool {
	return a != nil && b != nil && a.Vid == b.Vid &&
		a.AccessToken == b.AccessToken && a.RefreshToken == b.RefreshToken && a.DeviceID == b.DeviceID
}
