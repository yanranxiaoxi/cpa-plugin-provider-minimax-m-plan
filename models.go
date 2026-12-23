package main

import (
	"encoding/json"
	"errors"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type catalogEntry struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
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
		if entry.ID == "" || seen[entry.ID] {
			continue
		}
		seen[entry.ID] = true
		owned := entry.OwnedBy
		if owned == "" {
			owned = "minimax"
		}
		object := entry.Object
		if object == "" {
			object = "model"
		}
		out.Models = append(out.Models, api.ModelInfo{
			ID:          entry.ID,
			Object:      object,
			Created:     entry.Created,
			OwnedBy:     owned,
			Type:        "minimax",
			DisplayName: entry.ID,
			Name:        entry.ID,
			SupportedParameters: []string{
				"tools", "tool_choice", "stream", "max_tokens", "temperature", "top_p",
			},
		})
	}
	if len(out.Models) == 0 {
		return out, errors.New("MiniMax 未返回可用模型")
	}
	return out, nil
}
