package board

import (
	"os"
	"strings"
	"testing"
)

// Task 2.7 (spec: "Interactive start opens the browser" /
// "Non-interactive start only prints"): the bind callback attempts the
// browser open only when stdout is a terminal, always prints the URL,
// and never lets the opener change the start path.

// swapTTYOpen replaces both seams, returning the recorded open URLs.
func swapTTYOpen(t *testing.T, tty bool) *[]string {
	t.Helper()
	urls := &[]string{}
	oldTTY, oldOpen := stdoutIsTTY, openBrowser
	stdoutIsTTY = func() bool { return tty }
	openBrowser = func(url string) { *urls = append(*urls, url) }
	t.Cleanup(func() { stdoutIsTTY, openBrowser = oldTTY, oldOpen })
	return urls
}

func TestInteractiveBindOpensBrowser(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	swapCapture(t, func(c call) (string, error) {
		if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
			return "https://github.com/acme/api.git", nil
		}
		return "", nil
	})
	swapServe(t, nil)
	urls := swapTTYOpen(t, true)

	code, stdout, stderr := runCapture(t, func() int {
		return cmdDashboard([]string{t.TempDir()})
	})

	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if len(*urls) != 1 || (*urls)[0] != "http://127.0.0.1:7417" {
		t.Errorf("opened = %v, want [http://127.0.0.1:7417]", *urls)
	}
	if !strings.Contains(stdout, "http://127.0.0.1:7417") {
		t.Errorf("stdout missing URL: %q", stdout)
	}
}

func TestNonInteractiveBindOnlyPrints(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	swapCapture(t, func(c call) (string, error) {
		if strings.Join(c.args, " ") == "ls-remote --get-url origin" {
			return "https://github.com/acme/api.git", nil
		}
		return "", nil
	})
	swapServe(t, nil)
	// The real stdoutIsTTY gate: runCapture redirects os.Stdout to a
	// pipe (not a character device), so no open may be attempted —
	// swapTTYOpen arms the recording seam, then the default gate is
	// restored so the real stat runs against the pipe.
	swapTTYOpen(t, false)
	stdoutIsTTY = func() bool {
		fi, err := os.Stdout.Stat()
		return err == nil && fi.Mode()&os.ModeCharDevice != 0
	}
	urls := &[]string{}
	openBrowser = func(url string) { *urls = append(*urls, url) }

	code, stdout, _ := runCapture(t, func() int {
		return cmdDashboard([]string{t.TempDir()})
	})

	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if len(*urls) != 0 {
		t.Errorf("browser opened on redirected stdout: %v", *urls)
	}
	if !strings.Contains(stdout, "http://127.0.0.1:7417") {
		t.Errorf("stdout missing URL: %q", stdout)
	}
}

// The real gate itself: a pipe is not a terminal, a character device is.
func TestStdoutIsTTYGate(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	old := os.Stdout
	os.Stdout = w
	pipeTTY := stdoutIsTTY()
	os.Stdout = old
	_ = w.Close()
	if pipeTTY {
		t.Error("pipe reported as TTY")
	}

	null, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	os.Stdout = null
	devTTY := stdoutIsTTY()
	os.Stdout = old
	if !devTTY {
		t.Error("character device not reported as TTY")
	}
}

// maybeOpenBrowser honors the gate: no call at all when not a TTY,
// exactly one when it is.
func TestMaybeOpenBrowserGate(t *testing.T) {
	urls := swapTTYOpen(t, false)
	maybeOpenBrowser("http://127.0.0.1:7417")
	if len(*urls) != 0 {
		t.Errorf("non-TTY attempted open: %v", *urls)
	}

	urls = swapTTYOpen(t, true)
	maybeOpenBrowser("http://127.0.0.1:7417")
	if len(*urls) != 1 {
		t.Errorf("TTY opens = %d, want 1", len(*urls))
	}
}
