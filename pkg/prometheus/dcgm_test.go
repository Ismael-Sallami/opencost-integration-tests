package prometheus

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDCGMQueries(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "average",
			got:  DCGMAvgOverTime(`{container!=""}`, "1h"),
			want: `(sum_over_time(DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{container!=""}[1h]) + sum_over_time(DCGM_FI_PROF_GR_ENGINE_ACTIVE{container!=""}[1h]) or sum_over_time(DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{container!=""}[1h]) or sum_over_time(DCGM_FI_PROF_GR_ENGINE_ACTIVE{container!=""}[1h])) / (count_over_time(DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{container!=""}[1h]) + count_over_time(DCGM_FI_PROF_GR_ENGINE_ACTIVE{container!=""}[1h]) or count_over_time(DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{container!=""}[1h]) or count_over_time(DCGM_FI_PROF_GR_ENGINE_ACTIVE{container!=""}[1h]))`,
		},
		{
			name: "max",
			got:  DCGMMaxOverTime(`{container!=""}`, "24h"),
			want: `(max_over_time(DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{container!=""}[24h]) >= max_over_time(DCGM_FI_PROF_GR_ENGINE_ACTIVE{container!=""}[24h]) or max_over_time(DCGM_FI_PROF_GR_ENGINE_ACTIVE{container!=""}[24h]) or max_over_time(DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{container!=""}[24h]))`,
		},
		{
			name: "decoder",
			got:  DCGMDecoderAvgOverTime(`{container!=""}`, "24h"),
			want: `(avg_over_time(DCGM_FI_DEV_DEC_UTIL_RATIO{container!=""}[24h]) or avg_over_time(DCGM_FI_DEV_DEC_UTIL{container!=""}[24h]))`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", tt.got, tt.want)
			}
		})
	}
}

func TestConstructRawPromQLQueryURL(t *testing.T) {
	c := &Client{baseURL: "http://prom"}
	queryTime := int64(1700000000)
	query := `max(up{job="a"}) by (pod)`

	want := "http://prom/api/v1/query?query=" + url.QueryEscape(query) + "&time=1700000000"
	if got := c.ConstructRawPromQLQueryURL(query, &queryTime); got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	want = "http://prom/api/v1/query?query=" + url.QueryEscape(query)
	if got := c.ConstructRawPromQLQueryURL(query, nil); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestRunRawPromQLQueryErrors(t *testing.T) {
	tests := []struct {
		name    string
		code    int
		body    string
		wantErr bool
	}{
		{"success", http.StatusOK, `{"status":"success","data":{"resultType":"vector","result":[]}}`, false},
		{"error status in body", http.StatusOK, `{"status":"error","errorType":"bad_data","error":"parse error"}`, true},
		{"bad request", http.StatusBadRequest, `{"status":"error","errorType":"bad_data","error":"parse error"}`, true},
		{"server error", http.StatusInternalServerError, `oops`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			c := &Client{baseURL: srv.URL, httpClient: srv.Client()}
			_, err := c.RunRawPromQLQuery("up", nil, t)
			if (err != nil) != tt.wantErr {
				t.Errorf("RunRawPromQLQuery() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
