package upstream

import (
	"context"
	"encoding/json"
	"errors"
)

// Details is the result of one aggregated details collection.
// Errs records per-source failures (e.g. user/card stay empty when web bridging
// fails) without affecting the other sources.
type Details struct {
	User  json.RawMessage
	Card  json.RawMessage
	Shelf []ShelfBook
	Errs  map[string]string
}

// Details collects user info, membership card, and shelf.
// If any source reports an expired session, refresh once with refreshToken;
// rotated credentials are persisted through OnRefresh.
func (c *Client) Details(ctx context.Context, creds *Credentials) (*Details, error) {
	if d, expired := c.collectDetails(ctx, creds); !expired {
		return d, nil
	}
	next, err := c.Refresh(ctx, creds)
	if err != nil {
		return nil, errors.New("凭据已过期且续期失败,请重新扫码登录")
	}
	d, expired := c.collectDetails(ctx, next)
	if expired {
		return nil, errors.New("凭据已失效,请重新扫码登录")
	}
	return d, nil
}

// collectDetails collects the three sources in order; any expired session makes
// it return expired=true.
func (c *Client) collectDetails(ctx context.Context, creds *Credentials) (*Details, bool) {
	d := &Details{Shelf: []ShelfBook{}, Errs: map[string]string{}}

	// Shelf: mobile endpoint, called directly with the current credentials.
	shelf, err := c.ShelfSync(ctx, creds)
	switch {
	case err == nil:
		d.Shelf = shelf.Books
	case errors.Is(err, ErrSessionExpired):
		return nil, true
	default:
		d.Errs["shelf"] = err.Error()
	}

	// User/card: web endpoints, so bridge a web session first.
	cookie, err := c.WebCookie(ctx, creds)
	switch {
	case errors.Is(err, ErrSessionExpired):
		return nil, true
	case err != nil:
		d.Errs["session"] = err.Error()
		return d, false
	}
	for _, part := range []struct {
		name  string
		dst   *json.RawMessage
		fetch func() (json.RawMessage, error)
	}{
		{"user", &d.User, func() (json.RawMessage, error) { return c.WebUserInfo(ctx, cookie, creds.Vid) }},
		{"card", &d.Card, func() (json.RawMessage, error) { return c.WebMemberCard(ctx, cookie) }},
	} {
		data, err := part.fetch()
		switch {
		case errors.Is(err, ErrSessionExpired):
			return nil, true
		case err != nil:
			d.Errs[part.name] = err.Error()
		default:
			*part.dst = data
		}
	}
	return d, false
}
