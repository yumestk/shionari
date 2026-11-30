package vndb

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	candidateFields = "title,alttitle,released,developers.name,image.thumbnail,image.sexual,image.votecount"
	detailFields    = "title,alttitle,aliases,released,developers.name,description,image.url,image.sexual,image.votecount"
	PreviewPrefix   = "/vndb-preview/"
	maxJSON         = 512 << 10
)

var (
	vnID       = regexp.MustCompile(`^v[1-9][0-9]{0,11}$`)
	drivePath  = regexp.MustCompile(`^[a-zA-Z]:[/\\]`)
	cdnPath    = regexp.MustCompile(`^/cv(\.t)?/[0-9]{2}/[0-9]+\.(jpg|jpeg|png|webp)$`)
	brackets   = regexp.MustCompile(`(?i)\[/?(?:b|i|u|s|url|quote|code|color|size|raw|spoiler)(?:=[^\]]*)?\]`)
	hiddenText = regexp.MustCompile(`(?is)\[(spoiler|img)(?:=[^\]]*)?\].*?(?:\[/(?:spoiler|img)\]|$)`)
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e Error) Error() string { return e.Message }

type Metadata struct {
	ID            string   `json:"id"`
	OriginalTitle string   `json:"originalTitle"`
	Aliases       []string `json:"aliases"`
	Developers    []string `json:"developers"`
	Released      string   `json:"released"`
}

type Candidate struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Developers    []string `json:"developers"`
	Year          string   `json:"year"`
	Preview       string   `json:"preview"`
}

type Detail struct {
	Metadata Metadata `json:"metadata"`
	Title    string   `json:"title"`
	Synopsis string   `json:"synopsis"`
	Ticket   string   `json:"ticket"`
	HasCover bool     `json:"hasCover"`
}

type ticket struct {
	expiry   time.Time
	detail   *Detail
	imageURL string
}

type Client struct {
	http     *http.Client
	endpoint string
	spacing  time.Duration
	request  chan struct{}
	images   chan struct{}
	next     time.Time
	mu       sync.Mutex
	tickets  map[string]ticket
}

func New(transport http.RoundTripper) *Client {
	return &Client{
		http: &http.Client{Transport: transport, Timeout: 9 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		endpoint: "https://api.vndb.org/kana/vn",
		spacing:  2 * time.Second,
		request:  make(chan struct{}, 1),
		images:   make(chan struct{}, 3),
		tickets:  make(map[string]ticket),
	}
}

type result struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"alttitle"`
	Aliases       []string `json:"aliases"`
	Released      string   `json:"released"`
	Description   string   `json:"description"`
	Developers    []struct {
		Name string `json:"name"`
	} `json:"developers"`
	Image *struct {
		URL       string   `json:"url"`
		Thumbnail string   `json:"thumbnail"`
		Sexual    *float64 `json:"sexual"`
		Votes     int      `json:"votecount"`
	} `json:"image"`
}

func (r result) metadata() Metadata {
	developers := []string{}
	for _, producer := range r.Developers {
		if producer.Name != "" {
			developers = append(developers, producer.Name)
		}
	}
	aliases := r.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	return Metadata{ID: r.ID, OriginalTitle: r.OriginalTitle, Aliases: aliases,
		Developers: developers, Released: releaseDate(r.Released)}
}

func releaseDate(raw string) string {
	if raw == "TBA" {
		return raw
	}
	for _, layout := range []string{"2006", "2006-01", time.DateOnly} {
		if len(layout) == len(raw) {
			if _, err := time.Parse(layout, raw); err == nil {
				return raw
			}
		}
	}
	return ""
}

func (r result) safeImage(thumbnail bool) string {
	if r.Image == nil || r.Image.Sexual == nil || *r.Image.Sexual < 0 || *r.Image.Sexual >= 1 || r.Image.Votes < 1 {
		return ""
	}
	source := r.Image.URL
	if thumbnail {
		source = r.Image.Thumbnail
	}
	if _, err := trustedImage(source); err != nil {
		return ""
	}
	return source
}

func (c *Client) Search(ctx context.Context, term string) ([]Candidate, error) {
	term = strings.TrimSpace(term)
	pathText := strings.TrimSpace(strings.Trim(term, "\"'"))
	if term == "" || utf8.RuneCountInString(term) > 160 ||
		strings.Contains(term, "\\") || strings.HasPrefix(pathText, "/") ||
		strings.HasPrefix(pathText, "~/") || strings.HasPrefix(strings.ToLower(pathText), "file:") ||
		drivePath.MatchString(pathText) || strings.IndexFunc(term, unicode.IsControl) >= 0 {
		return nil, Error{"VNDB_QUERY", "请输入作品名称或 VNDB ID。搜索词不能包含完整文件路径。"}
	}
	field, sort, limit := "search", "searchrank", 5
	if id := strings.ToLower(term); vnID.MatchString(id) {
		field, sort, limit, term = "id", "id", 1, id
	}
	rows, err := c.query(ctx, field, term, sort, limit, candidateFields)
	if err != nil {
		return nil, err
	}
	items := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		metadata := row.metadata()
		item := Candidate{ID: row.ID, Title: row.Title, OriginalTitle: row.OriginalTitle, Developers: metadata.Developers}
		if len(metadata.Released) >= 4 && metadata.Released != "TBA" {
			item.Year = metadata.Released[:4]
		}
		if source := row.safeImage(true); source != "" {
			item.Preview = PreviewPrefix + c.remember(ticket{imageURL: source})
		}
		items = append(items, item)
	}
	return items, nil
}

func (c *Client) Lookup(ctx context.Context, id string) (Detail, error) {
	if !vnID.MatchString(id) {
		return Detail{}, Error{"VNDB_QUERY", "请输入有效的 VNDB ID。"}
	}
	rows, err := c.query(ctx, "id", id, "id", 1, detailFields)
	if err != nil {
		return Detail{}, err
	}
	if len(rows) == 0 || rows[0].ID != id {
		return Detail{}, Error{"VNDB_EMPTY", "VNDB 没有找到这部作品。"}
	}
	row := rows[0]
	source := row.safeImage(false)
	detail := Detail{Metadata: row.metadata(), Title: row.Title, Synopsis: plainText(row.Description), HasCover: source != ""}
	detail.Ticket = c.remember(ticket{detail: &detail, imageURL: source})
	return detail, nil
}

func plainText(text string) string {
	// Treat all remaining text as text in React, including literal HTML.
	text = hiddenText.ReplaceAllString(text, "")
	return strings.TrimSpace(brackets.ReplaceAllString(text, ""))
}

func (c *Client) query(ctx context.Context, field, term, sort string, limit int, fields string) ([]result, error) {
	select {
	case c.request <- struct{}{}:
		defer func() { <-c.request }()
	case <-ctx.Done():
		return nil, requestError(ctx.Err())
	}
	if delay := time.Until(c.next); delay > 3*time.Second {
		return nil, Error{"VNDB_RATE_LIMIT", "VNDB 请求受限，请稍后再试。"}
	} else if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return nil, requestError(ctx.Err())
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, requestError(err)
	}
	c.next = time.Now().Add(c.spacing)
	payload, err := json.Marshal(struct {
		Filters [3]string `json:"filters"`
		Fields  string    `json:"fields"`
		Sort    string    `json:"sort"`
		Results int       `json:"results"`
	}{[3]string{field, "=", term}, fields, sort, limit})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Shionari/0.3 (+https://github.com/yumestk/shionari)")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, requestError(err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		c.next = cooldown(res.Header.Get("Retry-After"), time.Now())
		return nil, Error{"VNDB_RATE_LIMIT", "VNDB 请求受限，请稍后再试。"}
	case res.StatusCode >= 500:
		return nil, Error{"VNDB_SERVER", "VNDB 服务暂时不可用，可以继续手动添加。"}
	case res.StatusCode != http.StatusOK:
		return nil, Error{"VNDB_HTTP", "VNDB 拒绝了查询请求，可以继续手动添加。"}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxJSON+1))
	if err != nil {
		return nil, requestError(err)
	}
	var response struct {
		Results []result `json:"results"`
	}
	if len(body) > maxJSON || json.Unmarshal(body, &response) != nil || response.Results == nil || len(response.Results) > limit {
		return nil, responseError()
	}
	for _, row := range response.Results {
		if !vnID.MatchString(row.ID) || strings.TrimSpace(row.Title) == "" || (field == "id" && row.ID != term) {
			return nil, responseError()
		}
	}
	return response.Results, nil
}

func requestError(err error) error {
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return Error{"VNDB_CANCELLED", "已取消 VNDB 查询。"}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return Error{"VNDB_TIMEOUT", "VNDB 查询超时，可以继续手动添加。"}
	default:
		return Error{"VNDB_NETWORK", "无法连接 VNDB，可以继续手动添加。"}
	}
}

func responseError() error {
	return Error{"VNDB_RESPONSE", "无法解析 VNDB 返回的结果。"}
}

func cooldown(header string, now time.Time) time.Time {
	if seconds, err := strconv.ParseInt(header, 10, 32); err == nil && seconds > 0 {
		return now.Add(time.Duration(seconds) * time.Second)
	}
	if retry, err := http.ParseTime(header); err == nil && retry.After(now) {
		return retry
	}
	return now.Add(time.Minute)
}

func (c *Client) remember(value ticket) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	var oldest string
	for key, other := range c.tickets {
		if now.After(other.expiry) {
			delete(c.tickets, key)
			continue
		}
		if oldest == "" || other.expiry.Before(c.tickets[oldest].expiry) {
			oldest = key
		}
	}
	if len(c.tickets) >= 128 {
		delete(c.tickets, oldest)
	}
	key := rand.Text()
	value.expiry = now.Add(20 * time.Minute)
	c.tickets[key] = value
	return key
}

func (c *Client) cached(key string) (ticket, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.tickets[key]
	return value, ok && time.Now().Before(value.expiry)
}

func (c *Client) Confirmed(key string) (Detail, error) {
	value, ok := c.cached(key)
	if !ok || value.detail == nil {
		return Detail{}, Error{"VNDB_EXPIRED", "待确认的 VNDB 资料已过期，请重新选择候选。"}
	}
	return *value.detail, nil
}

func trustedImage(source string) (*url.URL, error) {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.Host != "t.vndb.org" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !cdnPath.MatchString(u.Path) {
		return nil, errors.New("untrusted VNDB image")
	}
	return u, nil
}

func (c *Client) DownloadCover(ctx context.Context, key string, limit int64) ([]byte, error) {
	value, ok := c.cached(key)
	if !ok || value.detail == nil || value.imageURL == "" {
		return nil, errors.New("VNDB cover unavailable")
	}
	return c.download(ctx, value.imageURL, limit)
}

func (c *Client) Preview(ctx context.Context, key string, limit int64) ([]byte, error) {
	value, ok := c.cached(key)
	if !ok || value.detail != nil {
		return nil, errors.New("VNDB preview unavailable")
	}
	return c.download(ctx, value.imageURL, limit)
}

func (c *Client) download(ctx context.Context, source string, limit int64) ([]byte, error) {
	u, err := trustedImage(source)
	if err != nil {
		return nil, err
	}
	select {
	case c.images <- struct{}{}:
		defer func() { <-c.images }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("VNDB image request failed")
	}
	if res.ContentLength > limit {
		return nil, errors.New("VNDB image exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("VNDB image exceeds size limit")
	}
	return data, err
}
