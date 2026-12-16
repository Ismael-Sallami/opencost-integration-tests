package prometheus

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// dcgm-exporter 4.9.0 renamed two of the metrics OpenCost reads. Each list has
// the 4.9.0 name first and the older name second. A cluster can expose either
// name, or both while it is being upgraded, so the ground truth reads both.
var (
	DCGMGREngineMetrics = []string{"DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO", "DCGM_FI_PROF_GR_ENGINE_ACTIVE"}
	DCGMDecoderMetrics  = []string{"DCGM_FI_DEV_DEC_UTIL_RATIO", "DCGM_FI_DEV_DEC_UTIL"}
)

// DCGMAvgOverTime returns the average of a GR engine metric over window,
// taking the samples of both names into account. It mirrors the query
// OpenCost runs: when the exporter switches names inside the window and the
// other labels stay the same, the average covers the samples of both names.
// With only one name present it gives the same result as avg_over_time.
func DCGMAvgOverTime(selector, window string) string {
	return fmt.Sprintf("%s / %s",
		dcgmSum("sum_over_time", selector, window),
		dcgmSum("count_over_time", selector, window))
}

// DCGMMaxOverTime returns the highest value of a GR engine metric over window,
// across both names.
func DCGMMaxOverTime(selector, window string) string {
	newMax, oldMax := dcgmRanges("max_over_time", DCGMGREngineMetrics, selector, window)
	return fmt.Sprintf("(%s >= %s or %s or %s)", newMax, oldMax, oldMax, newMax)
}

// DCGMDecoderAvgOverTime returns avg_over_time of the decoder metric under
// whichever name is present. Only its labels are used, so the change of unit
// between the two names does not matter.
func DCGMDecoderAvgOverTime(selector, window string) string {
	newPart, oldPart := dcgmRanges("avg_over_time", DCGMDecoderMetrics, selector, window)
	return fmt.Sprintf("(%s or %s)", newPart, oldPart)
}

func dcgmSum(fn, selector, window string) string {
	newPart, oldPart := dcgmRanges(fn, DCGMGREngineMetrics, selector, window)
	return fmt.Sprintf("(%s + %s or %s or %s)", newPart, oldPart, newPart, oldPart)
}

func dcgmRanges(fn string, metrics []string, selector, window string) (string, string) {
	return fmt.Sprintf("%s(%s%s[%s])", fn, metrics[0], selector, window),
		fmt.Sprintf("%s(%s%s[%s])", fn, metrics[1], selector, window)
}

// ConstructRawPromQLQueryURL builds the instant query URL for a PromQL
// expression that PrometheusInput cannot express.
func (c *Client) ConstructRawPromQLQueryURL(query string, queryTime *int64) string {
	promURL := fmt.Sprintf("%s/api/v1/query?query=%s", c.baseURL, url.QueryEscape(query))
	if queryTime != nil {
		promURL = fmt.Sprintf("%s&time=%d", promURL, *queryTime)
	}
	return promURL
}

// RunRawPromQLQuery runs a PromQL expression as an instant query.
func (c *Client) RunRawPromQLQuery(query string, queryTime *int64, t *testing.T) (PrometheusResponse, error) {
	promURL := c.ConstructRawPromQLQueryURL(query, queryTime)
	t.Logf("Running PromQL Query: %s", promURL)

	var promData PrometheusResponse
	promResp, err := c.get(promURL)
	if err != nil {
		return promData, fmt.Errorf("failed to query Prometheus: %v", err)
	}
	defer promResp.Body.Close()

	if promResp.StatusCode != http.StatusOK {
		return promData, fmt.Errorf("failed to query Prometheus: HTTP %d", promResp.StatusCode)
	}
	if err := json.NewDecoder(promResp.Body).Decode(&promData); err != nil {
		return promData, fmt.Errorf("failed to query Prometheus: %v", err)
	}
	if promData.Status != "success" {
		return promData, fmt.Errorf("failed to query Prometheus: status %q", promData.Status)
	}
	return promData, nil
}
