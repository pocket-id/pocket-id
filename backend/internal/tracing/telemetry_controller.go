package tracing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/pocket-id/pocket-id/backend/internal/version"
)

// maxTelemetryBodySize caps the size of a browser telemetry payload we're willing to forward.
const maxTelemetryBodySize = 1 << 20 // 1 MiB

// maxTelemetryBatches bounds the resourceSpans of a payload, of which the browser's exporter sends a single one
const maxTelemetryBatches = 10

type telemetryController struct {
	targetURL string
	client    *http.Client
}

// NewTelemetryController registers an endpoint that receives OTLP/HTTP JSON trace payloads from the browser SPA and forwards them to the OpenTelemetry collector the backend already exports to.
// The route is only registered when the backend is configured to export traces via OTLP to a resolved collector endpoint, otherwise it's left unregistered and requests return 404.
func NewTelemetryController(router gin.IRouter, rateLimit gin.HandlerFunc) {
	// Only register the route when the browser's traces can actually be forwarded to a collector.
	if !FrontendTracingEnabled() {
		return
	}

	tc := &telemetryController{
		targetURL: otlpTracesEndpoint(),
		client:    &http.Client{Timeout: 10 * time.Second},
	}
	router.POST("/internal/telemetry/traces", rateLimit, tc.forwardTraces)
}

// frontendTracingEnabled reports whether the browser SPA should export traces.
// It's true only when trace export over OTLP is enabled and an OTLP/HTTP collector endpoint is resolvable: browser spans are forwarded to that collector by the telemetry endpoint, so without it there's nowhere to send them.
// The frontend reads this flag (via the public app config) to decide whether to start tracing at all, instead of POSTing spans to an endpoint that isn't registered.
func FrontendTracingEnabled() bool {
	return os.Getenv("OTEL_TRACES_EXPORTER") == "otlp" && otlpTracesEndpoint() != ""
}

func (tc *telemetryController) forwardTraces(c *gin.Context) {
	// Read the payload, whose size is capped
	payload, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxTelemetryBodySize))
	if err != nil {
		_ = c.Error(fmt.Errorf("failed to read telemetry payload: %w", err))
		c.Status(http.StatusBadRequest)
		return
	}

	payload, err = withFrontendResource(payload, version.Current)
	if err != nil {
		_ = c.Error(fmt.Errorf("invalid telemetry payload: %w", err))
		c.Status(http.StatusBadRequest)
		return
	}

	// Forward the payload to the collector
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, tc.targetURL, bytes.NewReader(payload))
	if err != nil {
		_ = c.Error(fmt.Errorf("failed to build telemetry forward request: %w", err))
		c.Status(http.StatusBadGateway)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := tc.client.Do(req)
	if err != nil {
		_ = c.Error(fmt.Errorf("failed to forward telemetry to collector: %w", err))
		c.Status(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	c.Status(resp.StatusCode)
}

// telemetryBatch holds the spans of an OTLP/HTTP JSON batch as they were sent
type telemetryBatch struct {
	Resource   json.RawMessage `json:"resource"`
	ScopeSpans json.RawMessage `json:"scopeSpans,omitempty"`
}

// withFrontendResource replaces the resource of every batch of spans in an OTLP/HTTP JSON payload with the frontend of this build
// Anyone can send a payload, so its own resource could claim that the spans come from the backend or another service
func withFrontendResource(payload []byte, serviceVersion string) ([]byte, error) {
	// Only known fields are decoded and forwarded, because collectors also read other spellings such as "resource_spans"
	// Every batch gets a resource of its own, so a payload of empty batches would grow to a multiple of its size
	// Decoding into an array skips the elements beyond its length, so an oversized payload is refused without holding all of its batches
	var request struct {
		ResourceSpans [maxTelemetryBatches + 1]*telemetryBatch `json:"resourceSpans"`
	}
	err := json.Unmarshal(payload, &request)
	if err != nil {
		return nil, err
	}
	if request.ResourceSpans[maxTelemetryBatches] != nil {
		return nil, fmt.Errorf("payload has more than %d batches", maxTelemetryBatches)
	}

	resource, err := json.Marshal(map[string]any{"attributes": []map[string]any{
		{"key": "service.name", "value": map[string]string{"stringValue": "pocket-id-frontend"}},
		{"key": "service.version", "value": map[string]string{"stringValue": serviceVersion}},
	}})
	if err != nil {
		return nil, err
	}
	batches := make([]telemetryBatch, 0, maxTelemetryBatches)
	for _, batch := range request.ResourceSpans {
		if batch != nil {
			batches = append(batches, telemetryBatch{Resource: resource, ScopeSpans: batch.ScopeSpans})
		}
	}
	return json.Marshal(map[string]any{"resourceSpans": batches})
}

// otlpTracesEndpoint derives the collector's OTLP/HTTP traces URL from the standard OpenTelemetry environment variables.
// It returns an empty string when no OTLP endpoint is configured, in which case the telemetry route is not registered.
// The endpoint must speak OTLP/HTTP (typically port 4318).
func otlpTracesEndpoint() string {
	v := os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")
	if v != "" {
		return v
	}

	base := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if base == "" {
		return ""
	}

	return strings.TrimRight(base, "/") + "/v1/traces"
}
