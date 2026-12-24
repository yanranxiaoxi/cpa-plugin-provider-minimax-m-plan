package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

var (
	//go:embed assets/logo.png
	logo []byte
	//go:embed assets/oauth.png
	oauthLogo []byte
	// logoURL is the framed plugin icon; CPAMC fills its plugin tile with it.
	logoURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(logo)
	// oauthLogoURL is the frameless mark; CPAMC frames OAuth login icons itself.
	oauthLogoURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(oauthLogo)
)

type object = map[string]any
type hostFunc func(string, []byte) ([]byte, error)

type service struct {
	host    hostFunc
	mu      sync.Mutex
	pending map[string]*device
}

func newService(host hostFunc) *service {
	return &service{host: host, pending: make(map[string]*device)}
}

func (s *service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.pending)
}

func (s *service) Call(method string, raw []byte) []byte {
	result, err := s.dispatch(method, raw)
	if err != nil {
		var detail *abi.Error
		if !errors.As(err, &detail) {
			return failure("minimax_error", err.Error())
		}
		b, _ := json.Marshal(abi.Envelope{Error: detail})
		return b
	}
	b, err := json.Marshal(object{"ok": true, "result": result})
	if err != nil {
		return failure("encode", "invalid plugin response")
	}
	return b
}

func (s *service) dispatch(method string, raw []byte) (any, error) {
	var meta struct {
		Callback string `json:"host_callback_id"`
		Stream   string `json:"stream_id"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &meta) != nil {
		return nil, errors.New("invalid RPC request")
	}
	c := client{s.host, meta.Callback}
	switch method {
	case abi.MethodPluginRegister, abi.MethodPluginReconfigure:
		formats := []string{"chat-completions"}
		return object{
			"schema_version": abi.SchemaVersion,
			"metadata": api.Metadata{
				Name:             "MiniMax M Plan Provider",
				Version:          version,
				Author:           "XiaoXi",
				GitHubRepository: "https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-minimax-m-plan",
				Logo:             logoURL,
			},
			"capabilities": object{
				"auth_provider":           true,
				"model_provider":          true,
				"quota_provider":          true,
				"executor":                true,
				"executor_model_scope":    api.ExecutorModelScopeOAuth,
				"executor_input_formats":  formats,
				"executor_output_formats": formats,
			},
		}, nil
	case abi.MethodPluginQuiesce:
		return object{"quiesced": true}, nil
	case abi.MethodPluginShutdown:
		s.Close()
		return object{"shutdown": true}, nil
	case abi.MethodAuthIdentifier, abi.MethodExecutorIdentifier, abi.MethodQuotaIdentifier:
		return object{
			"identifier":           cn,
			"identifiers":          []string{cn, global},
			"credential_providers": []string{cn, global},
			"entries": []api.AuthProviderEntry{
				{Identifier: cn, Name: "MiniMax M Plan (CN)", Logo: oauthLogoURL},
				{Identifier: global, Name: "MiniMax M Plan (Global)", Logo: oauthLogoURL},
			},
		}, nil
	case abi.MethodAuthLoginStart:
		var r api.AuthLoginStartRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		return s.start(c, r.Provider)
	case abi.MethodAuthLoginPoll:
		var r api.AuthLoginPollRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		return s.poll(c, r.Provider, r.State)
	case abi.MethodAuthParse:
		var r api.AuthParseRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		k, err := parse(r.RawJSON)
		if err != nil {
			return api.AuthParseResponse{}, nil
		}
		return api.AuthParseResponse{Handled: true, Auth: k.auth(r.RawJSON, r.FileName)}, nil
	case abi.MethodAuthRefresh:
		var r api.AuthRefreshRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		k, err := parse(r.StorageJSON)
		if err != nil {
			return nil, err
		}
		auth, err := c.refresh(k, r.StorageJSON)
		if err != nil {
			return nil, err
		}
		if r.AuthID != "" {
			auth.ID = r.AuthID
		}
		return api.AuthRefreshResponse{Auth: auth, NextRefreshAfter: auth.NextRefreshAfter}, nil
	case abi.MethodModelStatic:
		return api.ModelResponse{Provider: cn, Models: []api.ModelInfo{}}, nil
	case abi.MethodModelForAuth:
		var r api.AuthModelRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		if r.AuthProvider != "" && regions[r.AuthProvider].api == "" {
			return api.ModelResponse{}, nil
		}
		k, err := parse(r.StorageJSON)
		if err != nil {
			return nil, err
		}
		if r.AuthProvider != "" && r.AuthProvider != k.Type {
			return api.ModelResponse{}, nil
		}
		return c.models(k)
	case abi.MethodQuotaDescribe:
		return api.QuotaDescribeResponse{DisplayName: "MiniMax M Plan", SupportedProviders: []string{cn, global}}, nil
	case abi.MethodQuotaFetch:
		var r api.QuotaFetchRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		k, err := parse(r.StorageJSON)
		if err != nil {
			return nil, err
		}
		return c.quota(k)
	case abi.MethodExecutorExecute, abi.MethodExecutorExecuteStream:
		var r api.ExecutorRequest
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		return c.execute(r, meta.Stream, method == abi.MethodExecutorExecuteStream)
	default:
		return nil, abi.NewError("unsupported_method", "unsupported MiniMax method", 501)
	}
}

type client struct {
	host     hostFunc
	callback string
}

func (c client) call(method string, in object, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	raw, err := c.host(method, b)
	var env abi.Envelope
	if err != nil || json.Unmarshal(raw, &env) != nil || !env.OK {
		return fmt.Errorf("CPA %s failed", method)
	}
	if out != nil && json.Unmarshal(env.Result, out) != nil {
		return fmt.Errorf("invalid CPA %s response", method)
	}
	return nil
}

func (c client) request(target, key string, body []byte) object {
	hdr := http.Header{"Accept": {"application/json"}, "User-Agent": {"cpa-minimax-m-plan/" + version}}
	if key != "" {
		hdr.Set("Authorization", "Bearer "+key)
	}
	method := "GET"
	if body != nil {
		method = "POST"
		hdr.Set("Content-Type", "application/json")
	}
	return object{"host_callback_id": c.callback, "url": target, "method": method, "headers": hdr, "body": body}
}

func statusBody(code int, headers http.Header, body []byte) error {
	if code >= 200 && code < 300 {
		return nil
	}
	msg := ""
	var payload struct {
		Message  string `json:"message"`
		Msg      string `json:"msg"`
		Error    any    `json:"error"`
		BaseResp struct {
			StatusMsg string `json:"status_msg"`
		} `json:"base_resp"`
	}
	if json.Unmarshal(body, &payload) == nil {
		msg = strings.TrimSpace(payload.Message)
		if msg == "" {
			msg = strings.TrimSpace(payload.Msg)
		}
		if msg == "" {
			msg = strings.TrimSpace(payload.BaseResp.StatusMsg)
		}
		if msg == "" {
			switch e := payload.Error.(type) {
			case string:
				msg = strings.TrimSpace(e)
			case map[string]any:
				for _, key := range []string{"message", "msg"} {
					if v, ok := e[key].(string); ok && strings.TrimSpace(v) != "" {
						msg = strings.TrimSpace(v)
						break
					}
				}
			}
		}
	}
	if len(msg) > 400 {
		msg = msg[:400] + "…"
	}
	if msg == "" {
		msg = fmt.Sprintf("MiniMax HTTP %d", code)
	} else {
		msg = fmt.Sprintf("MiniMax HTTP %d: %s", code, msg)
	}
	e := abi.NewError("minimax_http", msg, code)
	e.Retryable = code == 429 || code >= 500
	if n, err := strconv.Atoi(headers.Get("Retry-After")); err == nil && n > 0 {
		e.RetryAfterSeconds = n
	}
	return e
}
func status(code int, headers http.Header) error {
	if code >= 200 && code < 300 {
		return nil
	}
	e := abi.NewError("minimax_http", fmt.Sprintf("MiniMax HTTP %d", code), code)
	e.Retryable = code == 429 || code >= 500
	if n, err := strconv.Atoi(headers.Get("Retry-After")); err == nil && n > 0 {
		e.RetryAfterSeconds = n
	}
	return e
}
