package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

type Details struct {
	User  json.RawMessage
	Card  json.RawMessage
	Shelf []ShelfBook
	Errs  map[string]string
}

// Details collects user info, membership card, and shelf; refreshes once on ErrSessionExpired.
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

// collectDetails fetches the mobile shelf concurrently with web-bridged user+card info
// (cutting wall-clock latency from 4 serial RTTs down to 2 RTTs).
func (c *Client) collectDetails(ctx context.Context, creds *Credentials) (*Details, bool) {
	d := &Details{Shelf: []ShelfBook{}, Errs: map[string]string{}}
	var (
		mu      sync.Mutex
		expired bool
		wg      sync.WaitGroup
	)
	markExpired := func() {
		mu.Lock()
		expired = true
		mu.Unlock()
	}
	setErr := func(key string, err error) {
		mu.Lock()
		d.Errs[key] = err.Error()
		mu.Unlock()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		shelf, err := c.ShelfSync(ctx, creds)
		switch {
		case err == nil:
			mu.Lock()
			d.Shelf = shelf.Books
			mu.Unlock()
		case errors.Is(err, ErrSessionExpired):
			markExpired()
		default:
			setErr("shelf", err)
		}
	}()

	go func() {
		defer wg.Done()
		cookie, err := c.WebCookie(ctx, creds)
		switch {
		case errors.Is(err, ErrSessionExpired):
			markExpired()
			return
		case err != nil:
			setErr("session", err)
			return
		}
		var sub sync.WaitGroup
		sub.Add(2)
		go func() {
			defer sub.Done()
			data, err := c.WebUserInfo(ctx, cookie, creds.Vid)
			switch {
			case errors.Is(err, ErrSessionExpired):
				markExpired()
			case err != nil:
				setErr("user", err)
			default:
				mu.Lock()
				d.User = data
				mu.Unlock()
			}
		}()
		go func() {
			defer sub.Done()
			data, err := c.WebMemberCard(ctx, cookie)
			switch {
			case errors.Is(err, ErrSessionExpired):
				markExpired()
			case err != nil:
				setErr("card", err)
			default:
				mu.Lock()
				d.Card = data
				mu.Unlock()
			}
		}()
		sub.Wait()
	}()

	wg.Wait()
	if expired {
		return nil, true
	}
	return d, false
}
