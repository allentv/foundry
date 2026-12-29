package cli

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/allentv/foundry/internal/execx"
)

func init() {
	register("doctor", cmdDoctor)
}

// doctorFixBin is the build-fix line for the one non-shell required file.
const doctorFixBin = "go build -o bin/foundry ./cmd/foundry or re-run install.sh"

// requiredFiles is doctor.sh's inventory with the shell artifacts dropped
// and the built binary required instead.
var requiredFiles = []string{
	"policy/CHARTER.md",
	"policy/TRUST.md",
	"gates.conf",
	"extension/index.ts",
	"dagu/triage.yaml",
	"dagu/implement.yaml",
	"dagu/review.yaml",
	"dagu/report.yaml",
	"dagu/watch.yaml",
	"dagu/rubrics/triage.md",
	"dagu/rubrics/verify.md",
	"dagu/rubrics/review.md",
	"dagu/rubrics/evaluate.md",
	"dagu/prompts/implement.md",
	"webui/dist/index.html",
	"bin/foundry",
}

// cmdDoctor ports doctor.sh plus the wrapper's trailing lines: check
// prerequisites (omp, dagu, gh + gh auth), the checkout's required files,
// the charter's machine-read section, and the trust register's Assumptions
// heading; every failure prints a fix line; then print the resolved
// checkout/config/state locations.
func cmdDoctor(args []string) int {
	root := RootDir()
	bootstrapPATH()
	if len(args) != 0 {
		return fail("doctor takes no arguments")
	}

	ok := func(msg string) { fmt.Printf("ok   : %s\n", msg) }
	bad := func(check, fix string) {
		fmt.Printf("FAIL : %s\n", check)
		fmt.Printf("       fix: %s\n", fix)
	}
	failed := false
	failCheck := func(check, fix string) {
		bad(check, fix)
		failed = true
	}

	// Scratch dir the agent steps point GH_CONFIG_DIR at (so sessions see
	// no gh login); the only thing doctor itself ever creates.
	_ = os.MkdirAll(filepath.Join(root, ".gh-empty"), 0o755)

	if p, err := exec.LookPath("omp"); err == nil {
		ok(fmt.Sprintf("omp on PATH (%s)", p))
	} else {
		failCheck("omp on PATH", "curl -fsSL https://omp.sh/install | sh")
	}
	if p, err := exec.LookPath("dagu"); err == nil {
		ok(fmt.Sprintf("dagu on PATH (%s)", p))
	} else {
		failCheck("dagu on PATH", "re-run foundry's install.sh, or install the release binary: https://docs.dagu.sh/getting-started/installation (NOT npm — it ships an incompatible v1)")
	}
	if _, err := exec.LookPath("gh"); err == nil {
		ok("gh on PATH")
		if _, err := execx.Capture(root, "gh", "auth", "status"); err == nil {
			ok("gh authenticated")
		} else {
			failCheck("gh authenticated", "gh auth login")
		}
	} else {
		failCheck("gh on PATH", "install https://cli.github.com/ then run: gh auth login")
	}

	for _, f := range requiredFiles {
		st, err := os.Stat(filepath.Join(root, f))
		if err == nil && st.Mode().IsRegular() {
			ok("exists: " + f)
			continue
		}
		if f == "bin/foundry" {
			failCheck("exists: "+f, doctorFixBin)
		} else {
			failCheck("exists: "+f, "restore from git: git checkout -- "+f)
		}
	}

	charter := filepath.Join(root, "policy/CHARTER.md")
	if st, err := os.Stat(charter); err == nil && st.Mode().IsRegular() {
		if hasHeading(charter, "## Protected paths") {
			ok("charter has '## Protected paths'")
		} else {
			failCheck("charter has '## Protected paths'", "restore the section — the gate fail-closes without it")
		}
	}

	// The trust register: heading check runs only when the file is present
	// (a missing file already failed the required-file loop above).
	trust := filepath.Join(root, "policy/TRUST.md")
	if st, err := os.Stat(trust); err == nil && st.Mode().IsRegular() {
		if hasHeading(trust, "## Assumptions") {
			ok("register has '## Assumptions'")
		} else {
			failCheck("register has '## Assumptions'", "restore from git: git checkout -- policy/TRUST.md")
		}
	}

	if v := os.Getenv("FOUNDRY_CHARTER"); v != "" {
		if st, err := os.Stat(v); err == nil && st.Mode().IsRegular() {
			ok("FOUNDRY_CHARTER readable")
		} else {
			failCheck("FOUNDRY_CHARTER="+v, "unset FOUNDRY_CHARTER or point it at policy/CHARTER.md")
		}
	} else {
		fmt.Println("note : FOUNDRY_CHARTER unset (charter gate inert outside workflows)")
	}

	fmt.Println()
	if failed {
		fmt.Println("doctor: problems found")
	} else {
		fmt.Println("doctor: all checks passed")
	}

	// The wrapper's tail, printed after doctor.sh's own result.
	fmt.Println()
	fmt.Printf("checkout: %s\n", root)
	fmt.Printf("config  : %s/foundry/gates.conf (per-target: <repo-basename>.conf)\n", configDir())
	fmt.Println("state   : <repo>-foundry/ next to each target checkout")

	if failed {
		return 1
	}
	return 0
}

// hasHeading reports whether the file contains a line starting with the
// given machine-read markdown heading.
func hasHeading(path, heading string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), heading) {
			return true
		}
	}
	return false
}
