// Web reading-report protocol: POST /web/book/read.
// The signing algorithm (sg/s) and appId generation replicate the service's web
// frontend and are byte-for-byte aligned with the community reference
// implementation; do not modify them.
package upstream

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// readSignatureKey is the fixed sg salt the web endpoint still accepts (verified
// against the live service): responses commonly return {succ:1,synckey:...}
// without a readerToken, in which case this is the fallback; a readerToken,
// when present, takes precedence.
const readSignatureKey = "3c5c8717f3daf09iop3423zafeqoi"

// ReaderSession is one web reading session.
type ReaderSession struct {
	Token string
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// getWebAppID deterministically derives the web appId (wb...h...) from the
// User-Agent; the same UA always yields the same appId, matching frontend behavior.
func getWebAppID(ua string) string {
	parts := strings.Split(ua, " ")
	n := len(parts)
	if n > 12 {
		n = 12
	}
	rnd1 := ""
	for _, p := range parts[:n] {
		rnd1 += strconv.Itoa(len(p) % 10)
	}
	num := int64(0)
	for _, ch := range ua {
		num = (131*num + int64(ch)) & 0x7FFFFFFF
	}
	rnd2 := strconv.FormatInt(num, 10)
	if len(rnd2) > 16 {
		rnd2 = rnd2[:16]
	}
	return "wb" + rnd1 + "h" + rnd2
}

// calcHash is the frontend's obfuscated encoding for identifiers such as
// bookId/chapterUid: MD5 head and tail plus hex chunks, either per decimal
// segment (digits) or per character (non-digits).
func calcHash(value string) string {
	dataMD5 := md5Hex(value)
	result := dataMD5[:3]
	isDigits := value != "" && strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) == -1
	kind := "4"
	var chunks []string
	if isDigits {
		kind = "3"
		for i := 0; i < len(value); i += 9 {
			end := i + 9
			if end > len(value) {
				end = len(value)
			}
			// ParseUint drops leading zeros, matching Python int().
			n, err := strconv.ParseUint(value[i:end], 10, 64)
			if err != nil {
				n = 0
			}
			chunks = append(chunks, strconv.FormatUint(n, 16))
		}
	} else {
		var sb strings.Builder
		for _, r := range value {
			sb.WriteString(strconv.FormatInt(int64(r), 16))
		}
		chunks = append(chunks, sb.String())
	}
	result += kind + "2" + dataMD5[len(dataMD5)-2:]
	for i, chunk := range chunks {
		length := strconv.FormatInt(int64(len(chunk)), 16)
		if len(length) < 2 {
			length = "0" + length
		}
		result += length + chunk
		if i < len(chunks)-1 {
			result += "g"
		}
	}
	if len(result) < 20 {
		result += dataMD5[:20-len(result)]
	}
	return result + md5Hex(result)[:3]
}

// signPayload computes the parameter signature s: an SDBM variant hash over all
// key-sorted, URL-encoded parameters.
func signPayload(payload map[string]any) string {
	keys := make([]string, 0, len(payload))
	for k := range payload {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		// Matches Python quote(s, safe=''): spaces become %20, not +.
		escaped := strings.ReplaceAll(url.QueryEscape(fmt.Sprint(payload[k])), "+", "%20")
		parts = append(parts, k+"="+escaped)
	}
	raw := strings.Join(parts, "&")
	runes := []rune(raw)
	n1, n2 := int64(0x15051505), int64(0x15051505)
	for i := len(runes) - 1; i > 0; i -= 2 {
		n1 = (n1 ^ (int64(runes[i]) << ((len(runes) - i) % 30))) & 0x7FFFFFFF
		n2 = (n2 ^ (int64(runes[i-1]) << (i % 30))) & 0x7FFFFFFF
	}
	return strconv.FormatInt(n1+n2, 16)
}

func readPayload(bookID string, chapterUID, offset, percent int) map[string]any {
	return map[string]any{
		"appId": getWebAppID(webUserAgent),
		"b":     calcHash(bookID),
		"c":     calcHash(strconv.Itoa(chapterUID)),
		"ci":    chapterUID,
		"co":    offset,
		"ct":    time.Now().Unix(),
		"dy":    0,
		"fm":    "epub",
		"pc":    calcHash("0"),
		"pr":    percent,
		"ps":    calcHash("0"),
		"sm":    "",
	}
}

// readInit establishes a web reading session and obtains a readerToken.
func (c *Client) readInit(ctx context.Context, cookie, bookID string, chapterUID, offset, percent int) (*ReaderSession, error) {
	payload := readPayload(bookID, chapterUID, offset, percent)
	payload["s"] = signPayload(payload)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	data, status, err := c.do(ctx, http.MethodPost, webBaseURL+"/web/book/read", map[string]string{
		"User-Agent": webUserAgent, "cookie": cookie, "content-type": "application/json; charset=UTF-8",
	}, body)
	if err != nil {
		return nil, fmt.Errorf("阅读会话初始化失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("阅读会话初始化失败: HTTP %d", status)
	}
	var resp struct {
		ReaderToken string `json:"readerToken"`
		Token       string `json:"token"`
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
		if err := checkBusinessCode(data); err != nil {
			return nil, err
		}
		var okResp struct {
			Succ    json.RawMessage `json:"succ"`
			Synckey json.RawMessage `json:"synckey"`
		}
		if err := json.Unmarshal(data, &okResp); err != nil || (len(okResp.Succ) == 0 && len(okResp.Synckey) == 0) {
			return nil, errors.New("阅读会话响应缺少 readerToken")
		}
		token = readSignatureKey
	}
	return &ReaderSession{Token: token}, nil
}

// readHeartbeat sends one reading heartbeat (rt seconds) and reports whether the
// server counted it (a synckey is present).
func (c *Client) readHeartbeat(ctx context.Context, cookie string, session *ReaderSession, bookID string, chapterUID, offset, percent, rt int) (bool, error) {
	if session == nil || session.Token == "" {
		return false, errors.New("阅读会话未初始化")
	}
	payload := readPayload(bookID, chapterUID, offset, percent)
	payload["rt"] = rt
	payload["ts"] = time.Now().UnixMilli()
	payload["rn"] = randIntn(1000)
	payload["sg"] = sha256Hex(fmt.Sprintf("%d%d%s", payload["ts"], payload["rn"], session.Token))
	payload["s"] = signPayload(payload)

	body, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	data, status, err := c.do(ctx, http.MethodPost, webBaseURL+"/web/book/read", map[string]string{
		"User-Agent":   webUserAgent,
		"cookie":       cookie,
		"content-type": "application/json; charset=UTF-8",
	}, body)
	if err != nil {
		return false, fmt.Errorf("阅读上报失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return false, ErrSessionExpired
	}
	if status != http.StatusOK {
		return false, fmt.Errorf("阅读上报失败: HTTP %d", status)
	}
	var resp map[string]json.RawMessage
	if err := json.Unmarshal(data, &resp); err != nil {
		return false, fmt.Errorf("阅读上报响应不是 JSON: %w", err)
	}
	// Matching the reference implementation: only a synckey means this interval
	// was credited.
	_, hasSucc := resp["succ"]
	_, hasSyncKey := resp["synckey"]
	if !hasSucc && !hasSyncKey {
		// Most likely an expired session; let the caller renew and retry.
		var envelope struct {
			ErrCode json.Number `json:"errCode"`
			ErrMsg  string      `json:"errMsg"`
		}
		_ = json.Unmarshal(data, &envelope)
		if envelope.ErrCode.String() == "-2012" {
			return false, ErrSessionExpired
		}
	}
	return hasSyncKey, nil
}

// ChapterUIDs fetches a book's chapter UID list (web endpoint, used by reading
// sessions to advance chapters).
func (c *Client) ChapterUIDs(ctx context.Context, cookie, bookID string) ([]int, error) {
	body, err := json.Marshal(map[string]any{"bookIds": []string{bookID}})
	if err != nil {
		return nil, err
	}
	data, status, err := c.do(ctx, http.MethodPost, webBaseURL+"/web/book/chapterInfos", map[string]string{
		"User-Agent":   webUserAgent,
		"cookie":       cookie,
		"content-type": "application/json; charset=UTF-8",
	}, body)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("章节信息失败: HTTP %d", status)
	}
	// The business-code check is mandatory: when the Cookie is dead but the
	// gateway returns 200 with errCode -2012, skipping it silently degrades to
	// "chapter 1 only" and downstream needs an extra round before recovery triggers.
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	var resp struct {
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
	// Fall back to chapter 1 when the chapter list is unavailable: reading reports
	// do not strictly require the chapter to exist.
	return []int{1}, nil
}
