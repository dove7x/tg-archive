package archive

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/iyear/tdl/archive/store"
)

func TestCSVEscape(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", "plain"},
		{"with,comma", `"with,comma"`},
		{`with"quote`, `"with""quote"`},
		{"line\nbreak", "\"line\nbreak\""},
		{"carriage\rreturn", "\"carriage\rreturn\""},
		// Tab is not a CSV delimiter, so csvEscape leaves it unquoted (TSV is a
		// separate format and never produced here).
		{"tab\tsep", "tab\tsep"},
	}
	for _, c := range cases {
		if got := csvEscape(c.in); got != c.want {
			t.Errorf("csvEscape(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func TestResolveExportLocationFor(t *testing.T) {
	// A non-UTC process local zone (desktop/server with TZ set) wins unchanged.
	ny := time.FixedZone("X", -5*3600)
	if got := resolveExportLocationFor("linux", ny, ""); got != ny {
		t.Fatalf("non-UTC local must be kept, got %v", got)
	}

	// Off Android, a UTC local really is UTC: a stale device zone must not shift
	// the export +8.
	if got := resolveExportLocationFor("linux", time.UTC, "Asia/Shanghai"); got != time.UTC {
		t.Fatalf("desktop UTC must stay UTC, got %v", got)
	}

	// Android with a discoverable device zone uses it.
	if got := resolveExportLocationFor("android", time.UTC, "Asia/Shanghai"); got.String() != "Asia/Shanghai" {
		t.Fatalf("android device zone, got %v", got)
	}

	// Android with no discoverable zone falls back to +08:00 (the app's target
	// operators): a known unix timestamp then renders +08:00 RFC3339.
	loc := resolveExportLocationFor("android", time.UTC, "")
	_, off := time.Unix(0, 0).In(loc).Zone()
	if off != 8*3600 {
		t.Fatalf("android fallback offset=%d, want +28800", off)
	}
	if got := time.Unix(0, 0).In(loc).Format(time.RFC3339); got != "1970-01-01T08:00:00+08:00" {
		t.Fatalf("android fallback timestamp=%q, want 1970-01-01T08:00:00+08:00", got)
	}

	// An unloadable device zone name degrades to the same +08:00 fallback rather
	// than panicking or silently using UTC.
	bad := resolveExportLocationFor("android", time.UTC, "Not/AZone")
	if _, off := time.Unix(0, 0).In(bad).Zone(); off != 8*3600 {
		t.Fatalf("invalid device zone offset=%d, want +28800", off)
	}
}

// The message export must stamp its date column with exportLoc (the resolved
// zone), not a hardcoded offset, so a desktop TZ change actually moves the
// exported timestamps.
func TestExportMessagesDateUsesExportLoc(t *testing.T) {
	_, s := exportTestServer(t)
	ctx := t.Context()
	base := time.Unix(1700000000, 0)
	if err := s.UpsertMessage(ctx, store.Message{ChatID: 9, MessageID: 1, SenderID: 1, Date: base, Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	src, err := BuildExportSource(ctx, s, "messages", "", "", "", 9, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := src.fetch(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || len(rows[0]) < 4 {
		t.Fatalf("rows=%v", rows)
	}
	want := time.Unix(base.Unix(), 0).In(exportLoc).Format(time.RFC3339)
	if rows[0][3] != want { // messageHeader: row_id, chat_id, message_id, date
		t.Fatalf("date column=%q, want %q", rows[0][3], want)
	}
}

func TestChatTagsExportCSV(t *testing.T) {
	w, s := exportTestServer(t)

	// chat is required.
	rec := httptest.NewRecorder()
	w.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tags/export", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing chat status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Empty archive: BOM + header so Excel opens Chinese tags correctly.
	rec = httptest.NewRecorder()
	w.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tags/export?chat=77", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Body.String(), "\xEF\xBB\xBF标签,频次,话题\n") {
		t.Fatalf("BOM/header missing: %q", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type=%q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="tags.csv"`) {
		t.Fatalf("content-disposition=%q", cd)
	}

	// A tagged message appears as a CSV row (escaped by csvEscape).
	ctx := t.Context()
	if err := s.UpsertMessage(ctx, store.Message{ChatID: 77, MessageID: 1, SenderID: 1, Date: time.Unix(100, 0), Text: "#kiki #ashley"}); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	w.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tags/export?chat=77", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "kiki") || !strings.Contains(rec.Body.String(), "ashley") {
		t.Fatalf("tag rows missing: %q", rec.Body.String())
	}
}
