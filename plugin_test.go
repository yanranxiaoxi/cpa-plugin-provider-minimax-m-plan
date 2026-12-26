package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const fixture = `{"type":"minimax-m-plan-cn","auth_kind":"oauth","oauth_provider":"minimax-m-plan-cn","uid":"u1","access_token":"access-fixture","refresh_token":"refresh-fixture","expires_at":"2099-03-01T00:00:00Z"}`

func reply(v any) ([]byte, error) { return json.Marshal(object{"ok": true, "result": v}) }

func rpc[T any](t *testing.T, s *service, method string, input any) T {
	t.Helper()
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var env abi.Envelope
	var out T
	if err = json.Unmarshal(s.Call(method, b), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK {
		t.Fatalf("%s: %+v", method, env.Error)
	}
	if err = json.Unmarshal(env.Result, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type mockResponse struct {
	Status int
	Header http.Header
	Body   string
}

func mockHost(t *testing.T, fn func(api.HTTPRequest) mockResponse) *service {
	return newService(func(method string, b []byte) ([]byte, error) {
		if method != abi.MethodHostHTTPDo {
			t.Fatalf("unexpected host method %s", method)
		}
		var req api.HTTPRequest
		if json.Unmarshal(b, &req) != nil {
			t.Fatal("invalid host http request")
		}
		resp := fn(req)
		return reply(api.HTTPResponse{StatusCode: resp.Status, Headers: resp.Header, Body: []byte(resp.Body)})
	})
}

func TestIdentityAndCredentialIdentity(t *testing.T) {
	s := newService(nil)
	for _, method := range []string{abi.MethodAuthIdentifier, abi.MethodExecutorIdentifier, abi.MethodQuotaIdentifier} {
		got := rpc[struct {
			Identifier  string
			Identifiers []string
			Entries     []api.AuthProviderEntry
		}](t, s, method, object{})
		if got.Identifier != cn || len(got.Identifiers) != 2 || got.Identifiers[0] != cn || got.Identifiers[1] != global {
			t.Fatalf("%s: unexpected identity %+v", method, got)
		}
		if len(got.Entries) != 2 || got.Entries[0].Identifier != cn || got.Entries[1].Identifier != global {
			t.Fatalf("%s: unexpected entries %+v", method, got.Entries)
		}
		for _, e := range got.Entries {
			if !strings.HasPrefix(e.Logo, "data:image/png;base64,") || e.Logo == logoURL {
				t.Fatalf("%s: OAuth entry must use its own logo", method)
			}
		}
	}
	k, err := parse([]byte(fixture))
	if err != nil || !strings.HasPrefix(k.auth([]byte(fixture), "").FileName, cn+"-") {
		t.Fatal("invalid MiniMax credential identity")
	}
	if _, err := parse([]byte(`{"type":"minimax-m-plan-cn","auth_kind":"oauth","oauth_provider":"minimax-m-plan-cn","uid":"u1","access_token":"a","refresh_token":"r","expires_at":"2099-01-01T00:00:00Z","resource_url":"https://evil.example"}`)); err == nil {
		t.Fatal("untrusted resource_url accepted")
	}
}

func TestDeviceLoginBothRegions(t *testing.T) {
	for _, provider := range []string{cn, global} {
		t.Run(provider, func(t *testing.T) {
			site := regions[provider]
			state := ""
			phase := "code"
			s := mockHost(t, func(req api.HTTPRequest) mockResponse {
				if req.Method != "POST" {
					t.Fatal("device requests must be POST")
				}
				switch req.URL {
				case site.account + "/oauth2/device/code":
					body := string(req.Body)
					if !strings.Contains(body, "client_id="+clientID) ||
						!strings.Contains(body, "scope=") ||
						!strings.Contains(body, "code_challenge_method=S256") {
						t.Fatal("bad device code request")
					}
					state = queryValue(body, "state")
					if state == "" {
						t.Fatal("missing state")
					}
					return mockResponse{Status: 200, Body: `{"base_resp":{"status_code":0},"user_code":"TEST-CODE","verification_uri":"https://` + site.portal + `/oauth-authorize?user_code=TEST-CODE","expired_in":` + jsonInt(time.Now().Add(time.Hour).UnixMilli()) + `,"interval":3000,"state":"` + state + `"}`}
				case site.account + "/oauth2/token":
					body := string(req.Body)
					if !strings.Contains(body, "grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code") ||
						!strings.Contains(body, "user_code=TEST-CODE") ||
						!strings.Contains(body, "code_verifier=") {
						t.Fatal("bad poll request")
					}
					if phase == "code" {
						phase = "success"
						return mockResponse{Status: 200, Body: `{"status":"pending"}`}
					}
					return mockResponse{Status: 200, Body: `{"status":"success","access_token":"access-` + provider + `","refresh_token":"refresh-` + provider + `","expired_in":` + jsonInt(time.Now().Add(time.Hour).UnixMilli()) + `,"resource_url":"https://api.minimax.io"}`}
				default:
					t.Fatalf("unexpected URL %s", req.URL)
					return mockResponse{}
				}
			})
			start := rpc[api.AuthLoginStartResponse](t, s, abi.MethodAuthLoginStart, api.AuthLoginStartRequest{Provider: provider})
			if start.Provider != provider || start.State == "" || !strings.HasPrefix(start.URL, "https://"+site.portal+"/oauth-authorize") {
				t.Fatalf("unexpected start %+v", start)
			}
			if start.Metadata["user_code"] != "TEST-CODE" {
				t.Fatalf("missing user core metadata: %+v", start.Metadata)
			}
			s.pending[start.State].next = time.Time{}
			if got := rpc[api.AuthLoginPollResponse](t, s, abi.MethodAuthLoginPoll, api.AuthLoginPollRequest{Provider: provider, State: start.State}); got.Status != api.AuthLoginStatusPending {
				t.Fatalf("expected pending, got %+v", got)
			}
			s.pending[start.State].next = time.Time{}
			approved := rpc[api.AuthLoginPollResponse](t, s, abi.MethodAuthLoginPoll, api.AuthLoginPollRequest{Provider: provider, State: start.State})
			if approved.Status != api.AuthLoginStatusSuccess || approved.Auth.Provider != provider {
				t.Fatalf("expected success, got %+v", approved)
			}
			if approved.Auth.Attributes["refresh_interval"] == "" {
				t.Fatal("device login has no background refresh interval")
			}
			stored := string(approved.Auth.StorageJSON)
			if !strings.Contains(stored, "access-"+provider) || !strings.Contains(stored, provider) {
				t.Fatal("tokens not stored")
			}
			if _, err := parse(approved.Auth.StorageJSON); err != nil {
				t.Fatalf("stored credential invalid: %v", err)
			}
			if got := rpc[api.AuthLoginPollResponse](t, s, abi.MethodAuthLoginPoll, api.AuthLoginPollRequest{Provider: provider, State: start.State}); got.Status != api.AuthLoginStatusError {
				t.Fatal("replayed state accepted")
			}
		})
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func queryValue(body, key string) string {
	for _, pair := range strings.Split(body, "&") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) == 2 && parts[0] == key {
			return parts[1]
		}
	}
	return ""
}

func TestRejectedAndExpired(t *testing.T) {
	s := mockHost(t, func(api.HTTPRequest) mockResponse {
		return mockResponse{Status: 200, Body: `{"status":"pending"}`}
	})
	now := time.Now()
	s.pending["expired"] = &device{provider: cn, until: now.Add(-time.Minute)}
	if got, _ := s.poll(client{host: s.host}, cn, "expired"); got.Status != api.AuthLoginStatusError {
		t.Fatalf("expired state accepted: %+v", got)
	}
	s.pending["mismatch"] = &device{provider: cn, until: now.Add(time.Minute), next: time.Time{}}
	if got, _ := s.poll(client{host: s.host}, global, "mismatch"); got.Status != api.AuthLoginStatusError {
		t.Fatalf("region mismatch accepted: %+v", got)
	}
	s.pending["pending"] = &device{provider: cn, code: "CODE", verifier: "VERIFIER", until: now.Add(time.Minute), next: time.Time{}}
	if got, _ := s.poll(client{host: s.host}, cn, "pending"); got.Status != api.AuthLoginStatusPending {
		t.Fatalf("unexpected pending poll: %+v", got)
	}
	s.pending["pending"].until = now.Add(-time.Minute)
	if got, _ := s.poll(client{host: s.host}, cn, "pending"); got.Status != api.AuthLoginStatusError {
		t.Fatalf("expired before poll accepted: %+v", got)
	}
	if got, _ := s.poll(client{host: s.host}, cn, "unknown"); got.Status != api.AuthLoginStatusError {
		t.Fatalf("unknown state accepted: %+v", got)
	}
}

func TestCredentialNote(t *testing.T) {
	s := newService(nil)
	for _, region := range []string{cn, global} {
		raw := strings.ReplaceAll(fixture, cn, region)
		for _, note := range []string{"备用账号", ""} {
			data := strings.TrimSuffix(raw, "}") + `,"note":"` + note + `"}`
			res := rpc[api.AuthParseResponse](t, s, abi.MethodAuthParse, api.AuthParseRequest{RawJSON: []byte(data)})
			if !res.Handled || res.Auth.Metadata["note"] != note {
				t.Fatalf("%s: note not propagated", region)
			}
		}
	}
}

func TestRefreshPreservesUserSettings(t *testing.T) {
	raw := `{"type":"minimax-m-plan-cn","auth_kind":"oauth","oauth_provider":"minimax-m-plan-cn","uid":"u1","access_token":"old-access","refresh_token":"old-refresh","expires_at":"2026-01-01T00:00:00Z","excluded_models":["M3"],"model_aliases":[{"name":"m","alias":"a"}],"priority":9}`
	s := mockHost(t, func(req api.HTTPRequest) mockResponse {
		if req.URL != "https://account.minimaxi.com/oauth2/token" {
			t.Fatalf("unexpected URL %s", req.URL)
		}
		body := string(req.Body)
		if !strings.Contains(body, "grant_type=refresh_token") || !strings.Contains(body, "refresh_token=old-refresh") || !strings.Contains(body, "client_id="+clientID) {
			t.Fatal("bad refresh request")
		}
		return mockResponse{Status: 200, Body: `{"status":"success","access_token":"new-access","refresh_token":"new-refresh","expired_in":` + jsonInt(time.Now().Add(2*time.Hour).UnixMilli()) + `}`}
	})
	raw = strings.TrimSuffix(raw, "}") + `,"note":"主账号"}`
	resp := rpc[api.AuthRefreshResponse](t, s, abi.MethodAuthRefresh, api.AuthRefreshRequest{AuthID: "existing-id", StorageJSON: []byte(raw)})
	if resp.Auth.ID != "existing-id" || resp.NextRefreshAfter.IsZero() {
		t.Fatalf("bad refresh response %+v", resp)
	}
	var out map[string]any
	if json.Unmarshal(resp.Auth.StorageJSON, &out) != nil {
		t.Fatal("invalid refreshed storage")
	}
	if out["access_token"] != "new-access" || out["refresh_token"] != "new-refresh" || out["excluded_models"] == nil || out["priority"] == nil {
		t.Fatalf("refresh lost fields: %v", out)
	}
	if out["note"] != "主账号" || resp.Auth.Metadata["note"] != "主账号" {
		t.Fatal("refresh lost note")
	}
	if !strings.Contains(string(resp.Auth.StorageJSON), "new-access") {
		t.Fatal("token not persisted")
	}
}

func TestQuotaParsing(t *testing.T) {
	now := time.Now()
	reset1 := now.Add(2 * time.Hour).UnixMilli()
	reset2 := now.Add(6 * 24 * time.Hour).UnixMilli()
	body := `{"base_resp":{"status_code":0},"model_remains":[` +
		`{"model_name":"general","current_interval_total_count":1500,"current_interval_usage_count":228,"current_weekly_total_count":1000,"current_weekly_usage_count":200,"end_time":` + jsonInt(reset1) + `,"weekly_end_time":` + jsonInt(reset2) + `},` +
		`{"model_name":"MiniMax-M*","current_interval_total_count":100,"current_interval_usage_count":30,"current_interval_remaining_percent":70,"current_weekly_total_count":200,"current_weekly_usage_count":60,"current_weekly_remaining_percent":30,"weekly_boost_permille":1500,"end_time":` + jsonInt(reset1) + `,"weekly_end_time":` + jsonInt(reset2) + `},` +
		`{"model_name":"unlimited","current_interval_status":3,"current_weekly_status":3,"current_interval_total_count":10,"current_weekly_total_count":20,"end_time":` + jsonInt(reset1) + `,"weekly_end_time":` + jsonInt(reset2) + `},` +
		`{"model_name":"not-in-plan","current_interval_status":3,"current_weekly_status":3,"current_interval_total_count":0,"current_weekly_total_count":0}` +
		`]}`
	s := mockHost(t, func(req api.HTTPRequest) mockResponse {
		if req.URL != "https://api.minimax.cn/v1/token_plan/remains" || req.Headers.Get("Authorization") != "Bearer access-fixture" {
			t.Fatalf("bad quota request %s %v", req.URL, req.Headers)
		}
		return mockResponse{Status: 200, Body: body}
	})
	q := rpc[api.QuotaFetchResponse](t, s, abi.MethodQuotaFetch, api.QuotaFetchRequest{StorageJSON: []byte(fixture)})
	if q.Subscription != nil || len(q.Groups) != 3 {
		t.Fatalf("unexpected quota groups: %+v", q)
	}
	if q.Groups[0].DisplayName != "通用" || len(q.Groups[0].Buckets) != 2 {
		t.Fatalf("unexpected first group %+v", q.Groups[0])
	}
	b0 := q.Groups[0].Buckets[0]
	if mathAbs(b0.RemainingFraction-228.0/1500.0) > 1e-9 || b0.Window != "5h" || b0.ResetTime == "" {
		t.Fatalf("unexpected interval bucket %+v", b0)
	}
	if mathAbs(q.Groups[0].Buckets[1].RemainingFraction-0.2) > 1e-9 {
		t.Fatalf("unexpected weekly bucket %+v", q.Groups[0].Buckets[1])
	}
	b1 := q.Groups[1].Buckets[0]
	if mathAbs(b1.RemainingFraction-0.7) > 1e-9 || !strings.Contains(b1.Description, "70") {
		t.Fatalf("unexpected percentage bucket %+v", b1)
	}
	w1 := q.Groups[1].Buckets[1]
	if mathAbs(w1.RemainingFraction-0.45) > 1e-9 {
		t.Fatalf("weekly boost not applied %+v", w1)
	}
	if q.Groups[2].Buckets[0].RemainingFraction != 1 || q.Groups[2].Buckets[1].RemainingFraction != 1 {
		t.Fatal("unlimited status not honored")
	}
	for _, group := range q.Groups {
		for _, bucket := range group.Buckets {
			if bucket.RemainingFraction < 0 || bucket.RemainingFraction > 1 {
				t.Fatalf("fraction out of range %+v", bucket)
			}
		}
	}
}

func mathAbs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestModelCatalog(t *testing.T) {
	s := mockHost(t, func(req api.HTTPRequest) mockResponse {
		if req.URL != "https://api.minimax.cn/v1/models" || req.Headers.Get("Authorization") != "Bearer access-fixture" {
			t.Fatalf("bad catalog request %s", req.URL)
		}
		return mockResponse{Status: 200, Body: `{"object":"list","data":[{"id":"MiniMax-M3","object":"model","created":123,"owned_by":"minimax"},{"id":"MiniMax-M3"},{"id":"MiniMax-M4"}]}`}
	})
	res := rpc[api.ModelResponse](t, s, abi.MethodModelForAuth, api.AuthModelRequest{StorageJSON: []byte(fixture)})
	if res.Provider != cn || len(res.Models) != 2 || res.Models[0].ID != "MiniMax-M3" || res.Models[1].ID != "MiniMax-M4" || res.Models[0].Type != "minimax" || res.Models[1].Type != "minimax" {
		t.Fatalf("unexpected model list %+v", res)
	}
}

func TestM2ChatCapabilities(t *testing.T) {
	want := []string{"tools", "stream", "max_tokens", "temperature", "top_p", "reasoning_split"}
	for _, id := range []string{
		"MiniMax-M2", "MiniMax-M2.1", "MiniMax-M2.1-highspeed",
		"MiniMax-M2.5", "MiniMax-M2.5-highspeed", "MiniMax-M2.7", "MiniMax-M2.7-Highspeed",
	} {
		m, ok := (catalogEntry{ID: id}).chatModel()
		if !ok || m.ID != id || !slices.Equal(m.SupportedParameters, want) ||
			!slices.Equal(m.SupportedInputModalities, []string{"text"}) || !slices.Equal(m.SupportedOutputModalities, []string{"text"}) ||
			m.ContextLength != 0 || m.MaxCompletionTokens != 0 || m.OutputTokenLimit != 0 {
			t.Fatalf("unexpected %s fallback: %+v", id, m)
		}
	}
	m, ok := (catalogEntry{ID: "MiniMax-M2.7", Input: []string{"text", "image"}, Parameters: []string{}, Context: 8192, MaxOutput: 512}).chatModel()
	if !ok || len(m.SupportedParameters) != 0 || !slices.Contains(m.SupportedInputModalities, "image") || m.ContextLength != 8192 || m.MaxCompletionTokens != 512 || m.OutputTokenLimit != 512 {
		t.Fatalf("catalog overrides lost: %+v", m)
	}
	if m, ok := (catalogEntry{ID: "MiniMax-M2-highspeed"}).chatModel(); !ok || len(m.SupportedParameters) != 0 {
		t.Fatalf("undocumented variant should retain only the generic fallback: %+v", m)
	}
}

func TestChatCapabilitiesBothRegions(t *testing.T) {
	for _, region := range []string{cn, global} {
		t.Run(region, func(t *testing.T) {
			s := mockHost(t, func(req api.HTTPRequest) mockResponse {
				if req.URL != regions[region].api+"/v1/models" {
					t.Fatal("wrong catalog region")
				}
				return mockResponse{Status: 200, Body: `{"models":[
					{"id":"MiniMax-M4"}, {"id":"deepseek-flash"}, {"id":"future"},
					{"id":"MiniMax-M3","input_modalities":["text"],"output_modalities":["text"],"supported_parameters":["stream"],"context_length":8192,"max_output_tokens":256},
					{"id":"MiniMax-H3-Image"}, {"id":"MiniMax-Hailuo-02"}, {"id":"speech-2.8-hd"}, {"id":"music-3.0"},
					{"id":"MiniMax-Internal-Model"}, {"id":"future-media","output_modalities":["audio","video"]},
					{"id":"future-rank","supported_generation_methods":["rerank"],"output_modalities":["text"]}
				]}`}
			})
			raw := []byte(strings.ReplaceAll(fixture, cn, region))
			res := rpc[api.ModelResponse](t, s, abi.MethodModelForAuth, api.AuthModelRequest{StorageJSON: raw, AuthProvider: region})
			if res.Provider != region || len(res.Models) != 4 {
				t.Fatalf("unexpected catalog: %+v", res)
			}
			for i, want := range [][]string{{"text", "image", "video"}, {"text", "image"}, {"text"}, {"text"}} {
				m := res.Models[i]
				if m.Type != "minimax" || !slices.Equal(m.SupportedGenerationMethods, []string{"chat"}) || !slices.Equal(m.SupportedInputModalities, want) || !slices.Equal(m.SupportedOutputModalities, []string{"text"}) {
					t.Fatalf("unexpected capabilities: %+v", m)
				}
			}
			if res.Models[2].ID != "future" || len(res.Models[2].SupportedParameters) != 0 || slices.Contains(res.Models[0].SupportedParameters, "temperature") {
				t.Fatal("inferred unsupported parameters")
			}
			if m := res.Models[3]; m.ContextLength != 8192 || m.MaxCompletionTokens != 256 || m.OutputTokenLimit != 256 || !slices.Equal(m.SupportedParameters, []string{"stream"}) {
				t.Fatalf("catalog overrides lost: %+v", m)
			}
		})
	}
}

func TestExecuteRequestAndRateLimit(t *testing.T) {
	s := mockHost(t, func(req api.HTTPRequest) mockResponse {
		if req.URL != "https://api.minimax.cn/v1/chat/completions" || req.Headers.Get("Authorization") != "Bearer access-fixture" {
			t.Fatalf("bad execute request %s", req.URL)
		}
		if !bytes.Contains(req.Body, []byte(`"model":"MiniMax-M4"`)) || !bytes.Contains(req.Body, []byte(`"tools":[]`)) {
			t.Fatal("payload not forwarded")
		}
		return mockResponse{Status: 200, Body: `{"choices":[]}`}
	})
	req := api.ExecutorRequest{StorageJSON: []byte(fixture), Model: "MiniMax-M4", Payload: []byte(`{"model":"alias","tools":[]}`)}
	rpc[api.ExecutorResponse](t, s, abi.MethodExecutorExecute, req)
	s.host = func(method string, b []byte) ([]byte, error) {
		if method != abi.MethodHostHTTPDo {
			t.Fatal(method)
		}
		return reply(api.HTTPResponse{StatusCode: 429, Headers: http.Header{"Retry-After": {"30"}}, Body: []byte("secret-upstream-body")})
	}
	b, _ := json.Marshal(req)
	res := s.Call(abi.MethodExecutorExecute, b)
	var env abi.Envelope
	if json.Unmarshal(res, &env) != nil || env.Error == nil || env.Error.HTTPStatus != 429 || env.Error.RetryAfterSeconds != 30 || bytes.Contains(res, []byte("secret-upstream-body")) {
		t.Fatalf("bad error mapping: %s", res)
	}
}

func TestStreamBoundaries(t *testing.T) {
	var out strings.Builder
	chunks := []string{"da", "ta: {\"ok\":true}\r\n\r\ndata: [DO", "NE]\n\n"}
	closed := false
	c := client{host: func(method string, raw []byte) ([]byte, error) {
		var r struct {
			Payload []byte
			Error   string
		}
		var err error
		if err = json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		switch method {
		case abi.MethodHostHTTPStreamRead:
			part := chunks[0]
			chunks = chunks[1:]
			return reply(object{"payload": []byte(part)})
		case abi.MethodHostStreamEmit:
			out.Write(r.Payload)
		case abi.MethodHostStreamClose:
			closed = r.Error == ""
		case abi.MethodHostHTTPStreamClose:
		default:
			t.Fatal(method)
		}
		return reply(object{})
	}}
	c.pipe("in", "out")
	if !closed || out.String() != "data: {\"ok\":true}\n\ndata: [DONE]\n\n" {
		t.Fatal(out.String())
	}
}

func TestUpstreamStructuredErrorBody(t *testing.T) {
	err := statusBody(400, nil, []byte(`{"type":"error","error":{"type":"invalid_request_error","message":"invalid params, context window exceeds limit (2013)"}}`))
	if err == nil || !strings.Contains(err.Error(), "context window exceeds limit") {
		t.Fatalf("structured upstream message lost: %v", err)
	}
}
