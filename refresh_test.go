package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func TestRefreshScheduleSurvivesTwoRotations(t *testing.T) {
	raw := []byte(fixture)
	previous := "refresh-fixture"
	for i, ttl := range []int{7200, 10} {
		next := fmt.Sprintf("rotate-%d", i)
		s := mockHost(t, func(req api.HTTPRequest) mockResponse {
			if queryValue(string(req.Body), "refresh_token") != previous {
				t.Fatal("stale refresh grant")
			}
			return mockResponse{Status: 200, Body: fmt.Sprintf(`{"status":"success","access_token":"access-%d","refresh_token":%q,"expires_in":%d}`, i, next, ttl)}
		})
		resp := rpc[api.AuthRefreshResponse](t, s, abi.MethodAuthRefresh, api.AuthRefreshRequest{AuthID: "fixed", StorageJSON: raw})
		raw = resp.Auth.StorageJSON
		var doc map[string]any
		if json.Unmarshal(raw, &doc) != nil || doc["expires_at"] != doc["expired"] || doc["refresh_token"] != next {
			t.Fatal("inconsistent saved grant")
		}
		reloaded := rpc[api.AuthParseResponse](t, s, abi.MethodAuthParse, api.AuthParseRequest{RawJSON: raw})
		for _, a := range []api.AuthData{resp.Auth, reloaded.Auth} {
			interval, err := time.ParseDuration(a.Attributes["refresh_interval"])
			half := time.Duration(ttl) * time.Second / 2
			if err != nil || interval > half || interval < half-time.Second || a.Metadata["refresh_token"] != next || a.Metadata["expired"] != doc["expired"] {
				t.Fatalf("bad schedule on rotation %d: %v", i, interval)
			}
			exp, _ := time.Parse(time.RFC3339, doc["expired"].(string))
			if !a.NextRefreshAfter.Before(exp) || !a.NextRefreshAfter.After(time.Now()) {
				t.Fatal("refresh outside validity period")
			}
		}
		previous = next
	}
}

func TestNoScheduleWithoutRefreshGrant(t *testing.T) {
	k, _ := parse([]byte(fixture))
	k.Refresh = ""
	a := k.auth(nil, "")
	if a.Attributes["refresh_interval"] != "" || !a.NextRefreshAfter.IsZero() {
		t.Fatal("unrefreshable account scheduled")
	}
}
