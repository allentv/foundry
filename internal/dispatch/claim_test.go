package dispatch

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/allentv/foundry/internal/execx"
)

// gitRun runs git through the default execx seam (the real binary) and
// fails the test on error.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := execx.Capture(dir, "git", args...)
	if err != nil {
		t.Fatalf("git %s (dir=%q): %v", strings.Join(args, " "), dir, err)
	}
	return out
}

// treeSnap captures everything a claim must never change about the target
// checkout: the path set and file digests outside .git, plus git status,
// git diff HEAD, and the local git config list.
type treeSnap struct {
	paths  string
	hashes string
	status string
	diff   string
	config string
}

func snapTree(t *testing.T, target string) treeSnap {
	t.Helper()
	var paths []string
	var hashes strings.Builder
	err := filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(target, p)
		if relErr != nil {
			return relErr
		}
		if rel == ".git" && d.IsDir() {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		paths = append(paths, rel)
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&hashes, "%s %x\n", rel, sum)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", target, err)
	}
	return treeSnap{
		paths:  strings.Join(paths, "\n"),
		hashes: hashes.String(),
		status: gitRun(t, target, "status", "--porcelain"),
		diff:   gitRun(t, target, "diff", "HEAD"),
		config: gitRun(t, target, "config", "--local", "--list"),
	}
}

// newClone creates a source repo with one commit and clones it into
// <tmp>/repo, returning the target path and the committed tip SHA.
func newClone(t *testing.T) (target, sha string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "src")
	target = filepath.Join(root, "repo")
	gitRun(t, root, "init", "-b", "main", src)
	gitRun(t, src, "config", "user.email", "test@example.com")
	gitRun(t, src, "config", "user.name", "Tester")
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, src, "add", "hello.txt")
	gitRun(t, src, "commit", "-m", "init")
	sha = gitRun(t, src, "rev-parse", "HEAD")
	gitRun(t, root, "clone", src, target)
	return target, sha
}

func setClaimEnv(t *testing.T, target, issue string) {
	t.Setenv("TARGET_REPO", target)
	t.Setenv("ISSUE", issue)
	t.Setenv("FOUNDRY_BASE", "") // default base: main
}

// Task 1.3 / spec: work-claims — real git through the default seam. The
// target working tree must be byte-identical after a claim (path set +
// git status + git diff HEAD digests + local config), the sibling state
// and lease file must exist, resume exits 0 untouched, and a branch whose
// worktree vanished is refused.
func TestClaimLifecycleLeavesTargetUntouched(t *testing.T) {
	target, sha := newClone(t)
	setClaimEnv(t, target, "42")

	state := target + "-foundry"
	wt := filepath.Join(state, "worktrees", "job-42")
	baseFile := filepath.Join(state, "jobs", "42.base")

	before := snapTree(t, target)

	t.Run("fresh issue claimed", func(t *testing.T) {
		out, code := runCmd(t, "claim")
		if code != 0 {
			t.Fatalf("exit = %d, stdout = %q", code, out)
		}
		want := regexp.MustCompile(`(?m)^FOUNDRY: claimed #42 at ` +
			regexp.QuoteMeta(sha) + ` -> ` + regexp.QuoteMeta(wt) + `$`)
		if !want.MatchString(out) {
			t.Errorf("stdout = %q, want a claimed line for %s -> %s", out, sha, wt)
		}
		if got := gitRun(t, wt, "rev-parse", "--abbrev-ref", "HEAD"); got != "foundry/issue-42" {
			t.Errorf("worktree branch = %q, want foundry/issue-42", got)
		}
		if got := gitRun(t, wt, "rev-parse", "HEAD"); got != sha {
			t.Errorf("worktree HEAD = %q, want fetched tip %q", got, sha)
		}
		data, err := os.ReadFile(baseFile)
		if err != nil {
			t.Fatalf("lease file: %v", err)
		}
		if string(data) != sha+"\n" {
			t.Errorf("lease file = %q, want %q", data, sha+"\n")
		}
	})

	t.Run("target working tree byte-identical", func(t *testing.T) {
		after := snapTree(t, target)
		if after.paths != before.paths {
			t.Errorf("path set changed:\nbefore: %q\nafter:  %q", before.paths, after.paths)
		}
		if after.hashes != before.hashes {
			t.Errorf("file digests changed:\nbefore: %q\nafter:  %q", before.hashes, after.hashes)
		}
		if after.status != before.status {
			t.Errorf("git status changed:\nbefore: %q\nafter:  %q", before.status, after.status)
		}
		if after.diff != before.diff {
			t.Errorf("git diff HEAD changed:\nbefore: %q\nafter:  %q", before.diff, after.diff)
		}
		if after.config != before.config {
			t.Errorf("local config changed:\nbefore: %q\nafter:  %q", before.config, after.config)
		}
		for _, line := range strings.Split(after.config, "\n") {
			key := line
			if i := strings.Index(line, "="); i >= 0 {
				key = line[:i]
			}
			if strings.Contains(key, "foundry") {
				t.Errorf("foundry key appeared in local config: %s", line)
			}
		}
	})

	t.Run("resume after interrupted run", func(t *testing.T) {
		out, code := runCmd(t, "claim")
		if code != 0 {
			t.Fatalf("exit = %d, want 0", code)
		}
		want := "FOUNDRY: resumed claim foundry/issue-42 (worktree " + wt + ")\n"
		if out != want {
			t.Errorf("stdout = %q, want %q", out, want)
		}
		after := snapTree(t, target)
		if after != before {
			t.Errorf("resume modified the target:\nbefore: %+v\nafter:  %+v", before, after)
		}
		data, err := os.ReadFile(baseFile)
		if err != nil {
			t.Fatalf("lease file: %v", err)
		}
		if string(data) != sha+"\n" {
			t.Errorf("lease file after resume = %q, want %q", data, sha+"\n")
		}
	})

	t.Run("branch without worktree refuses", func(t *testing.T) {
		if err := os.RemoveAll(wt); err != nil {
			t.Fatal(err)
		}
		out, code := runCmd(t, "claim")
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		want := "FOUNDRY: branch foundry/issue-42 exists but " + wt +
			" is missing — inspect #42 before re-claiming.\n"
		if out != want {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	})
}

// Spec: work-claims, "Non-repository target is rejected" — clear error,
// non-zero exit, and no state directory created.
func TestClaimRejectsNonRepositoryTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "plain-dir")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	setClaimEnv(t, target, "7")

	out, code := runCmd(t, "claim")
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	want := "FOUNDRY: " + target + " is not a git repository\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if _, err := os.Stat(target + "-foundry"); !os.IsNotExist(err) {
		t.Errorf("state directory was created for a non-repository target: %v", err)
	}
}
