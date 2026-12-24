package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const quotaPath = "/v1/token_plan/remains"

type quotaModel struct {
	ModelName                string      `json:"model_name"`
	IntervalStatus           *flexNumber `json:"current_interval_status"`
	IntervalTotal            *flexNumber `json:"current_interval_total_count"`
	IntervalUsage            *flexNumber `json:"current_interval_usage_count"`
	IntervalRemainingPercent *flexNumber `json:"current_interval_remaining_percent"`
	EndTime                  flexNumber  `json:"end_time"`
	WeeklyStatus             *flexNumber `json:"current_weekly_status"`
	WeeklyTotal              *flexNumber `json:"current_weekly_total_count"`
	WeeklyUsage              *flexNumber `json:"current_weekly_usage_count"`
	WeeklyRemainingPercent   *flexNumber `json:"current_weekly_remaining_percent"`
	WeeklyEndTime            flexNumber  `json:"weekly_end_time"`
	WeeklyBoostPermille      *flexNumber `json:"weekly_boost_permille"`
}

type quotaResponse struct {
	BaseResp struct {
		StatusCode flexNumber `json:"status_code"`
	} `json:"base_resp"`
	PlanName     any          `json:"plan_name"`
	ModelRemains []quotaModel `json:"model_remains"`
}

func (c client) quota(k credential) (api.QuotaFetchResponse, error) {
	var out api.QuotaFetchResponse
	if k.Disabled {
		return out, errors.New("MiniMax 凭据已禁用")
	}
	var res api.HTTPResponse
	if err := c.call(abi.MethodHostHTTPDo, c.request(k.base()+quotaPath, k.Access, nil), &res); err != nil {
		return out, err
	}
	if err := status(res.StatusCode, res.Headers); err != nil {
		return out, err
	}
	return parseQuota(res.Body, k.Type, time.Now())
}

func parseQuota(body []byte, provider string, now time.Time) (api.QuotaFetchResponse, error) {
	var out api.QuotaFetchResponse
	var in quotaResponse
	if json.Unmarshal(body, &in) != nil {
		return out, errors.New("无效的 MiniMax 额度响应")
	}
	if code := flexFloat(in.BaseResp.StatusCode); code != 0 {
		return out, fmt.Errorf("MiniMax 额度查询返回错误码 %g", code)
	}
	if len(in.ModelRemains) == 0 {
		return out, errors.New("MiniMax 未返回可用的额度窗口")
	}
	seen := make(map[string]bool, len(in.ModelRemains))
	for _, m := range in.ModelRemains {
		if m.unavailable() {
			continue
		}
		label := quotaGroupName(m.ModelName, provider)
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		group := api.QuotaGroup{DisplayName: label}
		if bucket, ok := m.intervalBucket(label, now); ok {
			group.Buckets = append(group.Buckets, bucket)
		}
		if bucket, ok := m.weeklyBucket(label, now); ok {
			group.Buckets = append(group.Buckets, bucket)
		}
		if len(group.Buckets) > 0 {
			out.Groups = append(out.Groups, group)
		}
	}
	if len(out.Groups) == 0 {
		return out, errors.New("MiniMax 未返回可用的额度窗口")
	}
	// The CLI's quota schema does not require a plan name. Never infer one
	// from the API region, quota pool, or window size.
	name, _ := in.PlanName.(string)
	if name = strings.TrimSpace(name); name != "" {
		out.Subscription = &api.QuotaSubscription{Plan: name}
	}
	return out, nil
}

func quotaGroupName(name, provider string) string {
	if provider == cn {
		switch name {
		case "general":
			return "通用"
		case "video":
			return "视频"
		}
	}
	return name
}

func (m quotaModel) unavailable() bool {
	interval, _ := optNumber(m.IntervalTotal)
	weekly, _ := optNumber(m.WeeklyTotal)
	return interval == 0 && weekly == 0 && statusOf(m.IntervalStatus) == 3 && statusOf(m.WeeklyStatus) == 3
}

func statusOf(value *flexNumber) int {
	v, ok := optNumber(value)
	if !ok {
		return 0
	}
	return int(v)
}

func (m quotaModel) intervalBucket(label string, now time.Time) (api.QuotaBucket, bool) {
	return makeQuotaBucket("5h", "5 小时", m.IntervalTotal, m.IntervalUsage, m.IntervalRemainingPercent,
		statusOf(m.IntervalStatus), 1000, absoluteTime(m.EndTime))
}

func (m quotaModel) weeklyBucket(label string, now time.Time) (api.QuotaBucket, bool) {
	boost := 1000.0
	if value, ok := optNumber(m.WeeklyBoostPermille); ok && value > 0 {
		boost = value
	}
	return makeQuotaBucket("weekly", "每周", m.WeeklyTotal, m.WeeklyUsage, m.WeeklyRemainingPercent,
		statusOf(m.WeeklyStatus), boost, absoluteTime(m.WeeklyEndTime))
}

func makeQuotaBucket(window, windowLabel string, totalValue, countValue, percentValue *flexNumber, status int, boost float64, reset time.Time) (api.QuotaBucket, bool) {
	bucket := api.QuotaBucket{Window: window}
	if !reset.IsZero() {
		bucket.ResetTime = reset.UTC().Format(time.RFC3339)
	}
	prefix := windowLabel
	if status == 3 {
		bucket.RemainingFraction = 1
		bucket.Description = prefix + " · 不限"
		return bucket, true
	}
	total, hasTotal := optNumber(totalValue)
	count, hasCount := optNumber(countValue)
	percent, hasPercent := optNumber(percentValue)
	if status == 2 {
		bucket.RemainingFraction = 0
		if hasTotal && total > 0 {
			bucket.Description = fmt.Sprintf("%s · 剩余 0 / %s", prefix, formatQuotaNumber(total))
		} else {
			bucket.Description = prefix + " · 已用尽"
		}
		return bucket, true
	}
	if hasPercent {
		pct := math.Max(0, math.Min(100, percent*boost/1000))
		bucket.RemainingFraction = pct / 100
		if remaining, ok := resolveQuotaCounts(count, total, hasCount, hasTotal, percent, hasPercent); ok {
			bucket.Description = fmt.Sprintf("%s · 剩余 %s / %s（%d%%）", prefix, formatQuotaNumber(remaining), formatQuotaNumber(total), int(math.Round(pct)))
		} else {
			bucket.Description = fmt.Sprintf("%s · 剩余 %d%%", prefix, int(math.Round(pct)))
		}
		return bucket, true
	}
	if hasTotal && hasCount && total > 0 {
		remaining, ok := resolveQuotaCounts(count, total, true, true, percent, false)
		if !ok {
			return api.QuotaBucket{}, false
		}
		fraction := remaining / total
		if boost > 0 && boost != 1000 {
			fraction = math.Min(1, fraction*boost/1000)
		}
		bucket.RemainingFraction = math.Max(0, math.Min(1, fraction))
		bucket.Description = fmt.Sprintf("%s · 剩余 %s / %s", prefix, formatQuotaNumber(remaining), formatQuotaNumber(total))
		return bucket, true
	}
	return api.QuotaBucket{}, false
}

// resolveQuotaCounts mirrors MiniMax CLI: `usage_count` may be remaining
// (legacy) or consumed (newer). remaining_percent disambiguates the two.
func resolveQuotaCounts(reported, total float64, hasReported, hasTotal bool, percent float64, hasPercent bool) (float64, bool) {
	if !hasReported || !hasTotal || math.IsNaN(reported) || math.IsNaN(total) || total <= 0 || reported < 0 || reported > total {
		return 0, false
	}
	remaining := reported
	if hasPercent && !math.IsNaN(percent) {
		asRemaining := reported / total * 100
		asUsed := (total - reported) / total * 100
		remainingDistance := math.Abs(asRemaining - percent)
		usedDistance := math.Abs(asUsed - percent)
		if math.Min(remainingDistance, usedDistance) > 1 {
			return 0, false
		}
		if usedDistance < remainingDistance {
			remaining = total - reported
		}
	}
	return remaining, true
}

func formatQuotaNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
