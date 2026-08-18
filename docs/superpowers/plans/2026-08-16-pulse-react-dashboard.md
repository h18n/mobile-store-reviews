# Pulse React Dashboard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the vanilla embedded dashboard with a React + Vite + TypeScript SPA in `web/`, wired to the real JSON API and embedded into the Go binary via the existing `go:embed`.

**Architecture:** Five targeted Go changes widen the API just enough to reproduce the design faithfully (review meta fields, a shared filter clause, a real review count, CSV multi-theme filtering, and two small read-only endpoints). The frontend is a Vite SPA building straight into `internal/api/static/`, with TanStack Query for data, CSS modules over a token file for styling, and pure helper modules for all formatting and metric pivots.

**Tech Stack:** Go 1.25.8, SQLite. React 18, Vite 5, TypeScript, react-router-dom, @tanstack/react-query, Vitest.

**Spec:** `docs/superpowers/specs/2026-08-16-pulse-dashboard-design.md`

## Global Constraints

- Go module path is `git.redbus.com/platforms/mobile-store-reviews`. All internal imports use it.
- **No new SQL migration.** `reviews.app_version`, `reviews.country`, and `sync_runs` already exist.
- **`internal/api/spa.go` is never modified.** Its `//go:embed static/*` directive already matches `.gitkeep` (a direct glob matches dot-prefixed files); its dotless-path rewrite already provides history-mode fallback.
- Design tokens are final. Copy hex values verbatim from the spec; never re-derive or approximate.
- Multi-theme filtering is **OR** semantics — a review matches if it carries any selected theme.
- `type_source` value `llm` renders as the string `"AI"` in the UI only. The wire value is never rewritten in cache or request bodies.
- **No auth, no login screen.** Every request goes through the single wrapper in `src/api/client.ts`, which is the only place a future auth header lands.
- **Not built:** the Ask panel, any source connect/disconnect UI, a structured report-detail endpoint.
- Go tests are table-driven and match the style of `internal/store/dashboard_test.go`.
- Existing Go test helpers: `openTestDB(t)` in package `store`, `openTestStore(t)` in package `api`.
- Commit after every task.

---

## File Structure

**Go — modified:**
- `internal/store/dashboard.go` — `ReviewListItem` fields, shared filter clause, `ListReviews`, `CountReviews`
- `internal/store/sync_runs.go` — `LatestSyncRun`
- `internal/api/dashboard.go` — `/api/reviews` returns `total`
- `internal/api/router.go` — `Options` struct, `NewRouter` signature, two new routes
- `internal/config/config.go` — `AppConfig.Name`
- `main.go` — resolves the display name, passes `Options`

**Go — created:**
- `internal/api/source.go` — `/api/source` + `/api/sync-status`
- `internal/api/source_test.go`, `internal/store/reviews_count_test.go`

**Go — deleted:**
- `internal/api/static/index.html`, `style.css`, `app.js`

**Frontend — created (all under `web/`):**
- `vite.config.ts`, `package.json`, `tsconfig.json`, `index.html`
- `src/main.tsx`, `src/App.tsx`
- `src/api/client.ts` (fetch wrapper), `types.ts` (wire types), `hooks.ts` (query hooks)
- `src/theme/tokens.css`
- `src/lib/format.ts`, `transforms.ts` (+ `.test.ts` for each)
- `src/components/` — NavRail, TopBar, Chip, Stars, StoreBadge, SeverityPill, SentimentPill, StateViews
- `src/screens/` — Inbox (3 files), Overview, Trends, Reports, Sources

---

# Phase A — Backend

### Task 1: Review meta fields

**Files:**
- Modify: `internal/store/dashboard.go:17-27` (struct), `:74-100` (query), `:110` (scan)
- Test: `internal/store/dashboard_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `store.ReviewListItem` gains `AppVersion string \`json:"app_version"\`` and `Country string \`json:"country"\``.

- [ ] **Step 1: Write the failing test**

Append to `internal/store/dashboard_test.go`:

```go
func TestListReviewsIncludesMetaFields(t *testing.T) {
	st := openTestDB(t)
	ctx := context.Background()

	if _, err := st.UpsertReviews(ctx, []ingest.Review{{
		Store: ingest.StoreGooglePlay, ReviewID: "m1", Rating: 3,
		Title: "meta", Body: "body", AppVersion: "4.2.1", Country: "IN",
		CreatedAt: time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC),
	}}); err != nil {
		t.Fatal(err)
	}

	reviews, err := st.ListReviews(ctx, ReviewFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 {
		t.Fatalf("len(reviews) = %d, want 1", len(reviews))
	}
	if reviews[0].AppVersion != "4.2.1" {
		t.Errorf("AppVersion = %q, want 4.2.1", reviews[0].AppVersion)
	}
	if reviews[0].Country != "IN" {
		t.Errorf("Country = %q, want IN", reviews[0].Country)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/store/ -run TestListReviewsIncludesMetaFields`
Expected: FAIL — `reviews[0].AppVersion undefined (type ReviewListItem has no field or method AppVersion)`

- [ ] **Step 3: Add the struct fields**

In `internal/store/dashboard.go`, change `ReviewListItem` to:

```go
type ReviewListItem struct {
	ID         int64    `json:"id"`
	Store      string   `json:"store"`
	Rating     int      `json:"rating"`
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	CreatedAt  string   `json:"created_at"`
	AppVersion string   `json:"app_version"`
	Country    string   `json:"country"`
	Type       string   `json:"type"`
	TypeSource string   `json:"type_source"`
	Themes     []string `json:"themes"`
}
```

- [ ] **Step 4: Select and scan the new columns**

In `ListReviews`, change the first SELECT line from `SELECT r.id, r.store, r.rating, r.title, r.body, r.created_at,` to:

```sql
		SELECT r.id, r.store, r.rating, r.title, r.body, r.created_at,
		  r.app_version, r.country,
```

and change the `rows.Scan` call to:

```go
		if err := rows.Scan(&item.ID, &item.Store, &item.Rating, &item.Title, &item.Body,
			&item.CreatedAt, &item.AppVersion, &item.Country, &item.Type, &item.TypeSource); err != nil {
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/store/ ./internal/api/`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/store/dashboard.go internal/store/dashboard_test.go
git commit -m "feat(store): expose app_version and country on review list items"
```

---

### Task 2: Shared filter clause and multi-theme filtering

**Files:**
- Modify: `internal/store/dashboard.go` (`ListReviews` WHERE clause)
- Test: `internal/store/reviews_count_test.go` (create)

**Interfaces:**
- Consumes: `ReviewListItem` from Task 1.
- Produces: unexported `reviewFilterClause(f ReviewFilter) (string, []any)` and `splitThemes(raw string) []string`, both in package `store`. Task 3 calls `reviewFilterClause`.

- [ ] **Step 1: Write the failing test**

Create `internal/store/reviews_count_test.go`:

```go
package store

import (
	"context"
	"testing"
	"time"

	"git.redbus.com/platforms/mobile-store-reviews/internal/ingest"
	"git.redbus.com/platforms/mobile-store-reviews/internal/tagging"
)

// seedTaggedReviews inserts three reviews with known themes:
//   r1 google_play  themes: payment
//   r2 app_store    themes: search
//   r3 google_play  themes: payment, search   (must never be double-counted)
func seedTaggedReviews(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	if _, err := st.UpsertReviews(ctx, []ingest.Review{
		{Store: ingest.StoreGooglePlay, ReviewID: "r1", Rating: 1, Body: "pay",
			CreatedAt: time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC)},
		{Store: ingest.StoreAppStore, ReviewID: "r2", Rating: 2, Body: "find",
			CreatedAt: time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC)},
		{Store: ingest.StoreGooglePlay, ReviewID: "r3", Rating: 3, Body: "both",
			CreatedAt: time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC)},
	}); err != nil {
		t.Fatal(err)
	}

	themesByReviewID := map[string][]string{
		"r1": {"payment"},
		"r2": {"search"},
		"r3": {"payment", "search"},
	}
	for reviewID, themes := range themesByReviewID {
		var id int64
		if err := st.DB().QueryRow("SELECT id FROM reviews WHERE review_id=?;", reviewID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tags := []tagging.Tag{{
			ReviewID: id, Dimension: tagging.DimensionType, Label: "bug", Source: tagging.SourceRule,
		}}
		for _, theme := range themes {
			tags = append(tags, tagging.Tag{
				ReviewID: id, Dimension: tagging.DimensionTheme, Label: theme, Source: tagging.SourceRule,
			})
		}
		if err := st.ReplaceAutoTags(ctx, id, tags); err != nil {
			t.Fatal(err)
		}
	}
}

func TestListReviewsThemeFiltering(t *testing.T) {
	st := openTestDB(t)
	seedTaggedReviews(t, st)

	tests := []struct {
		name   string
		filter ReviewFilter
		want   int
	}{
		{"no filter", ReviewFilter{}, 3},
		{"single theme payment", ReviewFilter{Theme: "payment"}, 2},
		{"single theme search", ReviewFilter{Theme: "search"}, 2},
		{"csv themes is a union, not a sum", ReviewFilter{Theme: "payment,search"}, 3},
		{"csv tolerates spaces", ReviewFilter{Theme: " payment , search "}, 3},
		{"csv tolerates empty segments", ReviewFilter{Theme: "payment,,"}, 2},
		{"unknown theme matches nothing", ReviewFilter{Theme: "nonexistent"}, 0},
		{"theme and store combined", ReviewFilter{Theme: "payment,search", Store: "app_store"}, 1},
		{"theme and type combined", ReviewFilter{Theme: "payment", Type: "bug"}, 2},
		{"type that matches nothing", ReviewFilter{Type: "feature"}, 0},
	}

	ctx := context.Background()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.filter.Limit = 100
			got, err := st.ListReviews(ctx, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tc.want {
				t.Errorf("len(ListReviews) = %d, want %d", len(got), tc.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/store/ -run TestListReviewsThemeFiltering`
Expected: FAIL — the `csv themes is a union` case returns 0, because `label = 'payment,search'` matches no row.

- [ ] **Step 3: Add the shared clause builder**

Add to `internal/store/dashboard.go` (and add `"strings"` to its imports):

```go
// splitThemes parses a comma-separated theme filter, dropping blanks.
func splitThemes(raw string) []string {
	out := []string{}
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// reviewFilterClause builds the shared WHERE clause for ListReviews and
// CountReviews. Both must use it so their notions of a filter cannot drift.
// The table must be aliased "r" by the caller.
func reviewFilterClause(f ReviewFilter) (string, []any) {
	clause := "WHERE 1=1"
	args := []any{}

	if f.Store != "" {
		clause += " AND r.store = ?"
		args = append(args, f.Store)
	}
	if f.Type != "" {
		clause += ` AND EXISTS (SELECT 1 FROM review_tags tt
			WHERE tt.review_id = r.id AND tt.dimension = 'type' AND tt.label = ?)`
		args = append(args, f.Type)
	}
	if themes := splitThemes(f.Theme); len(themes) > 0 {
		placeholders := make([]string, len(themes))
		for i, theme := range themes {
			placeholders[i] = "?"
			args = append(args, theme)
		}
		// EXISTS is boolean, so a review carrying several selected themes
		// still yields exactly one row.
		clause += ` AND EXISTS (SELECT 1 FROM review_tags tt
			WHERE tt.review_id = r.id AND tt.dimension = 'theme'
			  AND tt.label IN (` + strings.Join(placeholders, ",") + `))`
	}
	return clause, args
}
```

- [ ] **Step 4: Rewrite ListReviews to use it**

Replace the query construction in `ListReviews` (everything from `rows, err := s.db.QueryContext(ctx, ` through the closing `)` of that call) with:

```go
	clause, args := reviewFilterClause(f)
	query := `
		SELECT r.id, r.store, r.rating, r.title, r.body, r.created_at,
		  r.app_version, r.country,
		  COALESCE((
		    SELECT label FROM review_tags t
		    WHERE t.review_id = r.id AND t.dimension = 'type'
		    ORDER BY CASE t.source WHEN 'human' THEN 0 WHEN 'llm' THEN 1 ELSE 2 END
		    LIMIT 1
		  ), 'other') AS type_label,
		  COALESCE((
		    SELECT source FROM review_tags t
		    WHERE t.review_id = r.id AND t.dimension = 'type'
		    ORDER BY CASE t.source WHEN 'human' THEN 0 WHEN 'llm' THEN 1 ELSE 2 END
		    LIMIT 1
		  ), '') AS type_source
		FROM reviews r
		` + clause + `
		ORDER BY r.created_at DESC
		LIMIT ? OFFSET ?;`
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/store/ ./internal/api/`
Expected: PASS — including the pre-existing `TestOverviewStatsAndListReviews`.

- [ ] **Step 6: Commit**

```bash
git add internal/store/dashboard.go internal/store/reviews_count_test.go
git commit -m "feat(store): share the review filter clause and accept CSV theme filters"
```

---

### Task 3: Review count and the `total` response field

**Files:**
- Modify: `internal/store/dashboard.go`, `internal/api/dashboard.go:19-43`
- Test: `internal/store/reviews_count_test.go`, `internal/api/dashboard_test.go`

**Interfaces:**
- Consumes: `reviewFilterClause` from Task 2.
- Produces: `func (s *Store) CountReviews(ctx context.Context, f ReviewFilter) (int, error)`. `GET /api/reviews` response gains a top-level `total` number.

- [ ] **Step 1: Write the failing tests**

Append to `internal/store/reviews_count_test.go`:

```go
func TestCountReviewsAgreesWithListReviews(t *testing.T) {
	st := openTestDB(t)
	seedTaggedReviews(t, st)

	filters := []ReviewFilter{
		{},
		{Store: "google_play"},
		{Store: "app_store"},
		{Type: "bug"},
		{Theme: "payment"},
		{Theme: "payment,search"},
		{Theme: "payment,search", Store: "google_play"},
		{Theme: "payment", Type: "bug", Store: "google_play"},
		{Theme: "nonexistent"},
	}

	ctx := context.Background()
	for _, f := range filters {
		listed, err := st.ListReviews(ctx, ReviewFilter{
			Store: f.Store, Type: f.Type, Theme: f.Theme, Limit: 200,
		})
		if err != nil {
			t.Fatal(err)
		}
		counted, err := st.CountReviews(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		if counted != len(listed) {
			t.Errorf("filter %+v: CountReviews = %d, len(ListReviews) = %d", f, counted, len(listed))
		}
	}
}

func TestCountReviewsIgnoresPaging(t *testing.T) {
	st := openTestDB(t)
	seedTaggedReviews(t, st)

	// The count is of the whole filtered set, not of the requested page.
	got, err := st.CountReviews(context.Background(), ReviewFilter{Limit: 1, Offset: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != 3 {
		t.Errorf("CountReviews = %d, want 3", got)
	}
}
```

Append to `internal/api/dashboard_test.go`:

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/store/ ./internal/api/`
Expected: FAIL — `st.CountReviews undefined`, and `NewRouter` takes 1 argument (that signature arrives in Task 4; for now this API test will not compile — that is expected and resolved in Task 4).

To keep this task independently green, temporarily write the API test with `NewRouter(st)` and update it in Task 4 Step 4. Run: `go test ./internal/store/` and expect only the `CountReviews undefined` failure.

- [ ] **Step 3: Implement CountReviews**

Add to `internal/store/dashboard.go`:

```go
// CountReviews returns how many reviews match a filter, ignoring Limit and Offset.
func (s *Store) CountReviews(ctx context.Context, f ReviewFilter) (int, error) {
	clause, args := reviewFilterClause(f)
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM reviews r "+clause+";", args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: count reviews: %w", err)
	}
	return n, nil
}
```

- [ ] **Step 4: Return total from the handler**

In `internal/api/dashboard.go`, replace the body of `handleReviews` after the limit/offset parsing with:

```go
	filter := store.ReviewFilter{
		Store:  r.URL.Query().Get("store"),
		Type:   r.URL.Query().Get("type"),
		Theme:  r.URL.Query().Get("theme"),
		Limit:  limit,
		Offset: offset,
	}
	reviews, err := h.store.ListReviews(r.Context(), filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	total, err := h.store.CountReviews(r.Context(), filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": reviews, "total": total})
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/store/`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/store/dashboard.go internal/store/reviews_count_test.go internal/api/dashboard.go internal/api/dashboard_test.go
git commit -m "feat(api): return a real total on /api/reviews for offset paging"
```

---

### Task 4: Router Options, config name, and /api/source

**Files:**
- Modify: `internal/config/config.go:37-42`, `config.toml.sample`, `internal/api/router.go:11-27`, `main.go:151`
- Modify (call sites): `internal/api/router_test.go:11`, `tags_test.go:33`, `dashboard_test.go:12,34`, `router_trends_test.go:29`
- Create: `internal/api/source.go`, `internal/api/source_test.go`

**Interfaces:**
- Consumes: nothing from earlier tasks.
- Produces: `api.Options{AppName, GooglePlayPackage, AppStoreSlug, AppStoreID, AppStoreCountry string}`; `api.NewRouter(st *store.Store, opts Options) http.Handler`; `config.ResolveAppName(cfg AppConfig) string`; `GET /api/source`.

- [ ] **Step 1: Write the failing tests**

Create `internal/api/source_test.go`:

```go
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSourceEndpointReflectsOptions(t *testing.T) {
	st := openTestStore(t)
	opts := Options{
		AppName:           "BusLane",
		GooglePlayPackage: "com.buslane.app",
		AppStoreSlug:      "buslane-bus-tickets",
		AppStoreID:        "12345",
		AppStoreCountry:   "in",
	}
	srv := httptest.NewServer(NewRouter(st, opts))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/source")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"app_name":            "BusLane",
		"google_play_package": "com.buslane.app",
		"app_store_slug":      "buslane-bus-tickets",
		"app_store_id":        "12345",
		"app_store_country":   "in",
	}
	for key, wantValue := range want {
		if body[key] != wantValue {
			t.Errorf("%s = %q, want %q", key, body[key], wantValue)
		}
	}
}
```

Create `internal/config/appname_test.go`:

```go
package config

import "testing"

func TestResolveAppName(t *testing.T) {
	tests := []struct {
		name string
		cfg  AppConfig
		want string
	}{
		{
			name: "explicit name wins",
			cfg:  AppConfig{Name: "BusLane", AppStoreSlug: "ignored-slug", GooglePlayPackage: "in.redbus.android"},
			want: "BusLane",
		},
		{
			name: "slug is title-cased with hyphens expanded",
			cfg:  AppConfig{AppStoreSlug: "buslane-bus-tickets", GooglePlayPackage: "in.redbus.android"},
			want: "Buslane Bus Tickets",
		},
		{
			name: "package is the last resort, verbatim",
			cfg:  AppConfig{GooglePlayPackage: "in.redbus.android"},
			want: "in.redbus.android",
		},
		{
			name: "nothing configured yields empty",
			cfg:  AppConfig{},
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveAppName(tc.cfg); got != tc.want {
				t.Errorf("ResolveAppName() = %q, want %q", got, tc.want)
			}
		})
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config/ ./internal/api/`
Expected: FAIL — `AppConfig has no field Name`, `undefined: ResolveAppName`, `undefined: Options`.

- [ ] **Step 3: Add the config field and resolver**

In `internal/config/config.go`, add `Name` as the first field of `AppConfig`:

```go
type AppConfig struct {
	Name              string `toml:"name"` // optional display name; see ResolveAppName
	GooglePlayPackage string `toml:"google_play_package"`
	AppStoreID        string `toml:"app_store_id"`   // numeric Apple app ID
	AppStoreSlug      string `toml:"app_store_slug"` // URL slug from apps.apple.com (required for web fetch)
	AppStoreCountry   string `toml:"app_store_country"`
}

// ResolveAppName picks the dashboard's display name, first non-empty wins:
// the explicit name, then the App Store slug de-hyphenated and title-cased,
// then the Google Play package verbatim.
//
// Deriving from the package's last dotted segment is deliberately avoided:
// "in.redbus.android" would yield "android".
func ResolveAppName(cfg AppConfig) string {
	if cfg.Name != "" {
		return cfg.Name
	}
	if cfg.AppStoreSlug != "" {
		words := strings.Split(cfg.AppStoreSlug, "-")
		for i, w := range words {
			if w == "" {
				continue
			}
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
		return strings.Join(words, " ")
	}
	return cfg.GooglePlayPackage
}
```

Add `"strings"` to the file's imports if not already present.

In `config.toml.sample`, add under `[app]` as the first line of the block:

```toml
# Display name shown in the dashboard. Defaults to the App Store slug,
# then the Google Play package.
# name = ""
```

- [ ] **Step 4: Add Options and the source handler**

In `internal/api/router.go`, replace the `NewRouter` definition with:

```go
// Options carries read-only config the API surfaces to the dashboard.
type Options struct {
	AppName           string
	GooglePlayPackage string
	AppStoreSlug      string
	AppStoreID        string
	AppStoreCountry   string
}

// NewRouter builds the HTTP handler tree.
func NewRouter(st *store.Store, opts Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth)
	if st != nil {
		h := &handlers{store: st, opts: opts}
		mux.HandleFunc("GET /api/metrics/daily", h.handleMetricsDaily)
		mux.HandleFunc("GET /api/trends", h.handleTrends)
		mux.HandleFunc("GET /api/overview", h.handleOverview)
		mux.HandleFunc("GET /api/reviews", h.handleReviews)
		mux.HandleFunc("PUT /api/reviews/{id}/tags", h.handleReviewTags)
		mux.HandleFunc("GET /api/labels", h.handleLabels)
		mux.HandleFunc("GET /api/reports", h.handleReportsList)
		mux.HandleFunc("GET /api/reports/{id}", h.handleReportByID)
		mux.HandleFunc("GET /api/source", h.handleSource)
		mux.Handle("/", newSPAHandler())
	}
	return mux
}

type handlers struct {
	store *store.Store
	opts  Options
}
```

Create `internal/api/source.go`:

```go
package api

import "net/http"

func (h *handlers) handleSource(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"app_name":            h.opts.AppName,
		"google_play_package": h.opts.GooglePlayPackage,
		"app_store_slug":      h.opts.AppStoreSlug,
		"app_store_id":        h.opts.AppStoreID,
		"app_store_country":   h.opts.AppStoreCountry,
	})
}
```

- [ ] **Step 5: Update all six call sites**

- `internal/api/router_test.go:11` → `httptest.NewServer(NewRouter(nil, Options{}))`
- `internal/api/tags_test.go:33` → `httptest.NewServer(NewRouter(st, Options{}))`
- `internal/api/dashboard_test.go:12` and `:34` → `httptest.NewServer(NewRouter(st, Options{}))`
- `internal/api/dashboard_test.go` — the `TestReviewsEndpointReturnsTotal` added in Task 3 → `NewRouter(st, Options{})`
- `internal/api/router_trends_test.go:29` → `httptest.NewServer(NewRouter(st, Options{}))`
- `main.go:151` → replace `handler := api.NewRouter(st)` with:

```go
	handler := api.NewRouter(st, api.Options{
		AppName:           config.ResolveAppName(cfg.App),
		GooglePlayPackage: cfg.App.GooglePlayPackage,
		AppStoreSlug:      cfg.App.AppStoreSlug,
		AppStoreID:        cfg.App.AppStoreID,
		AppStoreCountry:   cfg.App.AppStoreCountry,
	})
```

- [ ] **Step 6: Run tests to verify they pass**

Run: `go build ./... && go test ./...`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/config internal/api main.go config.toml.sample
git commit -m "feat(api): add /api/source backed by router Options and a resolved app name"
```

---

### Task 5: LatestSyncRun and /api/sync-status

**Files:**
- Modify: `internal/store/sync_runs.go`, `internal/api/router.go`, `internal/api/source.go`
- Test: `internal/store/sync_runs_test.go`, `internal/api/source_test.go`

**Interfaces:**
- Consumes: `Options` and `handlers` from Task 4.
- Produces: `store.SyncRunStatus{Source, FinishedAt, Status string}`; `func (s *Store) LatestSyncRun(ctx context.Context) (SyncRunStatus, bool, error)`; `GET /api/sync-status`.

- [ ] **Step 1: Write the failing tests**

Append to `internal/store/sync_runs_test.go`:

```go
func TestLatestSyncRunReturnsNewestFinished(t *testing.T) {
	st := openTestDB(t)
	ctx := context.Background()

	// A finished run, then a newer one, then a still-running one that must be ignored.
	older, err := st.BeginSyncRun(ctx, "google_play")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishSyncRun(ctx, older, ingest.SyncRunResult{Status: "success"}); err != nil {
		t.Fatal(err)
	}
	newer, err := st.BeginSyncRun(ctx, "app_store")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishSyncRun(ctx, newer, ingest.SyncRunResult{Status: "success"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.BeginSyncRun(ctx, "google_play"); err != nil {
		t.Fatal(err)
	}

	got, ok, err := st.LatestSyncRun(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if got.Source != "app_store" {
		t.Errorf("Source = %q, want app_store (the newest finished run)", got.Source)
	}
	if got.FinishedAt == "" {
		t.Error("FinishedAt is empty")
	}
}

func TestLatestSyncRunOnEmptyDatabase(t *testing.T) {
	st := openTestDB(t)

	_, ok, err := st.LatestSyncRun(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("ok = true, want false on a database with no sync runs")
	}
}
```

Append to `internal/api/source_test.go`:

```go
func TestSyncStatusOnEmptyDatabase(t *testing.T) {
	st := openTestStore(t)
	srv := httptest.NewServer(NewRouter(st, Options{}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/sync-status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// No run yet is a normal state, not an error: 200 with an empty sentinel.
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["finished_at"] != "" {
		t.Errorf("finished_at = %q, want empty", body["finished_at"])
	}
}
```

Ensure `internal/store/sync_runs_test.go` imports `context`, `testing`, and `git.redbus.com/platforms/mobile-store-reviews/internal/ingest`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/store/ ./internal/api/`
Expected: FAIL — `st.LatestSyncRun undefined`, and `/api/sync-status` returns 404 (served by the SPA fallback).

- [ ] **Step 3: Implement LatestSyncRun**

Append to `internal/store/sync_runs.go` (add `"database/sql"` and `"errors"` to imports):

```go
// SyncRunStatus is the freshness summary the dashboard shows.
type SyncRunStatus struct {
	Source     string `json:"source"`
	FinishedAt string `json:"finished_at"`
	Status     string `json:"status"`
}

// LatestSyncRun returns the most recently finished sync run.
// ok is false when no run has finished yet.
func (s *Store) LatestSyncRun(ctx context.Context) (SyncRunStatus, bool, error) {
	var out SyncRunStatus
	err := s.db.QueryRowContext(ctx, `
		SELECT source, COALESCE(finished_at, ''), status
		FROM sync_runs
		WHERE finished_at IS NOT NULL
		ORDER BY finished_at DESC
		LIMIT 1;
	`).Scan(&out.Source, &out.FinishedAt, &out.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return out, false, nil
		}
		return out, false, fmt.Errorf("store: latest sync run: %w", err)
	}
	return out, true, nil
}
```

- [ ] **Step 4: Add the handler and route**

Append to `internal/api/source.go`:

```go
func (h *handlers) handleSyncStatus(w http.ResponseWriter, r *http.Request) {
	status, ok, err := h.store.LatestSyncRun(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		// Never having synced is a normal state, not a 404.
		writeJSON(w, http.StatusOK, map[string]string{"source": "", "finished_at": "", "status": ""})
		return
	}
	writeJSON(w, http.StatusOK, status)
}
```

In `internal/api/router.go`, add below the `/api/source` route:

```go
		mux.HandleFunc("GET /api/sync-status", h.handleSyncStatus)
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/store/sync_runs.go internal/store/sync_runs_test.go internal/api
git commit -m "feat(api): add /api/sync-status for the dashboard freshness indicator"
```

---

# Phase B — Frontend foundation

### Task 6: Vite scaffold, embed wiring, and removal of the vanilla dashboard

**Files:**
- Create: `web/package.json`, `web/tsconfig.json`, `web/tsconfig.node.json`, `web/vite.config.ts`, `web/index.html`, `web/src/main.tsx`, `web/src/App.tsx`, `internal/api/static/.gitkeep`, `Makefile`
- Modify: `.gitignore`, `internal/api/dashboard_test.go:32-45`
- Delete: `internal/api/static/index.html`, `internal/api/static/style.css`, `internal/api/static/app.js`

**Interfaces:**
- Consumes: nothing.
- Produces: a buildable `web/` app whose output lands in `internal/api/static/`; `make web`, `make build`, `make test`.

- [ ] **Step 1: Replace the SPA test with one that survives an unbuilt tree**

The existing `TestSPAIndexServed` asserts `GET /` returns 200, which only holds when a build exists. Replace it in `internal/api/dashboard_test.go` with a test of the actual fallback invariant:

```go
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
```

- [ ] **Step 2: Run it to verify it passes against the current tree**

Run: `go test ./internal/api/ -run TestSPAFallbackRewritesDeepLinks -v`
Expected: PASS (both paths currently return 200, and `/missing.js` returns 404).

- [ ] **Step 3: Remove the vanilla dashboard and add the keepfile**

```bash
git rm internal/api/static/index.html internal/api/static/style.css internal/api/static/app.js
touch internal/api/static/.gitkeep
git add -f internal/api/static/.gitkeep
```

Add to `.gitignore`:

```
# Built dashboard assets (run `make web`); .gitkeep keeps go:embed valid
/internal/api/static/*
!/internal/api/static/.gitkeep
```

- [ ] **Step 4: Verify the package still compiles with an effectively empty static dir**

Run: `go build ./... && go test ./internal/api/ -run TestSPAFallbackRewritesDeepLinks -v`
Expected: PASS. Both paths now return 404 and still agree. This is the clean-checkout invariant from the spec.

- [ ] **Step 5: Scaffold the Vite app**

`web/package.json`:

```json
{
  "name": "pulse-dashboard",
  "private": true,
  "version": "0.1.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "preview": "vite preview",
    "test": "vitest run"
  },
  "dependencies": {
    "@tanstack/react-query": "^5.59.0",
    "react": "^18.3.1",
    "react-dom": "^18.3.1",
    "react-router-dom": "^6.26.2"
  },
  "devDependencies": {
    "@types/react": "^18.3.11",
    "@types/react-dom": "^18.3.0",
    "@vitejs/plugin-react": "^4.3.2",
    "typescript": "^5.6.2",
    "vite": "^5.4.8",
    "vitest": "^2.1.2"
  }
}
```

`web/vite.config.ts`:

```ts
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  base: '/',
  build: {
    outDir: '../internal/api/static',
    // Deliberately false: `make web` removes generated artefacts itself so
    // that internal/api/static/.gitkeep always survives. That keepfile is what
    // keeps //go:embed static/* compiling on a fresh clone.
    emptyOutDir: false,
  },
  server: {
    proxy: {
      '/api': { target: 'http://127.0.0.1:9000', changeOrigin: true },
    },
  },
});
```

`web/tsconfig.json`:

```json
{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "lib": ["ES2020", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noFallthroughCasesInSwitch": true
  },
  "include": ["src"],
  "references": [{ "path": "./tsconfig.node.json" }]
}
```

`web/tsconfig.node.json`:

```json
{
  "compilerOptions": {
    "composite": true,
    "skipLibCheck": true,
    "module": "ESNext",
    "moduleResolution": "bundler",
    "allowSyntheticDefaultImports": true,
    "strict": true,
    "noEmit": true
  },
  "include": ["vite.config.ts"]
}
```

`web/index.html`:

```html
<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>Pulse</title>
    <link rel="preconnect" href="https://fonts.googleapis.com" />
    <link
      href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&display=swap"
      rel="stylesheet"
    />
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```

`web/src/App.tsx` — a placeholder replaced in Task 10:

```tsx
export default function App() {
  return <div>Pulse</div>;
}
```

`web/src/main.tsx`:

```tsx
import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './App';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
```

- [ ] **Step 6: Add the Makefile**

```makefile
.PHONY: web build test clean

# Remove only generated artefacts so internal/api/static/.gitkeep survives.
web:
	rm -rf internal/api/static/assets internal/api/static/index.html
	cd web && npm install && npm run build

build: web
	go build ./...

test:
	go test ./...
	cd web && npm run test

clean:
	rm -rf internal/api/static/assets internal/api/static/index.html web/node_modules
```

- [ ] **Step 7: Build and verify the output lands correctly**

```bash
make web
ls internal/api/static/
git status --short
```

Expected: `internal/api/static/` contains `.gitkeep`, `index.html`, and `assets/`. `git status --short` shows **no** untracked or modified files under `internal/api/static/`.

- [ ] **Step 8: Verify the Go build embeds the assets**

Run: `go build ./... && go test ./internal/api/ -run TestSPAFallbackRewritesDeepLinks -v`
Expected: PASS, with `/` and `/trends` now both returning 200.

- [ ] **Step 9: Commit**

```bash
git add -A
git commit -m "build: scaffold the React/Vite dashboard and embed its output

Replaces the server-rendered vanilla dashboard with a Vite build that
writes into internal/api/static/. Build output is gitignored; a tracked
.gitkeep keeps //go:embed static/* valid on a clean checkout.

Replaces TestSPAIndexServed, which asserted a build artefact existed,
with a test of the fallback invariant itself."
```

---

### Task 7: Design tokens, API client, and wire types

**Files:**
- Create: `web/src/theme/tokens.css`, `web/src/api/client.ts`, `web/src/api/types.ts`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `request<T>(path: string, init?: RequestInit): Promise<T>` and `class ApiError extends Error { status: number }` from `api/client.ts`.
  - From `api/types.ts`: `Review`, `ReviewsResponse`, `Overview`, `DailyMetric`, `MetricsResponse`, `Trend`, `TrendsResponse`, `ReportSummary`, `ReportsResponse`, `ReportDetail`, `Labels`, `Source`, `SyncStatus`, `StoreName`, `ReviewType`, `TypeSource`, `Severity`, `TrendStatus`.

- [ ] **Step 1: Write the tokens file**

`web/src/theme/tokens.css` — values copied verbatim from the spec:

```css
:root {
  --surface-base: #FAFAF8;
  --surface-card: #FFFFFF;
  --border: #E7E7E4;
  --hover-fill: #F3F3EF;
  --subtle-fill: #F0F0EC;
  --subtle-fill-2: #F7F7F3;

  --text-primary: #1C1C1A;
  --text-secondary: #5A5A54;
  --text-tertiary: #7A7A72;
  --text-muted: #8A8A83;
  --text-faint: #A8A89F;

  --accent: #0F766E;
  --accent-tint-06: rgba(15, 118, 110, 0.06);
  --accent-tint-08: rgba(15, 118, 110, 0.08);
  --accent-tint-10: rgba(15, 118, 110, 0.10);

  --sev-low-fg: #6B6B65;
  --sev-low-bg: #F0F0EC;
  --sev-med-fg: #B45309;
  --sev-med-bg: rgba(245, 158, 11, 0.13);
  --sev-high-fg: #BE123C;
  --sev-high-bg: rgba(225, 29, 72, 0.09);

  --sent-neg-fg: #BE123C;
  --sent-neg-bg: rgba(225, 29, 72, 0.09);
  --sent-neu-fg: #6B6B65;
  --sent-neu-bg: #F0F0EC;
  --sent-pos-fg: #15803D;
  --sent-pos-bg: rgba(22, 163, 74, 0.10);

  --star: #F59E0B;
  --star-empty: #D8D5CE;
  --gp-fg: #4B7A4E;
  --gp-bg: #EEF2ED;
  --as-fg: #46587A;
  --as-bg: #EEF1F5;

  --ok: #16A34A;

  --radius-card: 12px;
  --radius-panel: 10px;
  --radius-chip: 6px;
  --shadow-popover: 0 4px 16px rgba(0, 0, 0, 0.06);
  --shadow-card: 0 4px 16px rgba(0, 0, 0, 0.04);
}

* {
  box-sizing: border-box;
  font-variant-numeric: tabular-nums;
}

body {
  margin: 0;
  background: var(--surface-base);
  color: var(--text-primary);
  font-family: 'Inter', system-ui, sans-serif;
}

::-webkit-scrollbar { width: 8px; height: 8px; }
::-webkit-scrollbar-thumb { background: #DEDEDA; border-radius: 4px; }

@keyframes pulseShimmer {
  0% { opacity: 0.45; }
  50% { opacity: 1; }
  100% { opacity: 0.45; }
}
```

- [ ] **Step 2: Write the wire types**

`web/src/api/types.ts`:

```ts
export type StoreName = 'google_play' | 'app_store';
export type ReviewType = 'bug' | 'feature' | 'issue' | 'other';
// '' means the review carries no type tag at all.
export type TypeSource = 'human' | 'llm' | 'rule' | '';
export type Severity = 'low' | 'medium' | 'high';
export type TrendStatus = 'active' | 'resolved';

export interface Review {
  id: number;
  store: StoreName;
  rating: 1 | 2 | 3 | 4 | 5;
  title: string;
  body: string;
  created_at: string;
  app_version: string;
  country: string;
  type: ReviewType;
  type_source: TypeSource;
  themes: string[];
}

export interface ReviewsResponse {
  reviews: Review[];
  total: number;
}

export interface Overview {
  total_reviews: number;
  avg_rating: number;
  active_spikes: number;
  reviews_last_7d: number;
}

export interface DailyMetric {
  day: string;
  dimension: string;
  label: string;
  review_count: number;
  avg_rating: number;
}

export interface MetricsResponse {
  metrics: DailyMetric[];
}

export interface Trend {
  id: number;
  dimension: 'type' | 'theme';
  label: string;
  window_days: number;
  baseline_days: number;
  baseline_value: number;
  current_value: number;
  pct_change: number;
  z_score: number;
  severity: Severity;
  status: TrendStatus;
  first_detected_at: string;
  last_seen_at: string;
  resolved_at?: string;
}

export interface TrendsResponse {
  trends: Trend[];
}

export interface ReportSummary {
  id: number;
  period_start: string;
  period_end: string;
  title: string;
  created_at: string;
}

export interface ReportsResponse {
  reports: ReportSummary[];
}

export interface ReportDetail extends ReportSummary {
  html_body: string;
  csv_body: string;
}

export interface Labels {
  types: string[];
  themes: string[];
}

export interface Source {
  app_name: string;
  google_play_package: string;
  app_store_slug: string;
  app_store_id: string;
  app_store_country: string;
}

export interface SyncStatus {
  source: string;
  finished_at: string;
  status: string;
}
```

- [ ] **Step 3: Write the fetch wrapper**

`web/src/api/client.ts`:

```ts
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

/**
 * The single seam every API call passes through. A future auth header or
 * interceptor belongs here and nowhere else.
 */
export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  });

  if (!response.ok) {
    // Handlers report failures as {"error": "..."}; fall back to the status text.
    let message = response.statusText;
    try {
      const body = (await response.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      // Non-JSON error body; the status text is the best we have.
    }
    throw new ApiError(response.status, message);
  }

  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

/** Fetches a raw text body, used for the rendered report HTML. */
export async function requestText(path: string): Promise<string> {
  const response = await fetch(path);
  if (!response.ok) throw new ApiError(response.status, response.statusText);
  return response.text();
}
```

- [ ] **Step 4: Verify it typechecks**

```bash
cd web && npm install && npx tsc -b --noEmit
```

Expected: no errors.

- [ ] **Step 5: Commit**

```bash
git add web/
git commit -m "feat(web): add design tokens, wire types, and the API fetch wrapper"
```

---

### Task 8: Formatting helpers

**Files:**
- Create: `web/src/lib/format.ts`, `web/src/lib/format.test.ts`

**Interfaces:**
- Consumes: types from Task 7.
- Produces: `themeLabel`, `capitalize`, `stars`, `relTime`, `dayGroup`, `sentiment`, `typeChipColors`, `severityColors`, `storeBadge`, `provenanceLabel`, `provenanceColor`, `formatPct`.

- [ ] **Step 1: Write the failing tests**

`web/src/lib/format.test.ts`:

```ts
import { describe, expect, it } from 'vitest';
import {
  dayGroup,
  provenanceLabel,
  relTime,
  sentiment,
  stars,
  themeLabel,
  formatPct,
} from './format';

const NOW = new Date('2026-08-16T15:00:00Z');

describe('themeLabel', () => {
  it('expands underscores and title-cases each word', () => {
    expect(themeLabel('refund_cancellation')).toBe('Refund Cancellation');
    expect(themeLabel('ui_ux')).toBe('Ui Ux');
    expect(themeLabel('payment')).toBe('Payment');
  });
});

describe('stars', () => {
  it('renders filled and empty glyphs to a total of five', () => {
    expect(stars(5)).toBe('★★★★★');
    expect(stars(3)).toBe('★★★☆☆');
    expect(stars(1)).toBe('★☆☆☆☆');
  });
});

describe('relTime', () => {
  it('labels the last hour as Just now', () => {
    expect(relTime('2026-08-16T14:40:00Z', NOW)).toBe('Just now');
  });

  it('uses hours below a day', () => {
    expect(relTime('2026-08-16T11:00:00Z', NOW)).toBe('4h ago');
  });

  it('uses days at and beyond 24 hours', () => {
    expect(relTime('2026-08-15T15:00:00Z', NOW)).toBe('1d ago');
    expect(relTime('2026-08-09T15:00:00Z', NOW)).toBe('7d ago');
  });
});

describe('dayGroup', () => {
  it('buckets by calendar day, not elapsed hours', () => {
    expect(dayGroup('2026-08-16T01:00:00Z', NOW)).toBe('today');
    expect(dayGroup('2026-08-15T23:00:00Z', NOW)).toBe('yesterday');
    expect(dayGroup('2026-08-01T12:00:00Z', NOW)).toBe('older');
  });
});

describe('sentiment', () => {
  it('derives from rating at the documented thresholds', () => {
    expect(sentiment(1).label).toBe('Negative');
    expect(sentiment(2).label).toBe('Negative');
    expect(sentiment(3).label).toBe('Neutral');
    expect(sentiment(4).label).toBe('Positive');
    expect(sentiment(5).label).toBe('Positive');
  });
});

describe('provenanceLabel', () => {
  it('renders the wire value llm as AI', () => {
    expect(provenanceLabel('llm')).toBe('AI');
    expect(provenanceLabel('human')).toBe('a human');
    expect(provenanceLabel('rule')).toBe('a rule');
    expect(provenanceLabel('')).toBe('nothing yet');
  });
});

describe('formatPct', () => {
  it('always carries an explicit sign', () => {
    expect(formatPct(85)).toBe('+85%');
    expect(formatPct(-64)).toBe('−64%');
    expect(formatPct(0)).toBe('+0%');
  });

  it('rounds to whole percentages', () => {
    expect(formatPct(84.6)).toBe('+85%');
  });
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && npm run test`
Expected: FAIL — cannot resolve `./format`.

- [ ] **Step 3: Implement the helpers**

`web/src/lib/format.ts`:

```ts
import type { Severity, StoreName, TypeSource } from '../api/types';

export function capitalize(word: string): string {
  return word.length === 0 ? word : word[0].toUpperCase() + word.slice(1);
}

export function themeLabel(theme: string): string {
  return theme.split('_').map(capitalize).join(' ');
}

export function stars(rating: number): string {
  const filled = Math.max(0, Math.min(5, Math.round(rating)));
  return '★'.repeat(filled) + '☆'.repeat(5 - filled);
}

export function relTime(iso: string, now: Date = new Date()): string {
  const hours = Math.round((now.getTime() - new Date(iso).getTime()) / 3_600_000);
  if (hours < 1) return 'Just now';
  if (hours < 24) return `${hours}h ago`;
  return `${Math.round(hours / 24)}d ago`;
}

export type DayGroup = 'today' | 'yesterday' | 'older';

export function dayGroup(iso: string, now: Date = new Date()): DayGroup {
  const startOfDay = (d: Date) => Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate());
  const days = Math.round((startOfDay(now) - startOfDay(new Date(iso))) / 86_400_000);
  if (days <= 0) return 'today';
  if (days === 1) return 'yesterday';
  return 'older';
}

export interface Swatch {
  label: string;
  fg: string;
  bg: string;
}

export function sentiment(rating: number): Swatch {
  if (rating <= 2) return { label: 'Negative', fg: 'var(--sent-neg-fg)', bg: 'var(--sent-neg-bg)' };
  if (rating === 3) return { label: 'Neutral', fg: 'var(--sent-neu-fg)', bg: 'var(--sent-neu-bg)' };
  return { label: 'Positive', fg: 'var(--sent-pos-fg)', bg: 'var(--sent-pos-bg)' };
}

const TYPE_COLORS: Record<string, { fg: string; bg: string }> = {
  bug: { fg: 'var(--sev-high-fg)', bg: 'var(--sev-high-bg)' },
  feature: { fg: 'var(--accent)', bg: 'rgba(15, 118, 110, 0.09)' },
  issue: { fg: 'var(--sev-med-fg)', bg: 'var(--sev-med-bg)' },
  other: { fg: 'var(--sev-low-fg)', bg: 'var(--sev-low-bg)' },
};

export function typeChipColors(type: string) {
  return TYPE_COLORS[type] ?? TYPE_COLORS.other;
}

const SEVERITY_COLORS: Record<Severity, { fg: string; bg: string }> = {
  low: { fg: 'var(--sev-low-fg)', bg: 'var(--sev-low-bg)' },
  medium: { fg: 'var(--sev-med-fg)', bg: 'var(--sev-med-bg)' },
  high: { fg: 'var(--sev-high-fg)', bg: 'var(--sev-high-bg)' },
};

export function severityColors(severity: Severity) {
  return SEVERITY_COLORS[severity] ?? SEVERITY_COLORS.low;
}

/** Severity colour as a literal hex, for inline sparkline bar fills. */
export function severityBarColor(severity: Severity): string {
  if (severity === 'high') return '#BE123C';
  if (severity === 'medium') return '#B45309';
  return '#6B6B65';
}

export function storeBadge(store: StoreName): { initials: string; fg: string; bg: string } {
  if (store === 'google_play') {
    return { initials: 'GP', fg: 'var(--gp-fg)', bg: 'var(--gp-bg)' };
  }
  return { initials: 'AS', fg: 'var(--as-fg)', bg: 'var(--as-bg)' };
}

export function storeLabel(store: StoreName): string {
  return store === 'google_play' ? 'Google Play' : 'App Store';
}

/** Renders the wire value `llm` as "AI"; the wire value itself is never rewritten. */
export function provenanceLabel(source: TypeSource): string {
  switch (source) {
    case 'human':
      return 'a human';
    case 'llm':
      return 'AI';
    case 'rule':
      return 'a rule';
    default:
      return 'nothing yet';
  }
}

export function provenanceColor(source: TypeSource): string {
  switch (source) {
    case 'human':
      return 'var(--accent)';
    case 'llm':
      return '#9A9A92';
    default:
      return '#C7C7C0';
  }
}

export function formatPct(pct: number): string {
  const rounded = Math.round(pct);
  // U+2212 MINUS SIGN, matching the design's typography.
  return rounded < 0 ? `−${Math.abs(rounded)}%` : `+${rounded}%`;
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm run test`
Expected: PASS — all format tests green.

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/
git commit -m "feat(web): add formatting helpers with unit tests"
```

---

### Task 9: Metric transforms

**Files:**
- Create: `web/src/lib/transforms.ts`, `web/src/lib/transforms.test.ts`

**Interfaces:**
- Consumes: `DailyMetric` from Task 7.
- Produces: `volumeSeries`, `ratingSeries`, `labelTotals`, `storeSplit`, `trendSparkline`, and the `SeriesPoint`/`LabelTotal`/`StoreSplit` types.

- [ ] **Step 1: Write the failing tests**

`web/src/lib/transforms.test.ts`:

```ts
import { describe, expect, it } from 'vitest';
import type { DailyMetric } from '../api/types';
import {
  labelTotals,
  ratingSeries,
  storeSplit,
  trendSparkline,
  volumeSeries,
} from './transforms';

function metric(partial: Partial<DailyMetric>): DailyMetric {
  return {
    day: '2026-08-01',
    dimension: 'total',
    label: '',
    review_count: 0,
    avg_rating: 0,
    ...partial,
  };
}

describe('volumeSeries', () => {
  it('sorts ascending by day regardless of arrival order', () => {
    const rows = [
      metric({ day: '2026-08-03', review_count: 3 }),
      metric({ day: '2026-08-01', review_count: 1 }),
      metric({ day: '2026-08-02', review_count: 2 }),
    ];
    expect(volumeSeries(rows).map((p) => p.value)).toEqual([1, 2, 3]);
  });

  it('keeps only the last 14 days', () => {
    const rows = Array.from({ length: 30 }, (_, i) =>
      metric({ day: `2026-08-${String(i + 1).padStart(2, '0')}`, review_count: i }),
    );
    const series = volumeSeries(rows);
    expect(series).toHaveLength(14);
    expect(series[13].value).toBe(29);
  });

  it('ignores rows from other dimensions', () => {
    const rows = [
      metric({ day: '2026-08-01', review_count: 5 }),
      metric({ day: '2026-08-01', dimension: 'theme', label: 'payment', review_count: 99 }),
    ];
    expect(volumeSeries(rows).map((p) => p.value)).toEqual([5]);
  });

  it('returns an empty series for empty input', () => {
    expect(volumeSeries([])).toEqual([]);
  });
});

describe('ratingSeries', () => {
  it('reads avg_rating from the same total rows', () => {
    const rows = [
      metric({ day: '2026-08-02', avg_rating: 4.1 }),
      metric({ day: '2026-08-01', avg_rating: 4.3 }),
    ];
    expect(ratingSeries(rows).map((p) => p.value)).toEqual([4.3, 4.1]);
  });
});

describe('labelTotals', () => {
  it('sums per label across days and sorts descending', () => {
    const rows = [
      metric({ dimension: 'theme', label: 'payment', day: '2026-08-01', review_count: 5 }),
      metric({ dimension: 'theme', label: 'payment', day: '2026-08-02', review_count: 7 }),
      metric({ dimension: 'theme', label: 'search', day: '2026-08-01', review_count: 4 }),
    ];
    expect(labelTotals(rows, 'theme')).toEqual([
      { label: 'payment', count: 12 },
      { label: 'search', count: 4 },
    ]);
  });
});

describe('storeSplit', () => {
  it('converts counts to whole percentages', () => {
    const rows = [
      metric({ dimension: 'store', label: 'google_play', review_count: 58 }),
      metric({ dimension: 'store', label: 'app_store', review_count: 42 }),
    ];
    expect(storeSplit(rows)).toEqual({ google_play: 58, app_store: 42 });
  });

  it('reports zeros rather than dividing by zero', () => {
    expect(storeSplit([])).toEqual({ google_play: 0, app_store: 0 });
  });
});

describe('trendSparkline', () => {
  it('takes the last window_days counts for the matching label', () => {
    const rows = [
      metric({ dimension: 'theme', label: 'payment', day: '2026-08-01', review_count: 1 }),
      metric({ dimension: 'theme', label: 'payment', day: '2026-08-02', review_count: 2 }),
      metric({ dimension: 'theme', label: 'payment', day: '2026-08-03', review_count: 3 }),
      metric({ dimension: 'theme', label: 'search', day: '2026-08-03', review_count: 99 }),
    ];
    expect(trendSparkline(rows, 'payment', 2)).toEqual([2, 3]);
  });

  it('returns an empty array when the label has no rows', () => {
    expect(trendSparkline([], 'payment', 14)).toEqual([]);
  });
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && npm run test`
Expected: FAIL — cannot resolve `./transforms`.

- [ ] **Step 3: Implement the transforms**

`web/src/lib/transforms.ts`:

```ts
import type { DailyMetric } from '../api/types';

export interface SeriesPoint {
  day: string;
  value: number;
}

export interface LabelTotal {
  label: string;
  count: number;
}

export interface StoreSplit {
  google_play: number;
  app_store: number;
}

const CHART_DAYS = 14;

/**
 * ListMetricsDailyFiltered orders day DESC when a limit is supplied, so every
 * transform sorts by day itself rather than trusting arrival order.
 */
function totalRowsAscending(metrics: DailyMetric[]): DailyMetric[] {
  return metrics
    .filter((m) => m.dimension === 'total' && m.label === '')
    .slice()
    .sort((a, b) => a.day.localeCompare(b.day));
}

export function volumeSeries(metrics: DailyMetric[]): SeriesPoint[] {
  return totalRowsAscending(metrics)
    .slice(-CHART_DAYS)
    .map((m) => ({ day: m.day, value: m.review_count }));
}

export function ratingSeries(metrics: DailyMetric[]): SeriesPoint[] {
  return totalRowsAscending(metrics)
    .slice(-CHART_DAYS)
    .map((m) => ({ day: m.day, value: m.avg_rating }));
}

export function labelTotals(metrics: DailyMetric[], dimension: string): LabelTotal[] {
  const sums = new Map<string, number>();
  for (const m of metrics) {
    if (m.dimension !== dimension) continue;
    sums.set(m.label, (sums.get(m.label) ?? 0) + m.review_count);
  }
  return [...sums.entries()]
    .map(([label, count]) => ({ label, count }))
    .sort((a, b) => b.count - a.count);
}

export function storeSplit(metrics: DailyMetric[]): StoreSplit {
  const totals = labelTotals(metrics, 'store');
  const googlePlay = totals.find((t) => t.label === 'google_play')?.count ?? 0;
  const appStore = totals.find((t) => t.label === 'app_store')?.count ?? 0;
  const sum = googlePlay + appStore;
  if (sum === 0) return { google_play: 0, app_store: 0 };
  return {
    google_play: Math.round((googlePlay / sum) * 100),
    app_store: Math.round((appStore / sum) * 100),
  };
}

/** Derives a trend's sparkline: the last windowDays counts for its label. */
export function trendSparkline(
  metrics: DailyMetric[],
  label: string,
  windowDays: number,
): number[] {
  return metrics
    .filter((m) => m.label === label)
    .slice()
    .sort((a, b) => a.day.localeCompare(b.day))
    .slice(-windowDays)
    .map((m) => m.review_count);
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm run test`
Expected: PASS — all format and transform tests green.

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/
git commit -m "feat(web): add metrics pivot transforms with unit tests"
```

---

### Task 10: Query hooks, app shell, and navigation

**Files:**
- Create: `web/src/api/hooks.ts`, `web/src/components/NavRail.tsx`, `web/src/components/NavRail.module.css`, `web/src/components/TopBar.tsx`, `web/src/components/TopBar.module.css`
- Modify: `web/src/App.tsx`, `web/src/main.tsx`

**Interfaces:**
- Consumes: `request`/`requestText` (Task 7), types (Task 7), `relTime` (Task 8).
- Produces: hooks `useOverview`, `useReviews`, `useLabels`, `useTrends`, `useMetrics`, `useReports`, `useReport`, `useSource`, `useSyncStatus`, `useCorrectTags`; components `<NavRail/>`, `<TopBar title subtitle/>`.

- [ ] **Step 1: Write the hooks**

`web/src/api/hooks.ts`:

```ts
import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseQueryResult,
} from '@tanstack/react-query';
import { request } from './client';
import type {
  Labels,
  MetricsResponse,
  Overview,
  ReportDetail,
  ReportsResponse,
  ReviewsResponse,
  Source,
  SyncStatus,
  TrendStatus,
  TrendsResponse,
} from './types';

const POLL_MS = 45_000;

export interface ReviewQuery {
  store: string;
  type: string;
  themes: string[];
  limit: number;
  offset: number;
}

function reviewSearchParams(q: ReviewQuery): string {
  const params = new URLSearchParams();
  if (q.store) params.set('store', q.store);
  if (q.type) params.set('type', q.type);
  // The backend accepts a comma-separated theme list with OR semantics.
  if (q.themes.length > 0) params.set('theme', q.themes.join(','));
  params.set('limit', String(q.limit));
  params.set('offset', String(q.offset));
  return params.toString();
}

export function useOverview(): UseQueryResult<Overview> {
  return useQuery({
    queryKey: ['overview'],
    queryFn: () => request<Overview>('/api/overview'),
    refetchInterval: POLL_MS,
  });
}

export function useReviews(q: ReviewQuery): UseQueryResult<ReviewsResponse> {
  return useQuery({
    queryKey: ['reviews', q],
    queryFn: () => request<ReviewsResponse>(`/api/reviews?${reviewSearchParams(q)}`),
  });
}

export function useLabels(): UseQueryResult<Labels> {
  return useQuery({
    queryKey: ['labels'],
    queryFn: () => request<Labels>('/api/labels'),
    staleTime: Infinity,
  });
}

export function useTrends(status: TrendStatus): UseQueryResult<TrendsResponse> {
  return useQuery({
    queryKey: ['trends', status],
    queryFn: () => request<TrendsResponse>(`/api/trends?status=${status}`),
    // Only the active set is polled; resolved trends do not change on their own.
    refetchInterval: status === 'active' ? POLL_MS : false,
  });
}

export function useMetrics(dimension: string): UseQueryResult<MetricsResponse> {
  return useQuery({
    queryKey: ['metrics', dimension],
    queryFn: () => request<MetricsResponse>(`/api/metrics/daily?dimension=${dimension}`),
  });
}

export function useReports(): UseQueryResult<ReportsResponse> {
  return useQuery({
    queryKey: ['reports'],
    queryFn: () => request<ReportsResponse>('/api/reports'),
  });
}

export function useReport(id: number | null): UseQueryResult<ReportDetail> {
  return useQuery({
    queryKey: ['report', id],
    queryFn: () => request<ReportDetail>(`/api/reports/${id}`),
    enabled: id !== null,
  });
}

export function useSource(): UseQueryResult<Source> {
  return useQuery({
    queryKey: ['source'],
    queryFn: () => request<Source>('/api/source'),
    staleTime: Infinity,
  });
}

export function useSyncStatus(): UseQueryResult<SyncStatus> {
  return useQuery({
    queryKey: ['sync-status'],
    queryFn: () => request<SyncStatus>('/api/sync-status'),
    refetchInterval: POLL_MS,
  });
}

export interface CorrectTagsInput {
  id: number;
  type: string;
  themes: string[];
}

/**
 * Writes human ground truth. Optimistically marks the review as human-tagged
 * and rolls the cache back if the request fails.
 */
export function useCorrectTags() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, type, themes }: CorrectTagsInput) =>
      request<{ status: string }>(`/api/reviews/${id}/tags`, {
        method: 'PUT',
        body: JSON.stringify({ type, themes }),
      }),

    onMutate: async ({ id, type, themes }) => {
      await queryClient.cancelQueries({ queryKey: ['reviews'] });
      const snapshot = queryClient.getQueriesData<ReviewsResponse>({ queryKey: ['reviews'] });

      queryClient.setQueriesData<ReviewsResponse>({ queryKey: ['reviews'] }, (old) =>
        old === undefined
          ? old
          : {
              ...old,
              reviews: old.reviews.map((r) =>
                r.id === id
                  ? { ...r, type: type as typeof r.type, themes, type_source: 'human' as const }
                  : r,
              ),
            },
      );

      return { snapshot };
    },

    onError: (_error, _input, context) => {
      for (const [key, data] of context?.snapshot ?? []) {
        queryClient.setQueryData(key, data);
      }
    },

    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ['reviews'] });
    },
  });
}
```

- [ ] **Step 2: Write the nav rail**

`web/src/components/NavRail.module.css`:

```css
.rail {
  flex-shrink: 0;
  background: var(--surface-card);
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  align-items: stretch;
  padding: 16px 12px;
  gap: 6px;
  overflow: hidden;
  width: 64px;
  transition: width 0.16s ease;
}

.railExpanded { width: 188px; }

.logoRow {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 18px;
  padding: 0 1px;
}

.logoMark {
  width: 32px;
  height: 32px;
  flex-shrink: 0;
  border-radius: 8px;
  background: var(--accent);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 14px;
}

.item {
  height: 40px;
  min-height: 40px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  width: 100%;
  overflow: hidden;
  white-space: nowrap;
  color: #9A9A92;
  background: transparent;
  border: none;
  padding: 0;
  justify-content: center;
  font-family: inherit;
  text-decoration: none;
}

.itemExpanded { padding: 0 13px; justify-content: flex-start; }
.item:hover { background: var(--hover-fill); }
.itemActive { color: var(--accent); background: var(--accent-tint-10); }

.label { font-size: 13px; font-weight: 600; }
.labelHidden { display: none; }

.settings { margin-top: auto; }

.toggle {
  height: 32px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  color: var(--text-faint);
  width: 100%;
  background: none;
  border: none;
}

.toggle:hover { background: var(--hover-fill); }
.toggleExpanded { justify-content: flex-end; padding: 0 13px; }
.chevron { transition: transform 0.16s ease; }
.chevronExpanded { transform: rotate(180deg); }
```

`web/src/components/NavRail.tsx`:

```tsx
import { useState, type ReactNode } from 'react';
import { NavLink } from 'react-router-dom';
import styles from './NavRail.module.css';

const ICONS: Record<string, ReactNode> = {
  overview: (
    <>
      <rect x="2" y="2" width="7" height="7" rx="1.5" />
      <rect x="11" y="2" width="7" height="7" rx="1.5" />
      <rect x="2" y="11" width="7" height="7" rx="1.5" />
      <rect x="11" y="11" width="7" height="7" rx="1.5" />
    </>
  ),
  inbox: (
    <>
      <rect x="2" y="4" width="16" height="12" rx="2" />
      <path d="M2 10h4l2 3h4l2-3h4" />
    </>
  ),
  trends: <polyline points="2,16 7,10 11,13 18,4" />,
  reports: (
    <>
      <rect x="3" y="2" width="14" height="16" rx="1.5" />
      <line x1="6" y1="7" x2="14" y2="7" />
      <line x1="6" y1="10" x2="14" y2="10" />
      <line x1="6" y1="13" x2="11" y2="13" />
    </>
  ),
  sources: (
    <>
      <circle cx="10" cy="10" r="7" />
      <circle cx="10" cy="10" r="2" fill="currentColor" />
    </>
  ),
  settings: (
    <>
      <rect x="3" y="3" width="14" height="14" rx="3" />
      <circle cx="10" cy="10" r="2.4" fill="currentColor" />
    </>
  ),
};

const NAV_ITEMS = [
  { to: '/overview', key: 'overview', label: 'Overview', filled: true },
  { to: '/inbox', key: 'inbox', label: 'Inbox', filled: false },
  { to: '/trends', key: 'trends', label: 'Trends', filled: false },
  { to: '/reports', key: 'reports', label: 'Reports', filled: false },
  { to: '/sources', key: 'sources', label: 'Sources', filled: false },
];

function Icon({ name, filled }: { name: string; filled: boolean }) {
  return (
    <svg
      width="19"
      height="19"
      viewBox="0 0 20 20"
      fill={filled ? 'currentColor' : 'none'}
      stroke={filled ? undefined : 'currentColor'}
      strokeWidth={filled ? undefined : 1.6}
      style={{ flexShrink: 0 }}
      aria-hidden="true"
    >
      {ICONS[name]}
    </svg>
  );
}

export default function NavRail() {
  const [expanded, setExpanded] = useState(false);
  const labelClass = expanded ? styles.label : `${styles.label} ${styles.labelHidden}`;

  return (
    <nav className={expanded ? `${styles.rail} ${styles.railExpanded}` : styles.rail}>
      <div className={styles.logoRow}>
        <span className={styles.logoMark}>P</span>
        <span className={labelClass} style={{ fontWeight: 700 }}>
          Pulse
        </span>
      </div>

      {NAV_ITEMS.map((item) => (
        <NavLink
          key={item.key}
          to={item.to}
          title={item.label}
          className={({ isActive }) =>
            [styles.item, expanded ? styles.itemExpanded : '', isActive ? styles.itemActive : '']
              .filter(Boolean)
              .join(' ')
          }
        >
          <Icon name={item.key} filled={item.filled} />
          <span className={labelClass}>{item.label}</span>
        </NavLink>
      ))}

      {/* Settings is a static icon in this design - no screen was built for it. */}
      <div
        title="Settings"
        className={`${styles.item} ${expanded ? styles.itemExpanded : ''} ${styles.settings}`}
      >
        <Icon name="settings" filled={false} />
        <span className={labelClass}>Settings</span>
      </div>

      <button
        type="button"
        title={expanded ? 'Collapse' : 'Expand'}
        aria-label={expanded ? 'Collapse navigation' : 'Expand navigation'}
        onClick={() => setExpanded((v) => !v)}
        className={`${styles.toggle} ${expanded ? styles.toggleExpanded : ''}`}
      >
        <svg
          width="15"
          height="15"
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          strokeWidth={1.8}
          className={`${styles.chevron} ${expanded ? styles.chevronExpanded : ''}`}
        >
          <polyline points="7,4 13,10 7,16" />
        </svg>
      </button>
    </nav>
  );
}
```

- [ ] **Step 3: Write the top bar**

`web/src/components/TopBar.module.css`:

```css
.bar {
  height: 56px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 24px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-base);
}

.titles { display: flex; align-items: baseline; gap: 12px; }
.title { font-size: 17px; font-weight: 700; }
.subtitle { font-size: 13px; color: var(--text-muted); }

.sync {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-muted);
}

.dot { width: 6px; height: 6px; border-radius: 50%; display: inline-block; }
```

`web/src/components/TopBar.tsx`:

```tsx
import { useSyncStatus } from '../api/hooks';
import { relTime } from '../lib/format';
import styles from './TopBar.module.css';

export default function TopBar({ title, subtitle }: { title: string; subtitle: string }) {
  const { data } = useSyncStatus();

  const synced = Boolean(data?.finished_at);
  const syncText = synced ? `Synced ${relTime(data!.finished_at)}` : 'Never synced';

  return (
    <header className={styles.bar}>
      <div className={styles.titles}>
        <span className={styles.title}>{title}</span>
        <span className={styles.subtitle}>{subtitle}</span>
      </div>
      <div className={styles.sync}>
        <span
          className={styles.dot}
          style={{ background: synced ? 'var(--ok)' : 'var(--text-faint)' }}
        />
        {syncText}
      </div>
    </header>
  );
}
```

- [ ] **Step 4: Wire the shell**

`web/src/App.tsx`:

```tsx
import { Navigate, Route, Routes } from 'react-router-dom';
import NavRail from './components/NavRail';

export default function App() {
  return (
    <div style={{ display: 'flex', height: '100vh', width: '100%', overflow: 'hidden' }}>
      <NavRail />
      <div style={{ flex: 1, display: 'flex', flexDirection: 'column', minWidth: 0 }}>
        <Routes>
          <Route path="/" element={<Navigate to="/inbox" replace />} />
          {/* Screens are added in Tasks 12-18. */}
          <Route path="*" element={<Navigate to="/inbox" replace />} />
        </Routes>
      </div>
    </div>
  );
}
```

`web/src/main.tsx`:

```tsx
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import React from 'react';
import ReactDOM from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import App from './App';
import './theme/tokens.css';

const queryClient = new QueryClient({
  defaultOptions: { queries: { refetchOnWindowFocus: false, retry: 1 } },
});

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </React.StrictMode>,
);
```

- [ ] **Step 5: Verify it builds**

```bash
cd web && npm run build
```

Expected: build succeeds, output in `internal/api/static/`.

- [ ] **Step 6: Commit**

```bash
git add web/src/
git commit -m "feat(web): add query hooks, nav rail, top bar, and the app shell"
```

---

### Task 11: Shared presentational components

**Files:**
- Create: `web/src/components/Primitives.tsx`, `web/src/components/Primitives.module.css`, `web/src/components/StateViews.tsx`, `web/src/components/StateViews.module.css`

**Interfaces:**
- Consumes: helpers from Task 8.
- Produces: `<Chip active onClick>`, `<Stars rating size>`, `<StoreBadge store>`, `<TypeChip type large>`, `<SeverityPill severity>`, `<SentimentPill rating>`, `<ProvenanceDot source>`, `<BarChart points max color height>`; `<Skeleton width height>`, `<ErrorState message onRetry>`, `<EmptyState headline sub>`.

- [ ] **Step 1: Write the primitives stylesheet**

`web/src/components/Primitives.module.css`:

```css
.chip {
  font-size: 12px;
  padding: 5px 11px;
  border-radius: var(--radius-chip);
  border: 1px solid var(--border);
  background: var(--surface-card);
  color: var(--text-secondary);
  cursor: pointer;
  font-weight: 500;
  font-family: inherit;
}

.chipActive {
  border-color: var(--accent);
  background: var(--accent-tint-08);
  color: var(--accent);
  font-weight: 600;
}

.pill {
  border-radius: var(--radius-chip);
  font-weight: 600;
  text-transform: capitalize;
  display: inline-block;
}

.pillSm { font-size: 11px; padding: 3px 10px; }
.pillLg { font-size: 12px; padding: 4px 10px; }

.stars { color: var(--star); font-weight: 600; }

.badge {
  width: 20px;
  height: 20px;
  border-radius: var(--radius-chip);
  font-size: 9.5px;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  margin-left: 2px;
  display: inline-block;
}

.chartRow { display: flex; align-items: flex-end; gap: 4px; }
.bar { flex: 1; border-radius: 3px 3px 0 0; min-height: 1px; }
```

- [ ] **Step 2: Write the primitives**

`web/src/components/Primitives.tsx`:

```tsx
import type { Severity, StoreName, TypeSource } from '../api/types';
import {
  provenanceColor,
  provenanceLabel,
  sentiment,
  severityColors,
  stars as starGlyphs,
  storeBadge,
  typeChipColors,
} from '../lib/format';
import type { SeriesPoint } from '../lib/transforms';
import styles from './Primitives.module.css';

export function Chip({
  label,
  active,
  onClick,
}: {
  label: string;
  active: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={active ? `${styles.chip} ${styles.chipActive}` : styles.chip}
    >
      {label}
    </button>
  );
}

export function Stars({ rating, size = 12 }: { rating: number; size?: number }) {
  return (
    <span className={styles.stars} style={{ fontSize: size }} aria-label={`${rating} of 5 stars`}>
      {starGlyphs(rating)}
    </span>
  );
}

export function StoreBadge({ store }: { store: StoreName }) {
  const badge = storeBadge(store);
  return (
    <span className={styles.badge} style={{ background: badge.bg, color: badge.fg }}>
      {badge.initials}
    </span>
  );
}

export function TypeChip({ type, large = false }: { type: string; large?: boolean }) {
  const colors = typeChipColors(type);
  return (
    <span
      className={`${styles.pill} ${large ? styles.pillLg : styles.pillSm}`}
      style={{ background: colors.bg, color: colors.fg }}
    >
      {type}
    </span>
  );
}

export function ThemeChip({ label, large = false }: { label: string; large?: boolean }) {
  return (
    <span
      style={{
        fontSize: large ? 12 : 11,
        padding: large ? '4px 10px' : '2px 8px',
        borderRadius: 'var(--radius-chip)',
        background: 'var(--subtle-fill)',
        color: large ? 'var(--text-secondary)' : 'var(--text-tertiary)',
      }}
    >
      {label}
    </span>
  );
}

export function SeverityPill({ severity }: { severity: Severity }) {
  const colors = severityColors(severity);
  return (
    <span
      className={`${styles.pill} ${styles.pillSm}`}
      style={{ background: colors.bg, color: colors.fg }}
    >
      {severity}
    </span>
  );
}

export function SentimentPill({ rating }: { rating: number }) {
  const s = sentiment(rating);
  return (
    <span
      className={styles.pill}
      style={{
        background: s.bg,
        color: s.fg,
        fontSize: 11.5,
        padding: '3px 10px',
        textTransform: 'none',
      }}
    >
      {s.label} · derived from rating
    </span>
  );
}

export function ProvenanceDot({ source }: { source: TypeSource }) {
  return (
    <span
      className={styles.dot}
      style={{ background: provenanceColor(source) }}
      title={`Tagged by ${provenanceLabel(source)}`}
    />
  );
}

export function BarChart({
  points,
  color,
  height,
  max,
  formatTitle,
}: {
  points: SeriesPoint[];
  color: string;
  height: number;
  max?: number;
  formatTitle?: (p: SeriesPoint) => string;
}) {
  const ceiling = max ?? Math.max(...points.map((p) => p.value), 1);
  return (
    <div className={styles.chartRow} style={{ height }}>
      {points.map((p) => (
        <div
          key={p.day}
          className={styles.bar}
          style={{
            background: color,
            height: `${((p.value / ceiling) * 100).toFixed(0)}%`,
          }}
          title={formatTitle ? formatTitle(p) : `${p.day}: ${p.value}`}
        />
      ))}
    </div>
  );
}
```

- [ ] **Step 3: Write the state views**

`web/src/components/StateViews.module.css`:

```css
.skeleton {
  background: var(--subtle-fill);
  border-radius: var(--radius-panel);
  animation: pulseShimmer 1.4s ease-in-out infinite;
}

.centered {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  text-align: center;
}

.errorMark {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: var(--sev-high-bg);
  color: var(--sev-high-fg);
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 auto 16px;
  font-size: 20px;
  font-weight: 700;
}

.errorTitle { font-size: 15px; font-weight: 600; margin-bottom: 6px; }
.errorBody { font-size: 13px; color: var(--text-muted); margin-bottom: 18px; }

.retry {
  background: var(--accent);
  color: #fff;
  border: none;
  border-radius: 8px;
  padding: 9px 18px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  font-family: inherit;
}

.emptyHeadline { font-size: 13.5px; font-weight: 600; margin-bottom: 4px; }
.emptySub { font-size: 12.5px; color: var(--text-muted); }
```

`web/src/components/StateViews.tsx`:

```tsx
import styles from './StateViews.module.css';

export function Skeleton({
  width = '100%',
  height = 76,
  radius,
}: {
  width?: string | number;
  height?: string | number;
  radius?: number;
}) {
  return (
    <div className={styles.skeleton} style={{ width, height, borderRadius: radius }} />
  );
}

export function ErrorState({
  title = "Couldn't load this view",
  message = 'Check the connection to your sync source and try again.',
  onRetry,
}: {
  title?: string;
  message?: string;
  onRetry: () => void;
}) {
  return (
    <div className={styles.centered}>
      <div style={{ maxWidth: 340 }}>
        <div className={styles.errorMark}>!</div>
        <div className={styles.errorTitle}>{title}</div>
        <div className={styles.errorBody}>{message}</div>
        <button type="button" className={styles.retry} onClick={onRetry}>
          Retry
        </button>
      </div>
    </div>
  );
}

export function EmptyState({ headline, sub }: { headline: string; sub: string }) {
  return (
    <div className={styles.centered}>
      <div>
        <div className={styles.emptyHeadline}>{headline}</div>
        <div className={styles.emptySub}>{sub}</div>
      </div>
    </div>
  );
}
```

- [ ] **Step 4: Verify it builds**

Run: `cd web && npm run build`
Expected: build succeeds.

- [ ] **Step 5: Commit**

```bash
git add web/src/components/
git commit -m "feat(web): add shared chips, pills, charts, and state views"
```

---

# Phase C — Inbox

### Task 12: Inbox list pane with filters and paging

**Files:**
- Create: `web/src/screens/Inbox.tsx`, `web/src/screens/Inbox.module.css`, `web/src/screens/InboxList.tsx`
- Modify: `web/src/App.tsx`

**Interfaces:**
- Consumes: `useReviews`, `useLabels` (Task 10); primitives (Task 11); `dayGroup`, `relTime`, `themeLabel` (Task 8).
- Produces: `<Inbox/>` default export, route `/inbox`; `InboxFilters` shape `{ store: string; type: string; themes: string[] }`; `<InboxList/>` props `{ reviews, selectedId, onSelect }`.

- [ ] **Step 1: Write the Inbox stylesheet**

`web/src/screens/Inbox.module.css`:

```css
/* Panes keep their minimum widths and scroll horizontally rather than
   crushing text; verified down to ~1024px. */
.panes { flex: 1; display: flex; overflow-x: auto; overflow-y: hidden; }

.listPane {
  width: 360px;
  flex-shrink: 0;
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.filters {
  padding: 14px 16px;
  border-bottom: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.filterRow { display: flex; gap: 6px; flex-wrap: wrap; }
.scroller { flex: 1; overflow-y: auto; }

.groupHeading {
  padding: 12px 16px 4px;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--text-faint);
}

.row {
  padding: 12px 16px;
  border-bottom: 1px solid var(--subtle-fill);
  cursor: pointer;
  background: transparent;
  border-left: none;
  border-right: none;
  border-top: none;
  width: 100%;
  text-align: left;
  font-family: inherit;
  display: block;
}

.rowSelected { background: var(--accent-tint-06); }
.rowTop { display: flex; align-items: center; gap: 8px; margin-bottom: 4px; }
.rowTime { margin-left: auto; font-size: 11px; color: var(--text-faint); }
.rowTitle { font-size: 13.5px; font-weight: 600; margin-bottom: 2px; }

.rowSnippet {
  font-size: 12.5px;
  color: var(--text-tertiary);
  margin-bottom: 8px;
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rowTags { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }

.footer {
  padding: 10px 16px;
  border-top: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--text-muted);
}

.pageBtn {
  font-size: 12px;
  padding: 4px 10px;
  border-radius: var(--radius-chip);
  border: 1px solid var(--border);
  background: var(--surface-card);
  color: var(--text-secondary);
  cursor: pointer;
  font-family: inherit;
}

.pageBtn:disabled { color: #C7C7C0; cursor: default; }

.detailPane { flex: 1; min-width: 380px; overflow-y: auto; }
.relatedPane { width: 280px; flex-shrink: 0; border-left: 1px solid var(--border); overflow-y: auto; }
.skeletonStack { padding: 16px; display: flex; flex-direction: column; gap: 10px; }
```

- [ ] **Step 2: Write the list component**

`web/src/screens/InboxList.tsx`:

```tsx
import type { Review } from '../api/types';
import { ProvenanceDot, Stars, StoreBadge, ThemeChip, TypeChip } from '../components/Primitives';
import { dayGroup, relTime, themeLabel, type DayGroup } from '../lib/format';
import styles from './Inbox.module.css';

const GROUP_HEADINGS: Record<DayGroup, string> = {
  today: 'Today',
  yesterday: 'Yesterday',
  older: 'Older',
};

function Row({
  review,
  selected,
  onSelect,
}: {
  review: Review;
  selected: boolean;
  onSelect: (id: number) => void;
}) {
  const shown = review.themes.slice(0, 2).map(themeLabel);
  const overflow = review.themes.length - 2;

  return (
    <button
      type="button"
      onClick={() => onSelect(review.id)}
      className={selected ? `${styles.row} ${styles.rowSelected}` : styles.row}
    >
      <div className={styles.rowTop}>
        <StoreBadge store={review.store} />
        <Stars rating={review.rating} />
        <span className={styles.rowTime}>{relTime(review.created_at)}</span>
      </div>
      <div className={styles.rowTitle}>{review.title}</div>
      <div className={styles.rowSnippet}>{review.body}</div>
      <div className={styles.rowTags}>
        <TypeChip type={review.type} />
        {shown.map((t) => (
          <ThemeChip key={t} label={t} />
        ))}
        {overflow > 0 && <ThemeChip label={`+${overflow}`} />}
        <ProvenanceDot source={review.type_source} />
      </div>
    </button>
  );
}

export default function InboxList({
  reviews,
  selectedId,
  onSelect,
}: {
  reviews: Review[];
  selectedId: number | null;
  onSelect: (id: number) => void;
}) {
  const groups: DayGroup[] = ['today', 'yesterday', 'older'];

  return (
    <div className={styles.scroller}>
      {groups.map((group) => {
        const inGroup = reviews.filter((r) => dayGroup(r.created_at) === group);
        if (inGroup.length === 0) return null;
        return (
          <section key={group}>
            <div className={styles.groupHeading}>{GROUP_HEADINGS[group]}</div>
            {inGroup.map((review) => (
              <Row
                key={review.id}
                review={review}
                selected={review.id === selectedId}
                onSelect={onSelect}
              />
            ))}
          </section>
        );
      })}
    </div>
  );
}
```

- [ ] **Step 3: Write the Inbox screen with filters, paging, and states**

`web/src/screens/Inbox.tsx`:

```tsx
import { useEffect, useState } from 'react';
import { useLabels, useReviews } from '../api/hooks';
import TopBar from '../components/TopBar';
import { Chip } from '../components/Primitives';
import { EmptyState, ErrorState, Skeleton } from '../components/StateViews';
import { capitalize, themeLabel } from '../lib/format';
import InboxList from './InboxList';
import styles from './Inbox.module.css';

const PAGE_SIZE = 10;

const STORE_OPTIONS = [
  { key: '', label: 'All sources' },
  { key: 'google_play', label: 'Google Play' },
  { key: 'app_store', label: 'App Store' },
];

export default function Inbox() {
  const [store, setStore] = useState('');
  const [type, setType] = useState('');
  const [themes, setThemes] = useState<string[]>([]);
  const [page, setPage] = useState(0);
  const [selectedId, setSelectedId] = useState<number | null>(null);

  const labels = useLabels();
  const query = { store, type, themes, limit: PAGE_SIZE, offset: page * PAGE_SIZE };
  const reviews = useReviews(query);

  // Any filter change resets paging to the first page.
  function setFilter(apply: () => void) {
    apply();
    setPage(0);
  }

  function toggleTheme(theme: string) {
    setFilter(() =>
      setThemes((current) =>
        current.includes(theme) ? current.filter((t) => t !== theme) : [...current, theme],
      ),
    );
  }

  const rows = reviews.data?.reviews ?? [];
  const total = reviews.data?.total ?? 0;

  // Keep a valid selection as the page changes underneath it.
  useEffect(() => {
    if (rows.length === 0) {
      setSelectedId(null);
    } else if (selectedId === null || !rows.some((r) => r.id === selectedId)) {
      setSelectedId(rows[0].id);
    }
  }, [rows, selectedId]);

  const activeFilterCount = (store ? 1 : 0) + (type ? 1 : 0) + themes.length;
  const subtitle =
    activeFilterCount === 0
      ? 'All sources · All types'
      : `${activeFilterCount} filter${activeFilterCount > 1 ? 's' : ''} applied`;

  const start = page * PAGE_SIZE;
  const pagingLabel =
    total === 0 ? 'Showing 0 of 0' : `Showing ${start + 1}–${Math.min(start + PAGE_SIZE, total)} of ${total}`;

  return (
    <>
      <TopBar title="Inbox" subtitle={subtitle} />

      {reviews.isPending ? (
        <div className={styles.panes}>
          <div className={styles.listPane}>
            <div className={styles.skeletonStack}>
              {[1, 2, 3, 4, 5, 6].map((n) => (
                <Skeleton key={n} height={76} />
              ))}
            </div>
          </div>
          <div className={styles.detailPane} style={{ padding: 32 }}>
            <Skeleton width="60%" height={22} radius={6} />
          </div>
        </div>
      ) : reviews.isError ? (
        <ErrorState
          title="Couldn't load reviews"
          onRetry={() => {
            void reviews.refetch();
          }}
        />
      ) : (
        <div className={styles.panes}>
          <div className={styles.listPane}>
            <div className={styles.filters}>
              <div className={styles.filterRow}>
                {STORE_OPTIONS.map((o) => (
                  <Chip
                    key={o.key || 'all'}
                    label={o.label}
                    active={store === o.key}
                    onClick={() => setFilter(() => setStore(o.key))}
                  />
                ))}
              </div>
              <div className={styles.filterRow}>
                <Chip label="All types" active={type === ''} onClick={() => setFilter(() => setType(''))} />
                {(labels.data?.types ?? []).map((t) => (
                  <Chip
                    key={t}
                    label={capitalize(t)}
                    active={type === t}
                    onClick={() => setFilter(() => setType(t))}
                  />
                ))}
              </div>
              <div className={styles.filterRow}>
                {(labels.data?.themes ?? []).map((t) => (
                  <Chip
                    key={t}
                    label={themeLabel(t)}
                    active={themes.includes(t)}
                    onClick={() => toggleTheme(t)}
                  />
                ))}
              </div>
            </div>

            {rows.length > 0 ? (
              <InboxList reviews={rows} selectedId={selectedId} onSelect={setSelectedId} />
            ) : activeFilterCount > 0 ? (
              <EmptyState
                headline="No reviews match these filters"
                sub="Try clearing a filter."
              />
            ) : (
              <EmptyState headline="No reviews yet" sub="Run a sync to pull in new reviews." />
            )}

            <div className={styles.footer}>
              <span>{pagingLabel}</span>
              <div style={{ display: 'flex', gap: 6 }}>
                <button
                  type="button"
                  className={styles.pageBtn}
                  disabled={page === 0}
                  onClick={() => setPage((p) => Math.max(0, p - 1))}
                >
                  Prev
                </button>
                <button
                  type="button"
                  className={styles.pageBtn}
                  disabled={start + PAGE_SIZE >= total}
                  onClick={() => setPage((p) => p + 1)}
                >
                  Next
                </button>
              </div>
            </div>
          </div>

          <div className={styles.detailPane}>
            {/* Detail pane arrives in Task 13. */}
          </div>
        </div>
      )}
    </>
  );
}
```

- [ ] **Step 4: Add the route**

In `web/src/App.tsx`, add the import and route:

```tsx
import Inbox from './screens/Inbox';
```

```tsx
          <Route path="/inbox" element={<Inbox />} />
```

- [ ] **Step 5: Verify against the real server**

```bash
go build -o /tmp/msr . && /tmp/msr --install && /tmp/msr &
cd web && npm run dev
```

Open `http://localhost:5173/inbox`. Expected: the filter bar renders from `/api/labels`, the list groups by day, and the footer shows a real "Showing X–Y of Z". Toggling two theme chips widens results (OR semantics) and resets to page 1. Stop the server when done.

- [ ] **Step 6: Commit**

```bash
git add web/src/screens/ web/src/App.tsx
git commit -m "feat(web): add the Inbox list pane with server-side filters and paging"
```

---

### Task 13: Inbox detail pane and tag correction

**Files:**
- Create: `web/src/screens/InboxDetail.tsx`, `web/src/screens/InboxDetail.module.css`
- Modify: `web/src/screens/Inbox.tsx`

**Interfaces:**
- Consumes: `useCorrectTags`, `useLabels` (Task 10); primitives (Task 11); `provenanceLabel`, `storeLabel`, `themeLabel` (Task 8).
- Produces: `<InboxDetail review={Review} />`.

- [ ] **Step 1: Write the detail stylesheet**

`web/src/screens/InboxDetail.module.css`:

```css
.wrap { padding: 32px 40px; max-width: 720px; }
.head { display: flex; align-items: center; gap: 10px; margin-bottom: 6px; }
.title { font-size: 20px; font-weight: 700; margin-bottom: 8px; line-height: 1.3; }
.meta { font-size: 13px; color: var(--text-muted); margin-bottom: 20px; }

.body {
  font-size: 14.5px;
  line-height: 1.7;
  color: #2A2A26;
  margin-bottom: 28px;
  white-space: pre-wrap;
}

.tagsSection { border-top: 1px solid var(--border); padding-top: 20px; }

.tagsHead {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.sectionLabel {
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--text-faint);
}

.correctBtn {
  background: none;
  border: 1px solid var(--border);
  border-radius: var(--radius-chip);
  padding: 5px 12px;
  font-size: 12px;
  color: var(--accent);
  cursor: pointer;
  font-weight: 600;
  font-family: inherit;
}

.tagRow { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 10px; }
.provenance { font-size: 12px; color: var(--text-faint); }

.editor {
  background: var(--surface-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-panel);
  padding: 16px;
  box-shadow: var(--shadow-popover);
}

.editorLabel {
  font-size: 11px;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--text-faint);
  margin-bottom: 8px;
}

.editorChips { display: flex; gap: 6px; flex-wrap: wrap; margin-bottom: 16px; }
.editorActions { display: flex; gap: 8px; justify-content: flex-end; align-items: center; }

.cancelBtn {
  background: none;
  border: 1px solid var(--border);
  border-radius: var(--radius-chip);
  padding: 7px 14px;
  font-size: 12.5px;
  color: var(--text-secondary);
  cursor: pointer;
  font-family: inherit;
}

.saveBtn {
  background: var(--accent);
  border: none;
  border-radius: var(--radius-chip);
  padding: 7px 16px;
  font-size: 12.5px;
  color: #fff;
  font-weight: 600;
  cursor: pointer;
  font-family: inherit;
}

.saveBtn:disabled { opacity: 0.6; cursor: default; }
.editError { font-size: 12px; color: var(--sev-high-fg); margin-right: auto; }
.placeholder {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-faint);
  font-size: 13.5px;
}
```

- [ ] **Step 2: Write the detail component**

`web/src/screens/InboxDetail.tsx`:

```tsx
import { useEffect, useState } from 'react';
import { useCorrectTags, useLabels } from '../api/hooks';
import type { Review } from '../api/types';
import { Chip, SentimentPill, Stars, ThemeChip, TypeChip } from '../components/Primitives';
import { capitalize, provenanceLabel, storeLabel, themeLabel } from '../lib/format';
import styles from './InboxDetail.module.css';

export default function InboxDetail({ review }: { review: Review }) {
  const labels = useLabels();
  const correct = useCorrectTags();

  const [editing, setEditing] = useState(false);
  const [draftType, setDraftType] = useState(review.type as string);
  const [draftThemes, setDraftThemes] = useState<string[]>(review.themes);

  // Selecting a different review always leaves the editor.
  useEffect(() => {
    setEditing(false);
    correct.reset();
  }, [review.id]);

  function startEdit() {
    setDraftType(review.type);
    setDraftThemes(review.themes);
    setEditing(true);
  }

  function save() {
    correct.mutate(
      { id: review.id, type: draftType, themes: draftThemes },
      { onSuccess: () => setEditing(false) },
    );
  }

  const metaParts = [storeLabel(review.store)];
  if (review.app_version) metaParts.push(`v${review.app_version}`);
  if (review.country) metaParts.push(review.country);

  return (
    <div className={styles.wrap}>
      <div className={styles.head}>
        <Stars rating={review.rating} size={15} />
        <SentimentPill rating={review.rating} />
      </div>
      <div className={styles.title}>{review.title}</div>
      <div className={styles.meta}>{metaParts.join(' · ')}</div>
      <div className={styles.body}>{review.body}</div>

      <div className={styles.tagsSection}>
        <div className={styles.tagsHead}>
          <span className={styles.sectionLabel}>Tags</span>
          {!editing && (
            <button type="button" className={styles.correctBtn} onClick={startEdit}>
              Correct
            </button>
          )}
        </div>

        {!editing ? (
          <>
            <div className={styles.tagRow}>
              <TypeChip type={review.type} large />
              {review.themes.map((t) => (
                <ThemeChip key={t} label={themeLabel(t)} large />
              ))}
            </div>
            <div className={styles.provenance}>
              Tagged by {provenanceLabel(review.type_source)}
            </div>
          </>
        ) : (
          <div className={styles.editor}>
            <div className={styles.editorLabel}>Type (single-select)</div>
            <div className={styles.editorChips}>
              {(labels.data?.types ?? []).map((t) => (
                <Chip
                  key={t}
                  label={capitalize(t)}
                  active={draftType === t}
                  onClick={() => setDraftType(t)}
                />
              ))}
            </div>

            <div className={styles.editorLabel}>Themes (multi-select)</div>
            <div className={styles.editorChips}>
              {(labels.data?.themes ?? []).map((t) => (
                <Chip
                  key={t}
                  label={themeLabel(t)}
                  active={draftThemes.includes(t)}
                  onClick={() =>
                    setDraftThemes((current) =>
                      current.includes(t) ? current.filter((x) => x !== t) : [...current, t],
                    )
                  }
                />
              ))}
            </div>

            <div className={styles.editorActions}>
              {correct.isError && (
                <span className={styles.editError}>
                  {correct.error instanceof Error ? correct.error.message : 'Save failed'}
                </span>
              )}
              <button
                type="button"
                className={styles.cancelBtn}
                onClick={() => {
                  setEditing(false);
                  correct.reset();
                }}
              >
                Cancel
              </button>
              <button
                type="button"
                className={styles.saveBtn}
                disabled={correct.isPending || draftType === ''}
                onClick={save}
              >
                {correct.isPending ? 'Saving…' : 'Save correction'}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
```

- [ ] **Step 3: Mount it in the Inbox**

In `web/src/screens/Inbox.tsx`, add the import:

```tsx
import InboxDetail from './InboxDetail';
```

and replace the detail pane placeholder with:

```tsx
          <div className={styles.detailPane}>
            {selected ? (
              <InboxDetail review={selected} />
            ) : (
              <div className={styles.placeholder}>Select a review from the list</div>
            )}
          </div>
```

Add above the `return`, next to the other derived values:

```tsx
  const selected = rows.find((r) => r.id === selectedId) ?? null;
```

Add to `Inbox.module.css`:

```css
.placeholder {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-faint);
  font-size: 13.5px;
}
```

- [ ] **Step 4: Verify the correction round-trip**

With the Go server and `npm run dev` running, open a review, click **Correct**, change the type, and save. Expected: the chip updates immediately, the provenance line becomes "Tagged by a human", and a page refresh shows the change persisted. Confirm with:

```bash
sqlite3 reviews.db "SELECT dimension, label, source FROM review_tags WHERE source='human';"
```

Expected: rows for the corrected review with `source = human`.

- [ ] **Step 5: Commit**

```bash
git add web/src/screens/
git commit -m "feat(web): add the Inbox detail pane with optimistic tag correction"
```

---

### Task 14: Related reviews pane

**Files:**
- Create: `web/src/screens/InboxRelated.tsx`
- Modify: `web/src/screens/Inbox.tsx`, `web/src/screens/Inbox.module.css`

**Interfaces:**
- Consumes: `Review` type, primitives.
- Produces: `<InboxRelated reviews selected onSelect />`.

- [ ] **Step 1: Write the related pane**

`web/src/screens/InboxRelated.tsx`:

```tsx
import type { Review } from '../api/types';
import { Stars, StoreBadge } from '../components/Primitives';
import styles from './Inbox.module.css';

const MAX_RELATED = 5;

/**
 * Related reviews are computed over the loaded page rather than queried.
 * This is explicitly a "related" affordance, not a filter, so an incomplete
 * set is acceptable where it would be a correctness bug in the list itself.
 */
export function relatedTo(reviews: Review[], selected: Review): Review[] {
  return reviews
    .filter(
      (r) =>
        r.id !== selected.id &&
        (r.type === selected.type || r.themes.some((t) => selected.themes.includes(t))),
    )
    .slice(0, MAX_RELATED);
}

export default function InboxRelated({
  reviews,
  selected,
  onSelect,
}: {
  reviews: Review[];
  selected: Review | null;
  onSelect: (id: number) => void;
}) {
  const related = selected ? relatedTo(reviews, selected) : [];

  return (
    <div className={styles.relatedPane}>
      <div style={{ padding: '16px 20px 8px' }}>
        <div
          style={{
            fontSize: 12,
            fontWeight: 700,
            letterSpacing: '0.04em',
            textTransform: 'uppercase',
            color: 'var(--text-faint)',
            marginBottom: 2,
          }}
        >
          Related reviews
        </div>
        <div style={{ fontSize: 11.5, color: 'var(--text-faint)' }}>
          Same theme or type as the selected review
        </div>
      </div>

      {related.length === 0 ? (
        <div style={{ padding: '24px 20px', fontSize: 12.5, color: 'var(--text-faint)' }}>
          No related reviews found.
        </div>
      ) : (
        <div style={{ padding: '4px 12px 16px', display: 'flex', flexDirection: 'column', gap: 8 }}>
          {related.map((r) => (
            <button
              key={r.id}
              type="button"
              onClick={() => onSelect(r.id)}
              className={styles.relatedCard}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 4 }}>
                <StoreBadge store={r.store} />
                <Stars rating={r.rating} size={11} />
              </div>
              <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 3 }}>{r.title}</div>
              <div
                style={{
                  fontSize: 11.5,
                  color: 'var(--text-muted)',
                  lineHeight: 1.4,
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                }}
              >
                {r.body}
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
```

Add to `Inbox.module.css`:

```css
.relatedCard {
  background: var(--surface-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-panel);
  padding: 12px;
  cursor: pointer;
  width: 100%;
  text-align: left;
  font-family: inherit;
  display: block;
}
```

- [ ] **Step 2: Mount it**

In `web/src/screens/Inbox.tsx`, add the import and render it as the third pane, directly after the detail pane div:

```tsx
import InboxRelated from './InboxRelated';
```

```tsx
          <InboxRelated reviews={rows} selected={selected} onSelect={setSelectedId} />
```

- [ ] **Step 3: Verify**

Run: `cd web && npm run build`
Expected: build succeeds. In the dev server, selecting a review populates the right pane, and clicking a related card selects it.

- [ ] **Step 4: Commit**

```bash
git add web/src/screens/
git commit -m "feat(web): add the Inbox related-reviews pane"
```

---

# Phase D — Remaining screens

### Task 15: Overview screen

**Files:**
- Create: `web/src/screens/Overview.tsx`, `web/src/screens/Overview.module.css`
- Modify: `web/src/App.tsx`

**Interfaces:**
- Consumes: `useOverview`, `useMetrics`, `useTrends` (Task 10); transforms (Task 9); `BarChart`, `SeverityPill` (Task 11).
- Produces: `<Overview/>`, route `/overview`.

- [ ] **Step 1: Write the stylesheet**

`web/src/screens/Overview.module.css`:

```css
.page { flex: 1; overflow-y: auto; padding: 28px 32px; }
.kpiGrid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 16px; margin-bottom: 28px; }

.card {
  background: var(--surface-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 20px;
}

.kpiCard { padding: 18px 20px; }
.kpiLabel { font-size: 12px; color: var(--text-muted); margin-bottom: 8px; }
.kpiValue { font-size: 26px; font-weight: 700; }

.rowTwoOne { display: grid; grid-template-columns: 2fr 1fr; gap: 16px; margin-bottom: 16px; }
.rowOneOne { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; margin-bottom: 16px; }

.cardTitle { font-size: 13px; font-weight: 600; margin-bottom: 16px; }
.cardTitleMuted { color: var(--text-faint); font-weight: 400; }

.barLabel {
  display: flex;
  justify-content: space-between;
  font-size: 11.5px;
  color: var(--text-secondary);
  margin-bottom: 4px;
}

.track { height: 6px; border-radius: 3px; background: var(--subtle-fill); overflow: hidden; }
.trackLg { height: 8px; border-radius: 4px; }
.fill { height: 100%; }

.spikeStrip { display: flex; gap: 12px; flex-wrap: wrap; }

.spikeCard {
  flex: 1;
  min-width: 180px;
  border: 1px solid var(--border);
  border-radius: var(--radius-panel);
  padding: 14px;
}

.spikeHead {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.spikeLabel { font-size: 13px; font-weight: 600; }
.spikeValue { font-size: 20px; font-weight: 700; }
```

- [ ] **Step 2: Write the screen**

`web/src/screens/Overview.tsx`:

```tsx
import { useMetrics, useOverview, useTrends } from '../api/hooks';
import { BarChart, SeverityPill } from '../components/Primitives';
import { ErrorState, Skeleton } from '../components/StateViews';
import TopBar from '../components/TopBar';
import { formatPct, themeLabel } from '../lib/format';
import { labelTotals, ratingSeries, storeSplit, volumeSeries } from '../lib/transforms';
import styles from './Overview.module.css';

export default function Overview() {
  const overview = useOverview();
  const totals = useMetrics('total');
  const themes = useMetrics('theme');
  const stores = useMetrics('store');
  const spikes = useTrends('active');

  const pending = overview.isPending || totals.isPending || themes.isPending || stores.isPending;
  const failed = overview.isError || totals.isError || themes.isError || stores.isError;

  if (pending) {
    return (
      <>
        <TopBar title="Overview" subtitle="Last 14 days" />
        <div className={styles.page}>
          <div className={styles.kpiGrid}>
            {[1, 2, 3, 4].map((n) => (
              <Skeleton key={n} height={84} radius={12} />
            ))}
          </div>
          <Skeleton height={180} radius={12} />
        </div>
      </>
    );
  }

  if (failed) {
    return (
      <>
        <TopBar title="Overview" subtitle="Last 14 days" />
        <ErrorState
          title="Couldn't load the overview"
          onRetry={() => {
            void overview.refetch();
            void totals.refetch();
            void themes.refetch();
            void stores.refetch();
          }}
        />
      </>
    );
  }

  const metrics = totals.data!.metrics;
  const volume = volumeSeries(metrics);
  const ratings = ratingSeries(metrics);
  const split = storeSplit(stores.data!.metrics);
  const themeMix = labelTotals(themes.data!.metrics, 'theme');
  const maxTheme = Math.max(...themeMix.map((t) => t.count), 1);

  const kpis = [
    { label: 'Total reviews', value: overview.data!.total_reviews.toLocaleString() },
    { label: 'Avg rating', value: overview.data!.avg_rating.toFixed(1) },
    { label: 'Active spikes', value: String(overview.data!.active_spikes) },
    { label: 'Reviews last 7d', value: String(overview.data!.reviews_last_7d) },
  ];

  return (
    <>
      <TopBar title="Overview" subtitle="Last 14 days" />
      <div className={styles.page}>
        <div className={styles.kpiGrid}>
          {kpis.map((k) => (
            <div key={k.label} className={`${styles.card} ${styles.kpiCard}`}>
              <div className={styles.kpiLabel}>{k.label}</div>
              <div className={styles.kpiValue}>{k.value}</div>
            </div>
          ))}
        </div>

        <div className={styles.rowTwoOne}>
          <div className={styles.card}>
            <div className={styles.cardTitle}>
              Volume over time <span className={styles.cardTitleMuted}>· last 14 days</span>
            </div>
            <BarChart
              points={volume}
              color="var(--accent)"
              height={120}
              formatTitle={(p) => `${p.day}: ${p.value} reviews`}
            />
          </div>

          <div className={styles.card}>
            <div className={styles.cardTitle}>Store split</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
              {[
                { label: 'Google Play', pct: split.google_play, color: 'var(--accent)' },
                { label: 'App Store', pct: split.app_store, color: 'var(--as-fg)' },
              ].map((s) => (
                <div key={s.label}>
                  <div className={styles.barLabel}>
                    <span>{s.label}</span>
                    <span>{s.pct}%</span>
                  </div>
                  <div className={`${styles.track} ${styles.trackLg}`}>
                    <div className={styles.fill} style={{ width: `${s.pct}%`, background: s.color }} />
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className={styles.rowOneOne}>
          <div className={styles.card}>
            <div className={styles.cardTitle}>
              Rating trend <span className={styles.cardTitleMuted}>· last 14 days</span>
            </div>
            <BarChart
              points={ratings}
              color="var(--star)"
              height={90}
              max={5}
              formatTitle={(p) => `${p.day}: ${p.value.toFixed(1)} avg rating`}
            />
          </div>

          <div className={styles.card}>
            <div className={styles.cardTitle}>Theme mix</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              {themeMix.map((m) => (
                <div key={m.label}>
                  <div className={styles.barLabel}>
                    <span>{themeLabel(m.label)}</span>
                    <span>{m.count}</span>
                  </div>
                  <div className={styles.track}>
                    <div
                      className={styles.fill}
                      style={{
                        width: `${((m.count / maxTheme) * 100).toFixed(0)}%`,
                        background: 'var(--accent)',
                      }}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className={styles.card}>
          <div className={styles.cardTitle}>Active spikes</div>
          <div className={styles.spikeStrip}>
            {(spikes.data?.trends ?? []).length === 0 ? (
              <div style={{ fontSize: 12.5, color: 'var(--text-faint)' }}>No active spikes.</div>
            ) : (
              (spikes.data?.trends ?? []).map((t) => (
                <div key={t.id} className={styles.spikeCard}>
                  <div className={styles.spikeHead}>
                    <span className={styles.spikeLabel}>{themeLabel(t.label)}</span>
                    <SeverityPill severity={t.severity} />
                  </div>
                  <div className={styles.spikeValue}>{formatPct(t.pct_change)}</div>
                </div>
              ))
            )}
          </div>
        </div>
      </div>
    </>
  );
}
```

- [ ] **Step 3: Add the route**

In `web/src/App.tsx`: `import Overview from './screens/Overview';` and `<Route path="/overview" element={<Overview />} />`.

- [ ] **Step 4: Verify**

Run: `cd web && npm run build`
Expected: build succeeds. In the dev server `/overview` shows four KPI cards, two chart rows, and the spikes strip.

- [ ] **Step 5: Commit**

```bash
git add web/src/screens/ web/src/App.tsx
git commit -m "feat(web): add the Overview screen with pivoted metrics charts"
```

---

### Task 16: Trends screen

**Files:**
- Create: `web/src/screens/Trends.tsx`, `web/src/screens/Trends.module.css`
- Modify: `web/src/App.tsx`

**Interfaces:**
- Consumes: `useTrends`, `useMetrics` (Task 10); `trendSparkline` (Task 9); `severityBarColor`, `formatPct`, `themeLabel` (Task 8).
- Produces: `<Trends/>`, route `/trends`.

- [ ] **Step 1: Write the stylesheet**

`web/src/screens/Trends.module.css`:

```css
.page { flex: 1; overflow-y: auto; padding: 28px 32px; }
.toggleRow { display: flex; gap: 6px; margin-bottom: 20px; }
.list { display: flex; flex-direction: column; gap: 12px; }

.card {
  background: var(--surface-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 18px 20px;
  cursor: pointer;
  width: 100%;
  text-align: left;
  font-family: inherit;
  display: block;
}

.cardHead { display: flex; align-items: center; justify-content: space-between; }
.label { font-size: 14.5px; font-weight: 700; margin-bottom: 3px; }
.sub { font-size: 12px; color: var(--text-muted); }
.right { display: flex; align-items: center; gap: 14px; }
.pct { font-size: 18px; font-weight: 700; }
.z { font-size: 11px; color: var(--text-faint); }
.expansion { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--subtle-fill); }
.spark { display: flex; align-items: flex-end; gap: 3px; height: 50px; }
.sparkBar { flex: 1; border-radius: 2px 2px 0 0; opacity: 0.75; min-height: 1px; }
.empty { padding: 40px; text-align: center; color: var(--text-faint); font-size: 13px; }
```

- [ ] **Step 2: Write the screen**

`web/src/screens/Trends.tsx`:

```tsx
import { useState } from 'react';
import { useMetrics, useTrends } from '../api/hooks';
import type { TrendStatus } from '../api/types';
import { Chip, SeverityPill } from '../components/Primitives';
import { ErrorState, Skeleton } from '../components/StateViews';
import TopBar from '../components/TopBar';
import { formatPct, severityBarColor, themeLabel } from '../lib/format';
import { trendSparkline } from '../lib/transforms';
import styles from './Trends.module.css';

export default function Trends() {
  const [status, setStatus] = useState<TrendStatus>('active');
  const [expandedId, setExpandedId] = useState<number | null>(null);

  const trends = useTrends(status);
  // One metrics query per dimension, shared across every card - never one per card.
  const typeMetrics = useMetrics('type');
  const themeMetrics = useMetrics('theme');

  const rows = trends.data?.trends ?? [];

  return (
    <>
      <TopBar title="Trends" subtitle={`${status} trends`} />
      <div className={styles.page}>
        <div className={styles.toggleRow}>
          <Chip
            label="Active"
            active={status === 'active'}
            onClick={() => {
              setStatus('active');
              setExpandedId(null);
            }}
          />
          <Chip
            label="Resolved"
            active={status === 'resolved'}
            onClick={() => {
              setStatus('resolved');
              setExpandedId(null);
            }}
          />
        </div>

        {trends.isPending ? (
          <div className={styles.list}>
            {[1, 2, 3].map((n) => (
              <Skeleton key={n} height={86} radius={12} />
            ))}
          </div>
        ) : trends.isError ? (
          <ErrorState
            title="Couldn't load trends"
            onRetry={() => {
              void trends.refetch();
            }}
          />
        ) : rows.length === 0 ? (
          <div className={styles.empty}>No {status} trends.</div>
        ) : (
          <div className={styles.list}>
            {rows.map((t) => {
              const source = t.dimension === 'type' ? typeMetrics.data : themeMetrics.data;
              const spark = source ? trendSparkline(source.metrics, t.label, t.window_days) : [];
              const maxSpark = Math.max(...spark, 1);
              const expanded = expandedId === t.id;

              return (
                <button
                  key={t.id}
                  type="button"
                  className={styles.card}
                  aria-expanded={expanded}
                  onClick={() => setExpandedId(expanded ? null : t.id)}
                >
                  <div className={styles.cardHead}>
                    <div>
                      <div className={styles.label}>{themeLabel(t.label)}</div>
                      <div className={styles.sub}>
                        {t.dimension} · first detected {t.first_detected_at.slice(0, 10)} → last seen{' '}
                        {t.last_seen_at.slice(0, 10)}
                      </div>
                    </div>
                    <div className={styles.right}>
                      <div style={{ textAlign: 'right' }}>
                        <div className={styles.pct}>{formatPct(t.pct_change)}</div>
                        <div className={styles.z}>z = {t.z_score.toFixed(1)}</div>
                      </div>
                      <SeverityPill severity={t.severity} />
                    </div>
                  </div>

                  {expanded && (
                    <div className={styles.expansion}>
                      {spark.length === 0 ? (
                        <div style={{ fontSize: 12.5, color: 'var(--text-faint)' }}>
                          No daily metrics available for this label yet.
                        </div>
                      ) : (
                        <div className={styles.spark}>
                          {spark.map((v, i) => (
                            <div
                              key={i}
                              className={styles.sparkBar}
                              style={{
                                background: severityBarColor(t.severity),
                                height: `${((v / maxSpark) * 100).toFixed(0)}%`,
                              }}
                            />
                          ))}
                        </div>
                      )}
                    </div>
                  )}
                </button>
              );
            })}
          </div>
        )}
      </div>
    </>
  );
}
```

- [ ] **Step 3: Add the route**

In `web/src/App.tsx`: `import Trends from './screens/Trends';` and `<Route path="/trends" element={<Trends />} />`.

- [ ] **Step 4: Verify**

Run: `cd web && npm run build`
Expected: build succeeds. `/trends` toggles Active/Resolved and expands a card in place to show a severity-coloured sparkline.

- [ ] **Step 5: Commit**

```bash
git add web/src/screens/ web/src/App.tsx
git commit -m "feat(web): add the Trends screen with derived sparklines"
```

---

### Task 17: Reports screen

**Files:**
- Create: `web/src/screens/Reports.tsx`, `web/src/screens/Reports.module.css`
- Modify: `web/src/App.tsx`

**Interfaces:**
- Consumes: `useReports`, `useReport` (Task 10).
- Produces: `<Reports/>`, route `/reports`.

- [ ] **Step 1: Write the stylesheet**

`web/src/screens/Reports.module.css`:

```css
.panes { flex: 1; display: flex; overflow-x: auto; overflow-y: hidden; }

.historyPane {
  width: 260px;
  flex-shrink: 0;
  border-right: 1px solid var(--border);
  overflow-y: auto;
}

.historyRow {
  padding: 14px 16px;
  border-bottom: 1px solid var(--subtle-fill);
  cursor: pointer;
  background: transparent;
  border-left: none;
  border-right: none;
  border-top: none;
  width: 100%;
  text-align: left;
  font-family: inherit;
  display: block;
}

.historyRowSelected { background: var(--accent-tint-06); }
.historyTitle { font-size: 13.5px; font-weight: 600; margin-bottom: 3px; }
.historyPeriod { font-size: 12px; color: var(--text-muted); margin-bottom: 2px; }
.historyGenerated { font-size: 11px; color: var(--text-faint); }

.detailPane { flex: 1; min-width: 420px; overflow-y: auto; padding: 28px 36px; }

.detailHead {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.detailTitle { font-size: 19px; font-weight: 700; }
.detailPeriod { font-size: 12.5px; color: var(--text-muted); }

.csvBtn {
  background: var(--accent);
  color: #fff;
  border: none;
  border-radius: 8px;
  padding: 8px 16px;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  font-family: inherit;
}

.csvBtn:disabled { opacity: 0.6; cursor: default; }

/* The report body is server-rendered HTML; give it a card and let wide
   tables scroll inside rather than stretching the page. */
.htmlBody {
  background: var(--surface-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 24px;
  box-shadow: var(--shadow-card);
  font-size: 13.5px;
  line-height: 1.6;
  overflow-x: auto;
}

.htmlBody table { border-collapse: collapse; width: 100%; }
.htmlBody th, .htmlBody td { text-align: left; padding: 6px 10px; border-bottom: 1px solid var(--border); }
.htmlBody h1, .htmlBody h2, .htmlBody h3 { font-size: 15px; margin: 18px 0 8px; }
```

- [ ] **Step 2: Write the screen**

`web/src/screens/Reports.tsx`:

```tsx
import { useEffect, useState } from 'react';
import { useReport, useReports } from '../api/hooks';
import { ErrorState, Skeleton } from '../components/StateViews';
import TopBar from '../components/TopBar';
import styles from './Reports.module.css';

function downloadCsv(filename: string, csv: string) {
  const blob = new Blob([csv], { type: 'text/csv' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

export default function Reports() {
  const reports = useReports();
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const detail = useReport(selectedId);

  const rows = reports.data?.reports ?? [];

  useEffect(() => {
    if (selectedId === null && rows.length > 0) setSelectedId(rows[0].id);
  }, [rows, selectedId]);

  return (
    <>
      <TopBar title="Reports" subtitle="Digest history" />

      {reports.isPending ? (
        <div style={{ padding: 28 }}>
          <Skeleton height={120} radius={12} />
        </div>
      ) : reports.isError ? (
        <ErrorState
          title="Couldn't load reports"
          onRetry={() => {
            void reports.refetch();
          }}
        />
      ) : rows.length === 0 ? (
        <div style={{ padding: 40, textAlign: 'center', color: 'var(--text-faint)', fontSize: 13 }}>
          No reports yet. Generate one with <code>--report</code>.
        </div>
      ) : (
        <div className={styles.panes}>
          <div className={styles.historyPane}>
            {rows.map((r) => (
              <button
                key={r.id}
                type="button"
                onClick={() => setSelectedId(r.id)}
                className={
                  r.id === selectedId
                    ? `${styles.historyRow} ${styles.historyRowSelected}`
                    : styles.historyRow
                }
              >
                <div className={styles.historyTitle}>{r.title}</div>
                <div className={styles.historyPeriod}>
                  {r.period_start} – {r.period_end}
                </div>
                <div className={styles.historyGenerated}>Generated {r.created_at.slice(0, 10)}</div>
              </button>
            ))}
          </div>

          <div className={styles.detailPane}>
            {detail.isPending ? (
              <Skeleton height={240} radius={12} />
            ) : detail.isError ? (
              <ErrorState
                title="Couldn't load this report"
                onRetry={() => {
                  void detail.refetch();
                }}
              />
            ) : detail.data ? (
              <>
                <div className={styles.detailHead}>
                  <div>
                    <div className={styles.detailTitle}>{detail.data.title}</div>
                    <div className={styles.detailPeriod}>
                      {detail.data.period_start} – {detail.data.period_end}
                    </div>
                  </div>
                  <button
                    type="button"
                    className={styles.csvBtn}
                    disabled={!detail.data.csv_body}
                    onClick={() =>
                      downloadCsv(`pulse-report-${detail.data!.id}.csv`, detail.data!.csv_body)
                    }
                  >
                    Download CSV
                  </button>
                </div>
                {/* Server-rendered digest from our own backend. */}
                <div
                  className={styles.htmlBody}
                  dangerouslySetInnerHTML={{ __html: detail.data.html_body }}
                />
              </>
            ) : null}
          </div>
        </div>
      )}
    </>
  );
}
```

- [ ] **Step 3: Add the route**

In `web/src/App.tsx`: `import Reports from './screens/Reports';` and `<Route path="/reports" element={<Reports />} />`.

- [ ] **Step 4: Verify with a real report**

```bash
go build -o /tmp/msr . && /tmp/msr --report
```

Then load `/reports` in the dev server. Expected: the history list shows the generated report, the digest renders, and **Download CSV** saves a file whose contents match:

```bash
sqlite3 reviews.db "SELECT csv_body FROM reports ORDER BY created_at DESC LIMIT 1;"
```

- [ ] **Step 5: Commit**

```bash
git add web/src/screens/ web/src/App.tsx
git commit -m "feat(web): add the Reports screen with real csv_body download"
```

---

### Task 18: Sources screen

**Files:**
- Create: `web/src/screens/Sources.tsx`, `web/src/screens/Sources.module.css`
- Modify: `web/src/App.tsx`

**Interfaces:**
- Consumes: `useSource`, `useSyncStatus` (Task 10); `relTime` (Task 8).
- Produces: `<Sources/>`, route `/sources`.

- [ ] **Step 1: Write the stylesheet**

`web/src/screens/Sources.module.css`:

```css
.page { flex: 1; overflow-y: auto; padding: 32px; }

.card {
  max-width: 520px;
  background: var(--surface-card);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 24px;
}

.head { display: flex; align-items: center; gap: 14px; margin-bottom: 18px; }

.monogram {
  width: 44px;
  height: 44px;
  border-radius: var(--radius-panel);
  background: var(--accent);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 16px;
}

.appName { font-size: 16px; font-weight: 700; }
.appKind { font-size: 12px; color: var(--text-muted); }

.rows { display: flex; flex-direction: column; gap: 10px; margin-bottom: 18px; }

.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px 14px;
}

.rowLeft { display: flex; align-items: center; gap: 8px; }
.rowName { font-size: 13px; }
.rowValue { font-size: 12.5px; color: var(--text-muted); }

.freshness {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--text-muted);
  margin-bottom: 16px;
}

.dot { width: 6px; height: 6px; border-radius: 50%; display: inline-block; }

.note {
  background: var(--subtle-fill-2);
  border-radius: 8px;
  padding: 12px 14px;
  font-size: 12px;
  color: var(--text-muted);
}
```

- [ ] **Step 2: Write the screen**

`web/src/screens/Sources.tsx`:

```tsx
import { useSource, useSyncStatus } from '../api/hooks';
import { StoreBadge } from '../components/Primitives';
import { ErrorState, Skeleton } from '../components/StateViews';
import TopBar from '../components/TopBar';
import { relTime } from '../lib/format';
import styles from './Sources.module.css';

export default function Sources() {
  const source = useSource();
  const sync = useSyncStatus();

  const synced = Boolean(sync.data?.finished_at);

  return (
    <>
      <TopBar title="Sources" subtitle="Read-only" />
      <div className={styles.page}>
        {source.isPending ? (
          <Skeleton height={280} radius={12} />
        ) : source.isError ? (
          <ErrorState
            title="Couldn't load the tracked app"
            onRetry={() => {
              void source.refetch();
            }}
          />
        ) : (
          <div className={styles.card}>
            <div className={styles.head}>
              <div className={styles.monogram}>
                {source.data!.app_name.charAt(0).toUpperCase() || '?'}
              </div>
              <div>
                <div className={styles.appName}>{source.data!.app_name || 'Unnamed app'}</div>
                <div className={styles.appKind}>Tracked app</div>
              </div>
            </div>

            <div className={styles.rows}>
              <div className={styles.row}>
                <div className={styles.rowLeft}>
                  <StoreBadge store="google_play" />
                  <span className={styles.rowName}>Google Play</span>
                </div>
                <span className={styles.rowValue}>
                  {source.data!.google_play_package || 'Not configured'}
                </span>
              </div>
              <div className={styles.row}>
                <div className={styles.rowLeft}>
                  <StoreBadge store="app_store" />
                  <span className={styles.rowName}>App Store</span>
                </div>
                <span className={styles.rowValue}>
                  {source.data!.app_store_slug || source.data!.app_store_id || 'Not configured'}
                </span>
              </div>
            </div>

            <div className={styles.freshness}>
              <span
                className={styles.dot}
                style={{ background: synced ? 'var(--ok)' : 'var(--text-faint)' }}
              />
              {synced ? `Last synced ${relTime(sync.data!.finished_at)}` : 'Never synced'}
            </div>

            <div className={styles.note}>
              Managed via config.toml — no connect/disconnect controls in v1.
            </div>
          </div>
        )}
      </div>
    </>
  );
}
```

- [ ] **Step 3: Add the route**

In `web/src/App.tsx`: `import Sources from './screens/Sources';` and `<Route path="/sources" element={<Sources />} />`.

- [ ] **Step 4: Verify**

Run: `cd web && npm run build`
Expected: build succeeds. `/sources` shows the app monogram, both store identifiers from `config.toml`, the freshness dot, and the config note.

- [ ] **Step 5: Commit**

```bash
git add web/src/screens/ web/src/App.tsx
git commit -m "feat(web): add the read-only Sources screen"
```

---

# Phase E — Verification

### Task 19: Full-stack verification

**Files:**
- Modify: `README.md` (Dashboard and Development sections)

**Interfaces:**
- Consumes: everything.
- Produces: a verified build and updated docs.

- [ ] **Step 1: Run the whole test suite**

```bash
make test
```

Expected: `go test ./...` passes and `vitest` passes. Record the actual output; do not claim success without reading it.

- [ ] **Step 2: Verify the clean-checkout compile invariant**

```bash
git stash -u
ls -a internal/api/static/
go build ./...
git stash pop
```

Expected: `internal/api/static/` contains only `.` `..` `.gitkeep`, and `go build ./...` still succeeds. This is the invariant `.gitkeep` exists to protect.

- [ ] **Step 3: Verify the production build and a clean tree**

```bash
make build
ls internal/api/static/
git status --short
```

Expected: `.gitkeep`, `index.html`, and `assets/` present; `git status --short` shows nothing under `internal/api/static/`.

- [ ] **Step 4: Smoke-test the real binary**

```bash
go build -o /tmp/msr . && /tmp/msr &
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:9000/
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:9000/trends
curl -s http://127.0.0.1:9000/api/source
curl -s http://127.0.0.1:9000/api/sync-status
curl -s 'http://127.0.0.1:9000/api/reviews?limit=2' | head -c 200
```

Expected: `200` for both `/` and the `/trends` deep link (proving the `go:embed` + SPA fallback path works in the real binary), JSON from both new endpoints, and a `total` field in the reviews response. Then open `http://127.0.0.1:9000/` in a browser and click through all five screens at 1280px and at 1024px, confirming the Inbox scrolls horizontally rather than crushing its panes.

- [ ] **Step 5: Update the README**

In `README.md`, replace the Dashboard section's "no build step" claim with the new reality, and update the Roadmap to drop the completed React/Vite item:

- Dashboard section: note the five screens (Overview, Inbox, Trends, Reports, Sources), that it is a React + Vite SPA embedded via `go:embed`, and that `make web` builds it.
- Development section: add `make web`, `make build`, `make test`, and the `cd web && npm run dev` proxy workflow.
- Roadmap: remove "React/Vite dashboard (current UI is server-rendered vanilla JS/HTML/CSS)".
- API table: add `GET /api/source` and `GET /api/sync-status`, and note that `/api/reviews` accepts a comma-separated `theme` list and returns `total`.

- [ ] **Step 6: Commit**

```bash
git add README.md
git commit -m "docs: describe the React dashboard, its build, and the new endpoints"
```

---

## Self-Review

**Spec coverage:** Every spec section maps to a task — §1.1→T1, §1.2→T2, §1.3→T3, §1.4→T2, §1.5→T4+T5, §1.6→T1-T5, §2.1→T6, §2.2→T6-T18, §2.3→T7, §2.4→T7+T10, §2.5→T9, §2.6 Inbox→T12-T14, Overview→T15, Trends→T16, Reports→T17, Sources→T18, §2.7→T13, §2.8→T10, §2.9→T8+T9, Verification→T19.

**Known deviations, resolved deliberately:**
- The *input* `claude-code-implementation-spec.md` §1 called for `emptyOutDir: true`. The design spec overrode this to `false` (§2.1 and its "Embed survival" rule, which agree), because `true` would delete the `.gitkeep` that keeps `//go:embed static/*` compiling on a clean checkout. This plan follows the design spec.
- The design spec §2.5 lists a "Type mix" transform, but the mock's "Type & theme mix" card renders theme bars only. Task 15 matches the mock, since the mock is the stated visual authority and adding four type bars would change the card's proportions. `labelTotals` is dimension-agnostic, so type mix costs one line if it is wanted later.

**Type consistency:** `ReviewFilter`, `reviewFilterClause`, `CountReviews`, `Options`, `SyncRunStatus`, `LatestSyncRun` are used identically across Tasks 1-5. On the frontend, `SeriesPoint`/`LabelTotal`/`StoreSplit` (T9) are consumed unchanged by `BarChart` (T11) and Overview (T15); `themeLabel`/`formatPct`/`severityBarColor` (T8) are used with the same signatures in T11, T15, T16.
