package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"flowsilicon/internal/config"

	"github.com/gin-gonic/gin"
)

func TestHandleModelsRequestUpdatesContentLengthAfterFiltering(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstreamBody := `{"object":"list","data":[{"id":"model-a","object":"model"},{"id":"model-disabled","object":"model"}]}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(upstreamBody)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(upstreamBody))
	}))
	defer upstream.Close()

	cfg := &config.Config{}
	cfg.ApiProxy.BaseURL = upstream.URL
	cfg.App.DisabledModels = []string{"model-disabled"}
	config.UpdateConfig(cfg)

	router := gin.New()
	router.GET("/v1/models", func(c *gin.Context) {
		HandleModelsRequest(c, "test-api-key")
	})

	proxySrv := httptest.NewServer(router)
	defer proxySrv.Close()

	resp, err := http.Get(proxySrv.URL + "/v1/models")
	if err != nil {
		t.Fatalf("GET /v1/models failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading response body failed (likely Content-Length mismatch): %v", err)
	}

	if gotCL := resp.Header.Get("Content-Length"); gotCL != "" {
		if cl, err := strconv.Atoi(gotCL); err != nil || cl != len(body) {
			t.Fatalf("Content-Length header = %q, actual body length = %d", gotCL, len(body))
		}
	}

	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("failed to unmarshal response JSON: %v (body=%q)", err, string(body))
	}
	if len(parsed.Data) != 1 || parsed.Data[0].ID != "model-a" {
		t.Fatalf("unexpected filtered models: %+v", parsed.Data)
	}
}
