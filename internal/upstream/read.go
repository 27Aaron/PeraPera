// Web reading-report protocol: POST /web/book/read.
// The signing algorithm (sg/s) and appId generation replicate the service's web
// frontend and match the reference implementation byte for byte.
package upstream

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const readSignatureKey = "3c5c8717f3daf09iop3423zafeqoi"

var (
	defaultWebAppID = getWebAppID(webUserAgent)
	calcHashZero    = calcHash("0")
)

type ReaderSession struct {
	Token string
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// getWebAppID deterministically derives the web appId (wb...h...) from the User-Agent.
func getWebAppID(ua string) string {
	var buf [40]byte
	out := append(buf[:0], 'w', 'b')
	// Count lengths of the first 12 space-separated tokens without allocating a slice.
	for i, start, count := 0, 0, 0; count < 12; i++ {
		if i == len(ua) || ua[i] == ' ' {
			out = append(out, byte('0'+(i-start)%10))
			count++
			if i == len(ua) {
				break
			}
			start = i + 1
		}
	}
	out = append(out, 'h')
	var num int64
	for _, ch := range ua {
		num = (131*num + int64(ch)) & 0x7FFFFFFF
	}
	var numBuf [20]byte
	rnd2 := strconv.AppendInt(numBuf[:0], num, 10)
	if len(rnd2) > 16 {
		rnd2 = rnd2[:16]
	}
	out = append(out, rnd2...)
	return string(out)
}

// calcHash computes the frontend's obfuscated encoding for bookId/chapterUid.
func calcHash(value string) string {
	sum := md5.Sum([]byte(value))
	var md5Buf [32]byte
	hex.Encode(md5Buf[:], sum[:])

	isDigits := len(value) > 0
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			isDigits = false
			break
		}
	}

	var out [96]byte
	b := append(out[:0], md5Buf[:3]...)
	if isDigits {
		b = append(b, '3', '2')
		b = append(b, md5Buf[30], md5Buf[31])
		var chunkBuf [16]byte
		for i := 0; i < len(value); i += 9 {
			if i > 0 {
				b = append(b, 'g')
			}
			end := min(i+9, len(value))
			n, _ := strconv.ParseUint(value[i:end], 10, 64)
			chunk := strconv.AppendUint(chunkBuf[:0], n, 16)
			b = appendHexLen2(b, len(chunk))
			b = append(b, chunk...)
		}
	} else {
		b = append(b, '4', '2')
		b = append(b, md5Buf[30], md5Buf[31])
		var hexChars []byte
		for _, r := range value {
			hexChars = strconv.AppendInt(hexChars, int64(r), 16)
		}
		b = appendHexLen2(b, len(hexChars))
		b = append(b, hexChars...)
	}
	if len(b) < 20 {
		b = append(b, md5Buf[:20-len(b)]...)
	}
	sum2 := md5.Sum(b)
	var tail [32]byte
	hex.Encode(tail[:], sum2[:])
	b = append(b, tail[:3]...)
	return string(b)
}

func appendHexLen2(dst []byte, n int) []byte {
	var tmp [16]byte
	h := strconv.AppendInt(tmp[:0], int64(n), 16)
	if len(h) < 2 {
		dst = append(dst, '0')
	}
	return append(dst, h...)
}

// signPayload computes the SDBM-variant parameter signature s over key-sorted, URL-encoded params.
func signPayload(payload map[string]any) string {
	keys := make([]string, 0, len(payload))
	for k := range payload {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf [512]byte
	raw := buf[:0]
	for i, k := range keys {
		if i > 0 {
			raw = append(raw, '&')
		}
		raw = append(raw, k...)
		raw = append(raw, '=')
		raw = appendValueEscaped(raw, payload[k])
	}
	// Keys and percent-encoded values are pure ASCII when keys are ASCII; fall back to runes only if needed.
	ascii := true
	for _, b := range raw {
		if b >= 0x80 {
			ascii = false
			break
		}
	}
	n1, n2 := int64(0x15051505), int64(0x15051505)
	if ascii {
		n := len(raw)
		for i := n - 1; i > 0; i -= 2 {
			n1 = (n1 ^ (int64(raw[i]) << ((n - i) % 30))) & 0x7FFFFFFF
			n2 = (n2 ^ (int64(raw[i-1]) << (i % 30))) & 0x7FFFFFFF
		}
	} else {
		runes := []rune(string(raw))
		n := len(runes)
		for i := n - 1; i > 0; i -= 2 {
			n1 = (n1 ^ (int64(runes[i]) << ((n - i) % 30))) & 0x7FFFFFFF
			n2 = (n2 ^ (int64(runes[i-1]) << (i % 30))) & 0x7FFFFFFF
		}
	}
	return strconv.FormatInt(n1+n2, 16)
}

func appendValueEscaped(dst []byte, v any) []byte {
	switch x := v.(type) {
	case int:
		return strconv.AppendInt(dst, int64(x), 10)
	case int64:
		return strconv.AppendInt(dst, x, 10)
	case string:
		return appendQuote(dst, x)
	default:
		return appendQuote(dst, fmt.Sprint(v))
	}
}

// appendQuote matches strings.ReplaceAll(url.QueryEscape(s), "+", "%20") with zero extra allocations.
func appendQuote(dst []byte, s string) []byte {
	const upperhex = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			// Match Go's url.QueryEscape: '-' '_' '.' '~' are unreserved except '~' is escaped by QueryEscape.
			if c != '~' {
				dst = append(dst, c)
				continue
			}
		}
		if c == ' ' {
			dst = append(dst, '%', '2', '0')
			continue
		}
		dst = append(dst, '%', upperhex[c>>4], upperhex[c&0x0f])
	}
	return dst
}

func readPayload(bookID string, chapterUID, offset, percent int) map[string]any {
	return map[string]any{
		"appId": defaultWebAppID,
		"b":     calcHash(bookID),
		"c":     calcHash(strconv.Itoa(chapterUID)),
		"ci":    chapterUID,
		"co":    offset,
		"ct":    time.Now().Unix(),
		"dy":    0,
		"fm":    "epub",
		"pc":    calcHashZero,
		"pr":    percent,
		"ps":    calcHashZero,
		"sm":    "",
	}
}

func jsonTruthy(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s == "1" || s == `"1"` || s == "true"
}

func jsonHasSyncKey(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != "0" && s != `""` && s != "false"
}

// readInit establishes a web reading session and obtains a readerToken.
func (c *Client) readInit(ctx context.Context, cookie, bookID string, chapterUID, offset, percent int) (*ReaderSession, error) {
	payload := readPayload(bookID, chapterUID, offset, percent)
	payload["s"] = signPayload(payload)
	data, err := c.webPostJSON(ctx, "/web/book/read", cookie, payload, "阅读会话初始化失败")
	if err != nil {
		return nil, err
	}
	var resp struct {
		errEnvelope
		ReaderToken string          `json:"readerToken"`
		Token       string          `json:"token"`
		Succ        json.RawMessage `json:"succ"`
		Synckey     json.RawMessage `json:"synckey"`
		Data        struct {
			ReaderToken string `json:"readerToken"`
			Token       string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("阅读会话响应不是 JSON: %w", err)
	}
	token := resp.ReaderToken
	if token == "" {
		token = resp.Data.ReaderToken
	}
	if token == "" {
		token = resp.Token
	}
	if token == "" {
		token = resp.Data.Token
	}
	if token == "" {
		if err := resp.errEnvelope.check(); err != nil {
			return nil, err
		}
		if !jsonTruthy(resp.Succ) && !jsonHasSyncKey(resp.Synckey) {
			return nil, errors.New("阅读会话响应缺少 readerToken")
		}
		token = readSignatureKey
	}
	return &ReaderSession{Token: token}, nil
}

// readHeartbeat sends one reading heartbeat (rt seconds) and reports whether the server credited it.
func (c *Client) readHeartbeat(ctx context.Context, cookie string, session *ReaderSession, bookID string, chapterUID, offset, percent, rt int) (bool, error) {
	if session == nil || session.Token == "" {
		return false, errors.New("阅读会话未初始化")
	}
	ts := time.Now().UnixMilli()
	rn := randIntn(1000)
	var sgBuf [96]byte
	sgIn := strconv.AppendInt(sgBuf[:0], ts, 10)
	sgIn = strconv.AppendInt(sgIn, int64(rn), 10)
	sgIn = append(sgIn, session.Token...)
	sgSum := sha256.Sum256(sgIn)

	payload := readPayload(bookID, chapterUID, offset, percent)
	payload["rt"] = rt
	payload["ts"] = ts
	payload["rn"] = rn
	payload["sg"] = hex.EncodeToString(sgSum[:])
	payload["s"] = signPayload(payload)

	data, err := c.webPostJSON(ctx, "/web/book/read", cookie, payload, "阅读上报失败")
	if err != nil {
		return false, err
	}
	var resp struct {
		errEnvelope
		Succ    json.RawMessage `json:"succ"`
		Synckey json.RawMessage `json:"synckey"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return false, fmt.Errorf("阅读上报响应不是 JSON: %w", err)
	}
	if err := resp.errEnvelope.check(); err != nil {
		return false, err
	}
	return jsonHasSyncKey(resp.Synckey), nil
}

// ChapterUIDs fetches a book's chapter UID list (web endpoint).
func (c *Client) ChapterUIDs(ctx context.Context, cookie, bookID string) ([]int, error) {
	data, err := c.webPostJSON(ctx, "/web/book/chapterInfos", cookie, map[string]any{"bookIds": []string{bookID}}, "章节信息失败")
	if err != nil {
		return nil, err
	}
	var resp struct {
		errEnvelope
		Data []struct {
			BookID  string `json:"bookId"`
			Updated []struct {
				ChapterUID int `json:"chapterUid"`
			} `json:"updated"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	if err := resp.errEnvelope.check(); err != nil {
		return nil, err
	}
	for _, item := range resp.Data {
		if item.BookID == bookID && len(item.Updated) > 0 {
			uids := make([]int, 0, len(item.Updated))
			for _, ch := range item.Updated {
				if ch.ChapterUID > 0 {
					uids = append(uids, ch.ChapterUID)
				}
			}
			if len(uids) > 0 {
				return uids, nil
			}
		}
	}
	return []int{1}, nil
}
