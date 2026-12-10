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

const refreshTimeout = 20 * time.Second

// Refresh exchanges refreshToken for a new accessToken, coalescing concurrent refreshes per vid.
// Callers presenting a generation already consumed by an earlier refresh immediately receive the
// latest generation with zero /login calls; callers presenting the latest generation (or a fresh
// re-login credential) perform a real refresh.
func (c *Client) Refresh(ctx context.Context, creds *Credentials) (*Credentials, error) {
	if creds == nil || creds.Vid == "" || creds.RefreshToken == "" || creds.DeviceID == "" {
		return nil, errors.New("凭据不完整,无法刷新")
	}
	source := *creds
	for {
		c.refreshMu.Lock()
		if c.refreshes == nil {
			c.refreshes = make(map[string]*refreshState)
		}
		st := c.refreshes[source.Vid]
		if st == nil {
			st = &refreshState{}
			c.refreshes[source.Vid] = st
		}
		if st.inFlight != nil {
			call := st.inFlight
			c.refreshMu.Unlock()
			select {
			case <-call.done:
				if call.source == source {
					return cloneCredentials(call.next), call.err
				}
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		// Only reuse st.latest when source is a proven previously-consumed generation:
		// a fresh re-login credential is NOT in st.consumed and will perform a real refresh.
		if st.latest != nil && *st.latest != source {
			if _, wasConsumed := st.consumed[source]; wasConsumed {
				latest := cloneCredentials(st.latest)
				c.refreshMu.Unlock()
				return latest, nil
			}
		}
		// Never start a brand-new /login rotation if the caller's context is already canceled.
		if err := ctx.Err(); err != nil {
			c.refreshMu.Unlock()
			return nil, err
		}
		call := &refreshCall{source: source, done: make(chan struct{})}
		st.inFlight = call
		c.refreshWG.Add(1)
		c.refreshMu.Unlock()

		next, err := c.runRefresh(ctx, st, call)
		return next, err
	}
}

func (c *Client) runRefresh(ctx context.Context, st *refreshState, call *refreshCall) (next *Credentials, err error) {
	defer c.refreshWG.Done()
	defer func() {
		c.refreshMu.Lock()
		call.next, call.err = cloneCredentials(next), err
		if err == nil && next != nil {
			if st.consumed == nil {
				st.consumed = make(map[Credentials]struct{})
			}
			// Bound consumed set size so long-running processes do not grow unboundedly.
			if len(st.consumed) >= 32 {
				clear(st.consumed)
			}
			st.consumed[call.source] = struct{}{}
			st.latest = cloneCredentials(next)
		}
		if st.inFlight == call {
			st.inFlight = nil
		}
		close(call.done)
		c.refreshMu.Unlock()
	}()

	// Once /login is initiated, complete and persist even if the caller disconnects midway.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer cancel()
	src := call.source
	next, err = c.refresh(rctx, &src)
	if err == nil && c.OnRefresh != nil {
		c.OnRefresh(cloneCredentials(next))
	}
	return next, err
}

func (c *Client) refresh(ctx context.Context, creds *Credentials) (*Credentials, error) {
	ts := unixMilli()
	random := randIntn(1000) + 1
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
	cp := *creds
	return &cp
}

func sameCredentials(a, b *Credentials) bool {
	return a != nil && b != nil && *a == *b
}
