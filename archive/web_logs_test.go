package archive

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLogsEndpointRoundTrip(t *testing.T) {
	ClearLogs()
	defer ClearLogs()
	_, _ = globalLogRing.Write([]byte("first\nsecond\n"))

	_, ts := newControlTestServer(t, nil, WebAuthConfig{})

	// GET returns the buffered lines oldest-first with a matching count.
	resp, err := http.Get(ts.URL + "/api/logs")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status=%d", resp.StatusCode)
	}
	var got struct {
		Count int      `json:"count"`
		Logs  []string `json:"logs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got.Count != 2 || len(got.Logs) != 2 || got.Logs[0] != "first" || got.Logs[1] != "second" {
		t.Fatalf("GET payload=%+v", got)
	}

	// DELETE clears the shared buffer.
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/logs", nil)
	del, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	del.Body.Close()
	if del.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status=%d", del.StatusCode)
	}
	resp, err = http.Get(ts.URL + "/api/logs")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Count != 0 || len(got.Logs) != 0 {
		t.Fatalf("after DELETE payload=%+v", got)
	}

	// Only GET/HEAD/DELETE are allowed: POST is a client error, not a write.
	post, err := http.NewRequest(http.MethodPost, ts.URL+"/api/logs", nil)
	if err != nil {
		t.Fatal(err)
	}
	postResp, err := http.DefaultClient.Do(post)
	if err != nil {
		t.Fatal(err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status=%d, want 405", postResp.StatusCode)
	}
}

func TestLogsEndpointRequiresAuth(t *testing.T) {
	ClearLogs()
	defer ClearLogs()
	_, ts := newControlTestServer(t, nil, WebAuthConfig{Token: "sek"})

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		req, _ := http.NewRequest(method, ts.URL+"/api/logs", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s without token status=%d, want 401", method, resp.StatusCode)
		}
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/logs", nil)
	req.Header.Set("Authorization", "Bearer sek")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET with token status=%d, want 200", resp.StatusCode)
	}
}
