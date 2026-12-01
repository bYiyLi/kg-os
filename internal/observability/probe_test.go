package observability

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExpectedMCPHealthProbeDoesNotInflateErrorRate(t *testing.T) {
	observer, output := testObserver(t, "INFO")
	handler := HTTPMiddleware(observer, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	for index := 0; index < 12; index++ {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/mcp", nil))
		if response.Code != http.StatusUnauthorized || response.Header().Get(RequestIDHeader) == "" {
			t.Fatal("MCP probe lost authentication or request ID")
		}
	}
	snapshot := observer.Snapshot()
	if snapshot.HTTP.RequestsTotal != 0 || snapshot.HTTP.Non2xxTotal != 0 ||
		snapshot.HTTP.InFlight != 0 || output.Len() != 0 {
		t.Fatalf("expected probe inflated diagnostics: %+v %s", snapshot.HTTP, output.String())
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if observer.Snapshot().HTTP.Non2xxTotal != 1 {
		t.Fatal("real unauthorized POST must be included in HTTP metrics")
	}
	observer.HTTPProbeEnd()
	if observer.Snapshot().HTTP.InFlight != 0 {
		t.Fatal("probe counter underflow")
	}
}

func TestHTTPMiddlewarePanicRetainsErrorMetricsAndPropagatesPanic(t *testing.T) {
	observer, output := testObserver(t, "INFO")
	handler := HTTPMiddleware(observer, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("private-handler-panic")
	}))
	response := httptest.NewRecorder()
	func() {
		defer func() {
			if recovered := recover(); recovered != "private-handler-panic" {
				t.Fatalf("panic swallowed or replaced: %v", recovered)
			}
		}()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/graph/execute", nil))
	}()
	stats := observer.Snapshot()
	if stats.HTTP.RequestsTotal != 1 || stats.HTTP.Non2xxTotal != 1 || stats.HTTP.InFlight != 0 {
		t.Fatalf("panic lost in-flight/error metrics: %+v", stats.HTTP)
	}
	// A panic emits one exception event and one request access event. They
	// are distinct diagnostics for the same request, not duplicate records.
	lines := parsedLines(t, output.String())
	if len(lines) != 2 {
		t.Fatalf("panic should emit one panic event and one request event; got %d: %#v", len(lines), lines)
	}
	requestID := response.Header().Get(RequestIDHeader)
	if requestID == "" {
		t.Fatal("panic response lost the server-generated request ID")
	}
	panicEvent, requestEvent := lines[0], lines[1]
	if panicEvent["event"] != "http.handler.panic" || panicEvent["component"] != "http" ||
		panicEvent["level"] != "ERROR" || panicEvent["cause_class"] != "panic" ||
		panicEvent["request_id"] != requestID {
		t.Fatalf("panic diagnostic is incomplete or uncorrelated: %#v", panicEvent)
	}
	if requestEvent["event"] != "http.request.finished" || requestEvent["component"] != "http" ||
		requestEvent["level"] != "ERROR" || requestEvent["request_id"] != requestID ||
		requestEvent["route"] != "api" || requestEvent["operation"] != "graph.execute" ||
		requestEvent["method"] != "POST" || requestEvent["outcome"] != "error" ||
		requestEvent["status"] != float64(http.StatusInternalServerError) {
		t.Fatalf("request access event is incomplete or uncorrelated: %#v", requestEvent)
	}
	if bytes.Contains(output.Bytes(), []byte("private-handler-panic")) {
		t.Fatal("panic payload leaked into access logs")
	}
}
