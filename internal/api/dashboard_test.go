package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOverviewEndpoint(t *testing.T) {
	st := openTestStore(t)
	srv := httptest.NewServer(NewRouter(st, Options{}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/overview")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["total_reviews"]; !ok {
		t.Errorf("body = %v", body)
	}
}

func getStatus(t *testing.T, url string) int {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestSPAFallbackRewritesDeepLinks(t *testing.T) {
	st := openTestStore(t)
	srv := httptest.NewServer(NewRouter(st, Options{}))
	defer srv.Close()

	// A deep link must be rewritten to "/" rather than 404ing on its own,
	// so the two agree: 200 when the dashboard has been built into
	// internal/api/static/, 404 when it has not. Asserting they agree keeps
	// this test honest whether or not `make web` has run.
	root := getStatus(t, srv.URL+"/")
	deep := getStatus(t, srv.URL+"/trends")
	if root != deep {
		t.Errorf("deep link status = %d, root = %d; SPA fallback not applied", deep, root)
	}

	// A dotted path must NOT be rewritten - it is an asset request.
	if asset := getStatus(t, srv.URL+"/missing.js"); asset != http.StatusNotFound {
		t.Errorf("missing asset status = %d, want 404", asset)
	}
}

func TestReviewsEndpointReturnsTotal(t *testing.T) {
	st := openTestStore(t)
	srv := httptest.NewServer(NewRouter(st, Options{}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/reviews?limit=5")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var body struct {
		Reviews []map[string]any `json:"reviews"`
		Total   *int             `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Total == nil {
		t.Fatal("response has no total field")
	}
	if *body.Total != len(body.Reviews) {
		t.Errorf("total = %d, len(reviews) = %d", *body.Total, len(body.Reviews))
	}
}
