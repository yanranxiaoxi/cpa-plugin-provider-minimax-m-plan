package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const (
	cn          = "minimax-m-plan-cn"
	global      = "minimax-m-plan-global"
	clientID    = "659cf4c1-615c-45f6-a5f6-4bf15eb476e5"
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	oauthScope  = "openid profile coding_plan"
)

type region struct {
	account string
	portal  string
	api     string
	name    string
}

var regions = map[string]region{
	cn:     {"https://account.minimaxi.com", "platform.minimaxi.com", "https://api.minimax.cn", "MiniMax（中国版）"},
	global: {"https://account.minimax.io", "platform.minimax.io", "https://api.minimax.io", "MiniMax (Global)"},
}

type credential struct {
	Type          string `json:"type"`
	AuthKind      string `json:"auth_kind"`
	OAuthProvider string `json:"oauth_provider"`
	UID           string `json:"uid"`
	Note          string `json:"note,omitempty"`
	Access        string `json:"access_token"`
	Refresh       string `json:"refresh_token,omitempty"`
	ExpiresAt     string `json:"expires_at"`
	ResourceURL   string `json:"resource_url,omitempty"`
	Prefix        string `json:"prefix,omitempty"`
	Disabled      bool   `json:"disabled,omitempty"`
	Proxy         string `json:"proxy_url,omitempty"`
}

// trustedResource keeps tokens away from arbitrary hosts if the response changes.
func trustedResource(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, suffix := range []string{".minimax.cn", ".minimax.io", ".minimaxi.com", ".minimaxi.cn"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func (k credential) base() string {
	if resource := strings.TrimRight(k.ResourceURL, "/"); trustedResource(resource) {
		return resource
	}
	return regions[k.Type].api
}

func (k credential) expiry() time.Time {
	t, err := time.Parse(time.RFC3339, k.ExpiresAt)
	if err != nil {
		return time.Time{}
	}
	return t
}

func parse(raw []byte) (credential, error) {
	var k credential
	if json.Unmarshal(raw, &k) != nil || regions[k.Type].api == "" || k.AuthKind != "oauth" || k.OAuthProvider != k.Type ||
		k.Access == "" || k.UID == "" || k.expiry().IsZero() {
		return credential{}, errors.New("MiniMax 凭据不完整，请重新登录")
	}
	if k.ResourceURL != "" && !trustedResource(k.ResourceURL) {
		return credential{}, errors.New("MiniMax 凭据的 API 地址无效，请重新登录")
	}
	return k, nil
}

func (k credential) auth(raw []byte, name string) api.AuthData {
	sum := sha256.Sum256([]byte(k.UID))
	id := fmt.Sprintf("%s-%x", k.Type, sum[:10])
	if name == "" {
		name = id + ".json"
	}
	metadata := object{
		"uid":            k.UID,
		"note":           k.Note,
		"auth_kind":      "oauth",
		"oauth_provider": k.Type,
		"access_token":   k.Access,
		"refresh_token":  k.Refresh,
		"expired":        k.ExpiresAt,
	}
	if k.ResourceURL != "" {
		metadata["resource_url"] = k.ResourceURL
	}
	a := api.AuthData{
		Provider:    k.Type,
		ID:          id,
		FileName:    name,
		Label:       regions[k.Type].name + " · " + id[len(id)-6:],
		Prefix:      k.Prefix,
		ProxyURL:    k.Proxy,
		Disabled:    k.Disabled,
		StorageJSON: raw,
		Metadata:    metadata,
		Attributes:  map[string]string{"auth_provider": k.Type},
	}
	if !k.Disabled && strings.TrimSpace(k.Refresh) != "" {
		scheduleRefresh(&a, time.Now(), k.expiry())
	}
	return a
}

// CPA clears NextRefreshAfter on success and then checks the earlier of
// last+interval and expiry-interval. Half the TTL maximizes that window.
func scheduleRefresh(a *api.AuthData, now, expiry time.Time) {
	ttl := max(time.Duration(0), expiry.Sub(now))
	interval := max(time.Second, ttl/2)
	a.Attributes["refresh_interval"] = interval.String()
	a.NextRefreshAfter = now.Add(max(interval, ttl-2*time.Minute))
}

type device struct {
	provider string
	verifier string
	code     string
	until    time.Time
	next     time.Time
	interval time.Duration
	busy     bool
}

type tokenResponse struct {
	BaseResp struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
	} `json:"base_resp"`
	Status       string     `json:"status"`
	AccessToken  string     `json:"access_token"`
	RefreshToken string     `json:"refresh_token"`
	ExpiredIn    flexNumber `json:"expired_in"`
	ExpiresIn    flexNumber `json:"expires_in"`
	ResourceURL  string     `json:"resource_url"`
	Notification string     `json:"notification_message"`
}

func (c client) form(provider, path string, fields url.Values) (api.HTTPResponse, error) {
	fields.Set("client_id", clientID)
	req := c.request(regions[provider].account+"/oauth2/"+path, "", []byte(fields.Encode()))
	req["headers"].(http.Header).Set("Content-Type", "application/x-www-form-urlencoded")
	var res api.HTTPResponse
	err := c.call(abi.MethodHostHTTPDo, req, &res)
	return res, err
}

func (s *service) start(c client, provider string) (any, error) {
	site, ok := regions[provider]
	if !ok {
		return nil, abi.NewError("unknown_provider", "未知的 MiniMax 区域", 400)
	}
	verifier := rand.Text() + rand.Text()
	state := rand.Text()
	challenge := sha256.Sum256([]byte(verifier))
	res, err := c.form(provider, "device/code", url.Values{
		"scope":                 {oauthScope},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
	})
	if err != nil {
		return nil, err
	}
	var out struct {
		BaseResp struct {
			StatusCode int `json:"status_code"`
		} `json:"base_resp"`
		UserCode        string     `json:"user_code"`
		VerificationURI string     `json:"verification_uri"`
		ExpiredIn       flexNumber `json:"expired_in"`
		ExpiresIn       flexNumber `json:"expires_in"`
		Interval        flexNumber `json:"interval"`
		State           string     `json:"state"`
	}
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &out) != nil || out.BaseResp.StatusCode != 0 {
		return nil, errors.New("MiniMax 设备授权请求失败，请稍后重试")
	}
	u, err := url.Parse(out.VerificationURI)
	now := time.Now()
	until := flexTimestamp(out.ExpiredIn, now)
	if until.IsZero() {
		until = flexTimestamp(out.ExpiresIn, now)
	}
	if err != nil || u.Scheme != "https" || u.Host != site.portal || u.User != nil || u.Path != "/oauth-authorize" ||
		out.UserCode == "" || out.State != state || !until.After(now) || until.After(now.Add(time.Hour)) {
		return nil, errors.New("MiniMax 设备授权响应无效，请检查系统时间或区域")
	}
	if code := u.Query().Get("user_code"); code != "" && code != out.UserCode {
		return nil, errors.New("MiniMax 验证码不匹配")
	}
	interval := 3 * time.Second
	if ms := flexFloat(out.Interval); ms >= 1000 {
		interval = time.Duration(min(ms, 60000)) * time.Millisecond
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, d := range s.pending {
		if !now.Before(d.until) {
			delete(s.pending, id)
		}
	}
	if len(s.pending) >= 64 {
		return nil, errors.New("待授权会话过多，请稍后再试")
	}
	s.pending[state] = &device{provider: provider, verifier: verifier, code: out.UserCode, until: until, next: now.Add(interval), interval: interval}
	time.AfterFunc(time.Until(until), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.pending, state)
	})
	return api.AuthLoginStartResponse{
		Provider:  provider,
		URL:       out.VerificationURI,
		State:     state,
		ExpiresAt: until,
		Metadata:  object{"user_code": out.UserCode},
	}, nil
}

func (s *service) poll(c client, provider, state string) (api.AuthLoginPollResponse, error) {
	pending := api.AuthLoginPollResponse{Status: api.AuthLoginStatusPending}
	failed := api.AuthLoginPollResponse{Status: api.AuthLoginStatusError, Message: "MiniMax 授权被拒绝、已过期或区域不匹配，请重新登录"}
	s.mu.Lock()
	d := s.pending[state]
	if d == nil || d.provider != provider || !time.Now().Before(d.until) {
		delete(s.pending, state)
		s.mu.Unlock()
		return failed, nil
	}
	if d.busy || time.Now().Before(d.next) {
		s.mu.Unlock()
		return pending, nil
	}
	d.busy = true
	s.mu.Unlock()

	res, err := c.form(provider, "token", url.Values{
		"grant_type":    {deviceGrant},
		"user_code":     {d.code},
		"code_verifier": {d.verifier},
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending[state] != d || !time.Now().Before(d.until) {
		delete(s.pending, state)
		return failed, nil
	}
	d.busy = false
	d.next = time.Now().Add(d.interval)
	if err != nil {
		return pending, nil
	}
	var out tokenResponse
	parsed := json.Unmarshal(res.Body, &out) == nil
	if res.StatusCode == 429 || res.StatusCode >= 500 {
		return pending, nil
	}
	if !parsed || res.StatusCode != 200 {
		delete(s.pending, state)
		return failed, nil
	}
	if out.BaseResp.StatusCode != 0 {
		delete(s.pending, state)
		return failed, nil
	}
	if out.Status == "pending" {
		return pending, nil
	}
	if out.Status != "success" || out.AccessToken == "" || out.RefreshToken == "" {
		delete(s.pending, state)
		return failed, nil
	}
	expires := flexTimestamp(out.ExpiredIn, time.Now())
	if expires.IsZero() {
		expires = flexTimestamp(out.ExpiresIn, time.Now())
	}
	if !expires.After(time.Now()) {
		delete(s.pending, state)
		return failed, nil
	}
	delete(s.pending, state)
	k := credential{
		Type:          provider,
		AuthKind:      "oauth",
		OAuthProvider: provider,
		UID:           rand.Text(),
		Access:        out.AccessToken,
		Refresh:       out.RefreshToken,
		ExpiresAt:     expires.UTC().Format(time.RFC3339),
	}
	if out.ResourceURL != "" && trustedResource(out.ResourceURL) {
		k.ResourceURL = strings.TrimRight(out.ResourceURL, "/")
	}
	raw, _ := json.Marshal(k)
	return api.AuthLoginPollResponse{Status: api.AuthLoginStatusSuccess, Message: "登录成功", Auth: k.auth(raw, "")}, nil
}

func (c client) refresh(k credential, raw []byte) (api.AuthData, error) {
	if k.Disabled {
		return api.AuthData{}, errors.New("MiniMax 凭据已禁用")
	}
	if k.Refresh == "" {
		return api.AuthData{}, errors.New("MiniMax 凭据缺少刷新令牌，请重新登录")
	}
	res, err := c.form(k.Type, "token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {k.Refresh},
	})
	if err != nil {
		return api.AuthData{}, err
	}
	if res.StatusCode == 429 || res.StatusCode >= 500 {
		e := abi.NewError("minimax_refresh", fmt.Sprintf("MiniMax 续期 HTTP %d", res.StatusCode), res.StatusCode)
		e.Retryable = true
		return api.AuthData{}, e
	}
	var out tokenResponse
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &out) != nil || out.Status != "success" || out.AccessToken == "" {
		return api.AuthData{}, errors.New("MiniMax 授权已失效，请重新登录")
	}
	expires := flexTimestamp(out.ExpiredIn, time.Now())
	if expires.IsZero() {
		expires = flexTimestamp(out.ExpiresIn, time.Now())
	}
	if !expires.After(time.Now()) {
		return api.AuthData{}, errors.New("MiniMax 续期返回无效过期时间，请重新登录")
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return api.AuthData{}, errors.New("无效的 MiniMax 认证文件")
	}
	k.Access = out.AccessToken
	k.ExpiresAt = expires.UTC().Format(time.RFC3339)
	if out.RefreshToken != "" {
		k.Refresh = out.RefreshToken
	}
	if out.ResourceURL != "" && trustedResource(out.ResourceURL) {
		k.ResourceURL = strings.TrimRight(out.ResourceURL, "/")
	}
	updates := object{"access_token": k.Access, "expires_at": k.ExpiresAt, "expired": k.ExpiresAt}
	for key, value := range updates {
		doc[key], _ = json.Marshal(value)
	}
	if k.Refresh != "" {
		doc["refresh_token"], _ = json.Marshal(k.Refresh)
	}
	if k.ResourceURL != "" {
		doc["resource_url"], _ = json.Marshal(k.ResourceURL)
	}
	updated, err := json.Marshal(doc)
	if err != nil {
		return api.AuthData{}, err
	}
	return k.auth(updated, ""), nil
}
