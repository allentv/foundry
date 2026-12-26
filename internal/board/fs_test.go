package board

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Task 4.1 — the listing marks checkouts, derives slugs read-only, and
// keeps plain folders slug-less; dirs come first in name order.
func TestFSListingMarksCheckoutsAndSlugs(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "repo", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	swapCapture(t, func(c call) (string, error) {
		if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
			return "git@github.com:acme/api.git", nil
		}
		return "", nil
	})
	s := newTargetServer()

	rr := postAction(s, http.MethodGet, fsRoute+"?path="+url.QueryEscape(root), "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rr.Code, rr.Body.String())
	}
	payload := decodeBody(t, rr)
	if payload["path"] != root {
		t.Errorf("path = %v, want %q", payload["path"], root)
	}
	entries := payload["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("entries = %v, want 2", entries)
	}
	byName := map[string]map[string]any{}
	for _, raw := range entries {
		e := raw.(map[string]any)
		byName[e["name"].(string)] = e
	}
	if repo := byName["repo"]; repo == nil || repo["checkout"] != true ||
		repo["slug"] != "acme/api" {
		t.Errorf("repo entry = %v, want checkout with slug acme/api", repo)
	}
	if notes := byName["notes"]; notes == nil || notes["checkout"] != false ||
		notes["slug"] != nil {
		t.Errorf("notes entry = %v, want a plain folder with null slug", notes)
	}
	if first := entries[0].(map[string]any)["name"].(string); first != "notes" {
		t.Errorf("first entry = %q, want name-sorted dirs (notes)", first)
	}
}

// Task 4.1 — a checkout without a usable origin yields slug: null; a
// worktree-style .git file still counts as a checkout.
func TestFSSlugNullWithoutOrigin(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "wt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "wt", ".git"),
		[]byte("gitdir: /elsewhere"), 0o644); err != nil {
		t.Fatal(err)
	}
	swapCapture(t, func(c call) (string, error) { return "origin", nil })
	s := newTargetServer()

	rr := postAction(s, http.MethodGet, fsRoute+"?path="+url.QueryEscape(root), "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	payload := decodeBody(t, rr)
	entry := payload["entries"].([]any)[0].(map[string]any)
	if entry["checkout"] != true {
		t.Errorf("checkout = %v, want true for a .git file", entry["checkout"])
	}
	if entry["slug"] != nil {
		t.Errorf("slug = %v, want null without an origin remote", entry["slug"])
	}
}

// Task 4.1 — entry names reach the client as data: markup is JSON-
// escaped in the raw body and decodes back to the literal name.
func TestFSEntryNamesAreEscapedData(t *testing.T) {
	root := t.TempDir()
	evil := `<img onerror=alert(1)>`
	if err := os.Mkdir(filepath.Join(root, evil), 0o755); err != nil {
		t.Fatal(err)
	}
	swapCapture(t, nil)
	s := newTargetServer()

	rr := postAction(s, http.MethodGet, fsRoute+"?path="+url.QueryEscape(root), "")
	body := rr.Body.String()
	if strings.Contains(body, "<img") {
		t.Errorf("raw body carries live markup: %s", body)
	}
	payload := decodeBody(t, rr)
	entry := payload["entries"].([]any)[0].(map[string]any)
	if entry["name"] != evil {
		t.Errorf("name = %v, want the literal %q", entry["name"], evil)
	}
}

// Task 4.1 — refusal codes: no path starts at home, relative paths are
// 400, missing/non-directories 404, non-GET 405.
func TestFSListingRefusals(t *testing.T) {
	swapCapture(t, nil)
	s := newTargetServer()

	// No path → the server's home.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	rr := postAction(s, http.MethodGet, fsRoute, "")
	if rr.Code != http.StatusOK || decodeBody(t, rr)["path"] != home {
		t.Errorf("home listing: status %d path %v, want 200 %q",
			rr.Code, decodeBody(t, rr)["path"], home)
	}

	for _, tc := range []struct {
		name   string
		query  string
		status int
	}{
		{"relative", "path=relative/dir", http.StatusBadRequest},
		{"missing", "path=/nonexistent-onboard-dir", http.StatusNotFound},
		{"not a directory", "path=/dev/null", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := postAction(s, http.MethodGet, fsRoute+"?"+tc.query, "")
			if rr.Code != tc.status {
				t.Errorf("status = %d, want %d; body %s",
					rr.Code, tc.status, rr.Body.String())
			}
		})
	}

	rr = postAction(s, http.MethodPost, fsRoute, `{}`)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want 405", rr.Code)
	}
}

// Task 4.1 — the entry cap flags truncation instead of silently cutting.
func TestFSCapFlagsTruncation(t *testing.T) {
	root := t.TempDir()
	for i := range fsEntryCap + 2 {
		if err := os.WriteFile(filepath.Join(root, "f"+strconv.Itoa(i)),
			nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	swapCapture(t, nil)
	s := newTargetServer()

	rr := postAction(s, http.MethodGet, fsRoute+"?path="+url.QueryEscape(root), "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	payload := decodeBody(t, rr)
	if payload["truncated"] != true {
		t.Errorf("truncated = %v, want true", payload["truncated"])
	}
	if got := len(payload["entries"].([]any)); got != fsEntryCap {
		t.Errorf("entries = %d, want %d", got, fsEntryCap)
	}
	if payload["total"] != float64(fsEntryCap+2) {
		t.Errorf("total = %v, want %d", payload["total"], fsEntryCap+2)
	}
}

// F59 — offset pages a large listing: total counts every entry before
// the window, ordering (dirs first) spans page boundaries, pages past
// the end are empty rather than an error, and malformed offsets are 400.
func TestFSListingOffsetPaging(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "zzz-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		if err := os.WriteFile(filepath.Join(root, "f"+strconv.Itoa(i)),
			nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	swapCapture(t, nil)
	s := newTargetServer()

	// First page: the directory sorts before the files, total = all 7.
	rr := postAction(s, http.MethodGet, fsRoute+"?path="+url.QueryEscape(root), "")
	payload := decodeBody(t, rr)
	if payload["total"] != float64(7) {
		t.Errorf("total = %v, want 7", payload["total"])
	}
	entries := payload["entries"].([]any)
	if len(entries) != 7 || entries[0].(map[string]any)["name"] != "zzz-dir" {
		t.Errorf("entries = %v, want all 7 with zzz-dir first", entries)
	}

	// Second page continues the same ordering without repeating entries.
	rr = postAction(s, http.MethodGet,
		fsRoute+"?path="+url.QueryEscape(root)+"&offset=1", "")
	payload = decodeBody(t, rr)
	if payload["total"] != float64(7) {
		t.Errorf("paged total = %v, want 7", payload["total"])
	}
	entries = payload["entries"].([]any)
	if len(entries) != 6 || entries[0].(map[string]any)["name"] != "f0" {
		t.Errorf("paged entries = %v, want the 6 files starting at f0", entries)
	}
	if payload["truncated"] != false {
		t.Errorf("truncated = %v, want false once all entries are shown",
			payload["truncated"])
	}

	// Reading past the end is an empty page, not an error.
	rr = postAction(s, http.MethodGet,
		fsRoute+"?path="+url.QueryEscape(root)+"&offset=50", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("offset past end: status = %d, want 200", rr.Code)
	}
	payload = decodeBody(t, rr)
	if got := len(payload["entries"].([]any)); got != 0 || payload["total"] != float64(7) {
		t.Errorf("past-end page: %d entries total %v, want 0 entries total 7",
			got, payload["total"])
	}

	// Malformed offsets refuse with the listing's 400.
	for _, raw := range []string{"-1", "abc"} {
		rr = postAction(s, http.MethodGet,
			fsRoute+"?path="+url.QueryEscape(root)+"&offset="+raw, "")
		if rr.Code != http.StatusBadRequest {
			t.Errorf("offset %q: status = %d, want 400", raw, rr.Code)
		}
	}
}
