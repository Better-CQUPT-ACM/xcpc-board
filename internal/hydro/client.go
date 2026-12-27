package hydro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"xcpc-board/internal/config"
	"xcpc-board/internal/model"
)

var contestPath = regexp.MustCompile(`^((?:/d/([a-zA-Z0-9_-]+))?/contest/([0-9a-fA-F]{24}))(?:/scoreboard(?:/default)?)?/?$`)

// One fetcher per contest owns the record cache. Only the authenticated
// server-side listener shares the HTTP cookie jar.
type Client struct {
	http               *http.Client
	loginURL           string
	boardURL           *url.URL
	domain, contestID  string
	username, password string
	records            map[string]judgeRecord
	recordLoginAfter   time.Time
	watched, reconcile atomic.Bool
}

func serverURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("Hydro 比赛地址无效")
	}
	local := strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, errors.New("Hydro 须使用 HTTPS，仅本机回环地址允许 HTTP")
	}
	if u.Opaque != "" || u.RawPath != "" {
		return nil, errors.New("Hydro 路径无效")
	}
	u.Host = strings.ToLower(u.Host)
	return u, nil
}

// Only an origin pinned by server configuration may receive the Hydro credentials.
func Origin(cfg config.Hydro) (string, error) {
	raw := cfg.Origin
	if raw == "" {
		raw = cfg.ContestURL
	}
	u, err := serverURL(raw)
	if err != nil {
		return "", err
	}
	if cfg.Origin != "" && (u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "") {
		return "", errors.New("HYDRO_ORIGIN 只能包含协议和站点域名或端口")
	}
	return u.Scheme + "://" + u.Host, nil
}

func (h *Client) ID() string  { return opaqueID(h.boardURL.String()) }
func (h *Client) URL() string { return strings.TrimSuffix(h.boardURL.String(), "/scoreboard") }

func New(cfg config.Hydro) (*Client, error) {
	u, err := serverURL(cfg.ContestURL)
	if err != nil {
		return nil, err
	}
	match := contestPath.FindStringSubmatch(u.Path)
	if match == nil {
		return nil, errors.New("请填写 Hydro 比赛页或普通榜单的完整地址")
	}
	if cfg.Password != "" && strings.TrimSpace(cfg.Username) == "" {
		return nil, errors.New("缺少 Hydro 登录账号")
	}
	origin := u.Scheme + "://" + u.Host
	if cfg.Origin != "" && origin != cfg.Origin {
		return nil, errors.New("比赛必须属于已配置的 Hydro 站点")
	}
	match[1] = strings.TrimSuffix(match[1], match[3]) + strings.ToLower(match[3])
	// Rebuild from the validated path, dropping copied query parameters such as realtime.
	boardURL := &url.URL{Scheme: u.Scheme, Host: u.Host, Path: match[1] + "/scoreboard"}
	jar, _ := cookiejar.New(nil)
	return &Client{
		http: &http.Client{
			Jar:           jar,
			Timeout:       12 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		loginURL: origin + "/login", boardURL: boardURL,
		domain: match[2], contestID: strings.ToLower(match[3]),
		username: cfg.Username, password: cfg.Password,
	}, nil
}

func (h *Client) request(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, errors.New("Hydro 请求地址无效")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", endpoint)
	if form != nil {
		req.Header.Set("Origin", req.URL.Scheme+"://"+req.URL.Host)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := h.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法连接 Hydro，请检查网络、证书或响应时间")
	}
	return res, nil
}

func (h *Client) login(ctx context.Context) error {
	form := url.Values{"uname": {h.username}, "password": {h.password}}
	res, err := h.request(ctx, h.loginURL, form)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return fmt.Errorf("Hydro 登录服务 HTTP %d", res.StatusCode)
	}
	var reply struct {
		URL   string
		Error json.RawMessage
	}
	if res.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&reply) == nil &&
		reply.URL != "" && !isLogin(reply.URL) && len(reply.Error) == 0 {
		for _, cookie := range res.Cookies() {
			if cookie.Name == "sid" && cookie.Value != "" && cookie.MaxAge >= 0 {
				return nil
			}
		}
	}
	return fmt.Errorf("%w：请检查 Hydro 账号、密码、二次验证及站点登录设置", model.ErrUnauthorized)
}

func isLogin(location string) bool {
	u, err := url.Parse(location)
	return err == nil && strings.HasSuffix(strings.TrimSuffix(u.Path, "/"), "/login")
}

var errExpired = errors.New("Hydro 会话失效")

func loginRequired(res *http.Response) bool {
	return res.StatusCode == http.StatusUnauthorized || isLogin(res.Header.Get("Location"))
}

func (h *Client) Fetch(ctx context.Context, includeRecords bool) (*model.Board, error) {
	if h.password == "" {
		board, err := h.fetchBoard(ctx, includeRecords)
		if errors.Is(err, errExpired) {
			return nil, fmt.Errorf("%w：榜单不开放游客访问，请配置授权账号", model.ErrUnauthorized)
		}
		return board, err
	}
	for _, cookie := range h.http.Jar.Cookies(h.boardURL) {
		if cookie.Name == "sid" {
			board, err := h.fetchBoard(ctx, includeRecords)
			if !errors.Is(err, errExpired) {
				return board, err
			}
			break
		}
	}
	if err := h.login(ctx); err != nil {
		return nil, err
	}
	board, err := h.fetchBoard(ctx, includeRecords)
	if errors.Is(err, errExpired) {
		return nil, fmt.Errorf("%w：该账号无法访问目标榜单", model.ErrUnauthorized)
	}
	return board, err
}

func (h *Client) fetchBoard(ctx context.Context, includeRecords bool) (*model.Board, error) {
	res, err := h.request(ctx, h.boardURL.String(), nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if loginRequired(res) {
		return nil, errExpired
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusForbidden {
		return nil, fmt.Errorf("Hydro 榜单 HTTP %d", res.StatusCode)
	}
	var payload hydroBoard
	err = json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&payload)
	if payload.Error != nil && (payload.Error.Name == "ContestNotLiveError" || payload.Error.Name == "ContestScoreboardHiddenError") {
		return h.pendingSchedule(ctx, &payload)
	}
	// Hydro 5.0.7 can signal expiry with HTTP 200 and a JSON login URL.
	if res.StatusCode == http.StatusForbidden || isLogin(payload.URL) {
		return nil, errExpired
	}
	if err != nil || payload.Error != nil || payload.URL != "" {
		return nil, errors.New("Hydro 未返回预期的普通榜单 JSON")
	}
	now := time.Now()
	b, err := h.parse(&payload, now)
	if err == nil {
		// A site may use a custom hostname instead of a /d/<domain> prefix.
		if h.domain == "" {
			h.domain = payload.Tdoc.DomainID
		}
		if includeRecords && h.password != "" && len(b.Players) > 0 {
			h.attachRecords(ctx, &payload, b, now)
		}
	}
	return b, err
}

// Some Hydro sites hide the entire scoreboard before the contest. Read only
// the schedule from the same contest page, once, instead of retrying every interval.
func (h *Client) pendingSchedule(ctx context.Context, data *hydroBoard) (*model.Board, error) {
	if data.Tdoc.BeginAt.IsZero() {
		res, err := h.request(ctx, h.URL(), nil)
		if err != nil {
			return nil, model.ErrSchedule
		}
		defer res.Body.Close()
		data = new(hydroBoard)
		if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(data) != nil || data.Error != nil {
			return nil, model.ErrSchedule
		}
	}
	now := time.Now()
	if !data.Tdoc.BeginAt.After(now) {
		return nil, model.ErrSchedule
	}
	b, err := h.parse(data, now)
	if err != nil {
		return nil, model.ErrSchedule
	}
	return b, nil
}
