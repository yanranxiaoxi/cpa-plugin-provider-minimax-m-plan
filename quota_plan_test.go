package main

import (
	"testing"
	"time"
)

func TestQuotaRequiresExplicitPlanName(t *testing.T) {
	for _, provider := range []string{cn, global} {
		for _, tc := range []struct{ fields, want string }{
			{``, ""},
			{`"plan_name":null,`, ""},
			{`"plan_name":"  ",`, ""},
			{`"plan_name":123,`, ""},
			{`"plan_type":"general","region":"cn",`, ""},
			{`"plan_name":"  Explore  ",`, "Explore"},
		} {
			body := `{` + tc.fields + `"model_remains":[{"model_name":"general","current_interval_remaining_percent":60}]}`
			q, err := parseQuota([]byte(body), provider, time.Time{})
			if err != nil || len(q.Groups) != 1 {
				t.Fatalf("%s %s: missing quota: %+v, %v", provider, tc.fields, q, err)
			}
			sub := q.Subscription
			if tc.want == "" {
				if sub != nil {
					t.Fatalf("%s %s: invented subscription: %+v", provider, tc.fields, sub)
				}
			} else if sub == nil || sub.Plan != tc.want || sub.TierName != "" || sub.TierID != "" {
				t.Fatalf("%s %s: expected only %q, got %+v", provider, tc.fields, tc.want, sub)
			}
		}
	}
}
