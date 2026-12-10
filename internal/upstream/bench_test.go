package upstream

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func BenchmarkReadPayloadSign(b *testing.B) {
	for b.Loop() {
		p := readPayload("3300060341", 12, 600, 33)
		p["rt"] = 30
		p["ts"] = int64(1700000000000)
		p["rn"] = 42
		p["sg"] = sha256Hex("170000000000042" + readSignatureKey)
		_ = signPayload(p)
	}
}

func BenchmarkCalcHash(b *testing.B) {
	for b.Loop() {
		_ = calcHash("3300060341")
		_ = calcHash("0")
	}
}

func BenchmarkGetWebAppID(b *testing.B) {
	for b.Loop() {
		_ = getWebAppID(webUserAgent)
	}
}

type staticRT struct {
	body []byte
}

func (rt staticRT) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(rt.body)),
	}, nil
}

func BenchmarkShelfSyncUnmarshal(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`{"errCode":0,"books":[`)
	for i := range 300 {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"bookId":"3300%06d","title":"书名 %d","author":"作者 %d","cover":"https://cdn.example.com/%d.jpg","intro":"简介内容示例 %d","format":"epub"}`, i, i, i, i, i)
	}
	sb.WriteString(`]}`)
	c := &Client{HTTP: &http.Client{Transport: staticRT{body: []byte(sb.String())}}}
	creds := &Credentials{Vid: "1001", AccessToken: "at", RefreshToken: "rt", DeviceID: "dev"}
	ctx := context.Background()

	b.ResetTimer()
	for b.Loop() {
		s, err := c.ShelfSync(ctx, creds)
		if err != nil || len(s.Books) != 300 {
			b.Fatalf("ShelfSync: err=%v len=%d", err, len(s.Books))
		}
	}
}
