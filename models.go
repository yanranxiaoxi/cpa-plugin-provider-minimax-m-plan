package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type catalogEntry struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`

	// Optional extensions; MiniMax only guarantees the four fields above.
	Input      []string `json:"input_modalities"`
	Output     []string `json:"output_modalities"`
	Methods    []string `json:"supported_generation_methods"`
	Parameters []string `json:"supported_parameters"`
	Context    int64    `json:"context_length"`
	MaxOutput  int64    `json:"max_output_tokens"`
}

// Only advertise the Chat Completions route this executor implements. The
// fallback IDs and modalities come from MiniMax's published model matrix.
func (m catalogEntry) chatModel() (api.ModelInfo, bool) {
	id := strings.ToLower(m.ID)
	if len(m.Output) > 0 && !slices.ContainsFunc(m.Output, func(v string) bool {
		return strings.EqualFold(strings.TrimSpace(v), "text")
	}) {
		return api.ModelInfo{}, false
	}
	if !m.supportsChat(id) {
		return api.ModelInfo{}, false
	}
	inputs := []string{"text"}
	var params []string
	chatParams := []string{"tools", "stream", "max_completion_tokens", "max_tokens"}
	switch id {
	case "minimax-m4", "minimax-m4-highspeed", "minimax-m3.1-flash", "minimax-m3":
		inputs = append(inputs, "image", "video")
		params = chatParams
	case "minimax-m2", "minimax-m2.1", "minimax-m2.1-highspeed",
		"minimax-m2.5", "minimax-m2.5-highspeed", "minimax-m2.7", "minimax-m2.7-highspeed":
		// Legacy Chat contract only. A plan-specific redirect does not establish
		// the target model's modalities, reasoning levels or limits for every account.
		params = []string{"tools", "stream", "max_tokens", "temperature", "top_p", "reasoning_split"}
	case "deepseek-flash":
		inputs = append(inputs, "image")
		params = append(chatParams, "temperature", "top_p")
	}
	if len(m.Input) > 0 {
		inputs = m.Input
	}
	if m.Parameters != nil {
		params = m.Parameters
	}
	return api.ModelInfo{
		ID: m.ID, Name: m.ID, DisplayName: m.ID, Type: "minimax",
		Object: cmp.Or(m.Object, "model"), Created: m.Created, OwnedBy: cmp.Or(m.OwnedBy, "minimax"),
		SupportedGenerationMethods: []string{"chat"},
		SupportedInputModalities:   inputs,
		SupportedOutputModalities:  []string{"text"},
		SupportedParameters:        params,
		ContextLength:              max(0, m.Context),
		MaxCompletionTokens:        max(0, m.MaxOutput),
		OutputTokenLimit:           max(0, m.MaxOutput),
	}, true
}

func (m catalogEntry) supportsChat(id string) bool {
	if len(m.Methods) > 0 {
		return slices.ContainsFunc(m.Methods, func(v string) bool {
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "chat", "chat/completions", "chat.completions", "chat_completions", "chat-completions":
				return true
			}
			return false
		})
	}
	for _, family := range []string{"minimax-h3", "minimax-hailuo", "t2v-01", "i2v-01", "s2v-01", "image-01", "speech", "music"} {
		if id == family || strings.HasPrefix(id, family+"-") {
			return false
		}
	}
	return id != "minimax-internal-model"
}

func (c client) models(k credential) (api.ModelResponse, error) {
	out := api.ModelResponse{Provider: k.Type, Models: []api.ModelInfo{}}
	if k.Disabled {
		return out, nil
	}
	var res api.HTTPResponse
	if err := c.call(abi.MethodHostHTTPDo, c.request(k.base()+"/v1/models", k.Access, nil), &res); err != nil {
		return out, err
	}
	if err := status(res.StatusCode, res.Headers); err != nil {
		return out, err
	}
	var list struct {
		Data   []catalogEntry `json:"data"`
		Models []catalogEntry `json:"models"`
	}
	if json.Unmarshal(res.Body, &list) != nil {
		return out, errors.New("无效的 MiniMax 模型目录")
	}
	entries := list.Data
	if len(entries) == 0 {
		entries = list.Models
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		entry.ID = strings.TrimSpace(entry.ID)
		if entry.ID == "" || seen[entry.ID] {
			continue
		}
		if model, ok := entry.chatModel(); ok {
			seen[entry.ID] = true
			out.Models = append(out.Models, model)
		}
	}
	if len(out.Models) == 0 {
		return out, errors.New("MiniMax 未返回可用模型")
	}
	return out, nil
}
