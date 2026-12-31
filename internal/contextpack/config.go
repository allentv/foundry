package contextpack

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Per-target external-source configuration lives at
// <configRoot>/<owner>/<repo> — under ~/.config/foundry/context by
// default, outside every target checkout and outside the sibling state
// dir (human-owned config, machine-written state; see design D4).
//
// Format: key=value lines, '#' comments. Only endpoints and credential
// *references* are allowed — a literal credential value in the file is
// a configuration error, so foundry never stores a secret itself.
const (
	keyJiraBase     = "jira.base"
	keyJiraUser     = "jira.user"
	keyJiraTokenEnv = "jira.token_env"

	keyConfBase     = "confluence.base"
	keyConfUser     = "confluence.user"
	keyConfTokenEnv = "confluence.token_env"
)

var allowedConfigKeys = map[string]bool{
	keyJiraBase:     true,
	keyJiraUser:     true,
	keyJiraTokenEnv: true,
	keyConfBase:     true,
	keyConfUser:     true,
	keyConfTokenEnv: true,
}

// configRoot resolves the base directory holding per-target config.
func configRoot(deps Deps) string {
	if deps.ConfigRoot != "" {
		return deps.ConfigRoot
	}
	base := deps.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(deps.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, "foundry", "context")
}

// parseConfig parses key=value lines. Unknown keys and any
// credential-bearing key are rejected outright: a typo or a pasted
// token must disable external fetching loudly (warning upstream),
// never be half-honored.
func parseConfig(data []byte) (map[string]string, error) {
	out := map[string]string{}
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected key=value, got %q", i+1, line)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if isCredentialKey(k) {
			return nil, fmt.Errorf("line %d: credential values are not allowed in config — reference the environment with %s_env instead",
				i+1, k)
		}
		if !allowedConfigKeys[k] {
			return nil, fmt.Errorf("line %d: unknown key %q", i+1, k)
		}
		if v == "" {
			return nil, fmt.Errorf("line %d: empty value for %q", i+1, k)
		}
		out[k] = v
	}
	return out, nil
}

// isCredentialKey reports whether a config key looks like a literal
// secret (the keys that must never carry a value here).
func isCredentialKey(k string) bool {
	switch k {
	case "token", "secret", "password":
		return true
	}
	return strings.HasSuffix(k, ".token") ||
		strings.HasSuffix(k, ".secret") ||
		strings.HasSuffix(k, ".password")
}

// source is one resolved external source, ready to fetch under the
// operator's own credential (token resolved from the referenced env
// var at run time; empty means an unauthenticated request).
type source struct {
	kind  string // "jira" | "confluence"
	base  string
	user  string
	token string
}

// loadSources reads the per-target config and resolves the operator's
// credentials. Errors (missing/unreadable/malformed) yield no sources;
// the caller turns them into a FOUNDRY: warning and omits the whole
// external section (fail soft — external context is advisory).
func loadSources(deps Deps, slug string) ([]source, []string, error) {
	path := filepath.Join(configRoot(deps), filepath.FromSlash(slug))
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil // unconfigured: no section, no warning
		}
		return nil, nil, err
	}
	cfg, err := parseConfig(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}

	var (
		out   []source
		warns []string
		kinds = []struct{ kind, base, user, tokenEnv string }{
			{"jira", cfg[keyJiraBase], cfg[keyJiraUser], cfg[keyJiraTokenEnv]},
			{"confluence", cfg[keyConfBase], cfg[keyConfUser], cfg[keyConfTokenEnv]},
		}
	)
	for _, k := range kinds {
		if k.base == "" {
			continue
		}
		// A base URL may never embed credentials: url.Error would
		// echo userinfo into FOUNDRY warnings (spec: credential
		// material never appears in output).
		u, err := url.Parse(k.base)
		if err != nil || u.Host == "" {
			return nil, nil, fmt.Errorf("%s.base is not a valid URL: %q", k.kind, k.base)
		}
		if u.User != nil {
			return nil, nil, fmt.Errorf("%s.base must not embed credentials — use %s.token_env", k.kind, k.kind)
		}
		token := ""
		if k.tokenEnv != "" {
			token = deps.Getenv(k.tokenEnv)
			if token == "" {
				warns = append(warns, fmt.Sprintf(
					"FOUNDRY: context: %s: credential environment variable %s is not set — source skipped",
					k.kind, k.tokenEnv))
				continue
			}
		}
		out = append(out, source{kind: k.kind, base: strings.TrimRight(k.base, "/"),
			user: k.user, token: token})
	}
	return out, warns, nil
}
