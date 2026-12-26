package board

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/allentv/foundry/internal/registry"
)

// fsRoute is the read-only directory-listing endpoint the onboarding
// picker navigates (spec: "Directory listing for the path picker"):
// filesystem reads only, no mutation, no spawn. It is never a source
// of target choices or board data — that stays on the board payload's
// targets key.
const fsRoute = "/api/board/fs"

// fsEntryCap bounds one listing so a pathological directory cannot
// stall a request; the response flags the cut.
const fsEntryCap = 500

// wireFSEntry is one directory entry: name as data (never markup),
// whether it is a directory, whether it is a git checkout (.git present
// as a directory or file), and — for checkouts — the slug derived
// read-only from the origin remote (null when none is derivable).
type wireFSEntry struct {
	Name     string  `json:"name"`
	Dir      bool    `json:"dir"`
	Checkout bool    `json:"checkout"`
	Slug     *string `json:"slug"`
}

// wireFS is the listing payload; `path` echoes the resolved directory
// (the picker's current position), `total` the entry count before the
// offset/cap window (the picker's true size for paged reads).
type wireFS struct {
	Path      string        `json:"path"`
	Truncated bool          `json:"truncated"`
	Total     int           `json:"total"`
	Entries   []wireFSEntry `json:"entries"`
}

// handleFS serves GET /api/board/fs?path=… — no path starts at the
// server's home. Malformed (non-absolute) paths answer 400, missing or
// non-directory paths 404.
func (s *server) handleFS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeRefusal(w, http.StatusMethodNotAllowed, "the listing accepts GET only")
		return
	}
	dir := r.URL.Query().Get("path")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			writeRefusal(w, http.StatusInternalServerError,
				"cannot resolve the home directory")
			return
		}
		dir = home
	}
	if !filepath.IsAbs(dir) {
		writeRefusal(w, http.StatusBadRequest, "path must be absolute: "+dir)
		return
	}
	dir = filepath.Clean(dir)
	// offset pages a large listing: entries [offset, offset+cap).
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeRefusal(w, http.StatusBadRequest,
				"offset must be a non-negative integer: "+raw)
			return
		}
		offset = n
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		writeRefusal(w, http.StatusNotFound, "not a directory: "+dir)
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeRefusal(w, http.StatusNotFound, "cannot read directory: "+dir)
		return
	}
	// Directories first, then files, each group in ReadDir's name order —
	// the full ordering is fixed before paging so a page boundary never
	// changes which entries exist or how they sort.
	ordered := make([]os.DirEntry, 0, len(entries))
	for _, wantDir := range []bool{true, false} {
		for _, e := range entries {
			if e.IsDir() != wantDir {
				continue
			}
			ordered = append(ordered, e)
		}
	}
	if offset > len(ordered) {
		offset = len(ordered)
	}
	page := ordered[offset:]
	truncated := len(page) > fsEntryCap
	if truncated {
		page = page[:fsEntryCap]
	}
	out := wireFS{
		Path:      dir,
		Truncated: truncated,
		Total:     len(ordered),
		Entries:   make([]wireFSEntry, 0, len(page)),
	}
	for _, e := range page {
		out.Entries = append(out.Entries, s.fsEntry(dir, e))
	}
	writeJSON(w, http.StatusOK, out)
}

// fsEntry shapes one entry; checkout detection is a single Stat on
// .git (no subprocess), the slug at most one read-only git call.
func (s *server) fsEntry(parent string, e os.DirEntry) wireFSEntry {
	entry := wireFSEntry{Name: e.Name(), Dir: e.IsDir()}
	if !e.IsDir() {
		return entry
	}
	full := filepath.Join(parent, e.Name())
	if _, err := os.Stat(filepath.Join(full, ".git")); err != nil {
		return entry
	}
	entry.Checkout = true
	if slug, err := registry.Slug(full); err == nil {
		entry.Slug = &slug
	}
	return entry
}
