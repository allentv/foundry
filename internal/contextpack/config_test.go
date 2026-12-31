package contextpack

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseConfigValid(t *testing.T) {
	data := `# per-target context sources

  # indented comment is still a comment
jira.base = https://jira.example.com
jira.user=alice@example.com
jira.token_env = JIRA_TOKEN
confluence.base=https://wiki.example.com
confluence.user=bob@example.com
confluence.token_env=CONF_TOKEN
`
	got, err := parseConfig([]byte(data))
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	want := map[string]string{
		keyJiraBase:     "https://jira.example.com",
		keyJiraUser:     "alice@example.com",
		keyJiraTokenEnv: "JIRA_TOKEN",
		keyConfBase:     "https://wiki.example.com",
		keyConfUser:     "bob@example.com",
		keyConfTokenEnv: "CONF_TOKEN",
	}
	if len(got) != len(want) {
		t.Fatalf("parseConfig keys: got %d (%v), want %d", len(got), got, len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("parseConfig[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseConfigRejects(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string // substring the error must contain
	}{
		{"unknown key names the key", "jira.bse=https://jira.example.com", `unknown key "jira.bse"`},
		{"pasted jira token", "jira.token=abc", "token_env"},
		{"bare token", "token=abc", "token_env"},
		{"bare password", "password=abc", "password_env"},
		{"secret suffix", "confluence.secret=abc", "confluence.secret_env"},
		{"password suffix", "jira.password=abc", "jira.password_env"},
		{"empty value", "jira.base=", `empty value for "jira.base"`},
		{"line without equals", "jira.base", "expected key=value"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseConfig([]byte(tc.line + "\n"))
			if err == nil {
				t.Fatalf("parseConfig(%q): want error containing %q, got nil (map %v)", tc.line, tc.want, got)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("parseConfig(%q) error = %q, want it to contain %q", tc.line, err, tc.want)
			}
			if got != nil {
				t.Errorf("parseConfig(%q) map = %v, want nil on error", tc.line, got)
			}
		})
	}
}

func TestIsCredentialKey(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{"token", true},
		{"secret", true},
		{"password", true},
		{"jira.token", true},
		{"confluence.secret", true},
		{"db.password", true},
		{"token_env", false},
		{"jira.token_env", false},
		{"jira.base", false},
		{"username", false},
	}
	for _, tc := range tests {
		if got := isCredentialKey(tc.key); got != tc.want {
			t.Errorf("isCredentialKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestConfigRoot(t *testing.T) {
	tests := []struct {
		name string
		deps Deps
		want string
	}{
		{
			name: "explicit Deps.ConfigRoot wins",
			deps: Deps{
				ConfigRoot: "/explicit",
				Getenv:     func(string) string { return "/ignored" },
			},
			want: "/explicit",
		},
		{
			name: "XDG_CONFIG_HOME/foundry/context",
			deps: Deps{Getenv: func(k string) string {
				if k == "XDG_CONFIG_HOME" {
					return "/xdg"
				}
				return ""
			}},
			want: filepath.Join("/xdg", "foundry", "context"),
		},
		{
			name: "HOME/.config/foundry/context fallback",
			deps: Deps{Getenv: func(k string) string {
				if k == "HOME" {
					return "/home/al"
				}
				return ""
			}},
			want: filepath.Join("/home/al", ".config", "foundry", "context"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := configRoot(tc.deps); got != tc.want {
				t.Errorf("configRoot = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLoadSourcesMissingConfigFile(t *testing.T) {
	deps := Deps{
		ConfigRoot: t.TempDir(), // no owner/repo file exists
		Getenv:     func(string) string { return "" },
	}
	srcs, warns, err := loadSources(deps, "acme/repo")
	if err != nil {
		t.Fatalf("loadSources: unconfigured must be silent, got error %v", err)
	}
	if srcs != nil {
		t.Errorf("sources = %v, want nil (unconfigured)", srcs)
	}
	if warns != nil {
		t.Errorf("warnings = %v, want nil (unconfigured)", warns)
	}
}

func TestLoadSourcesUnsetTokenEnvDropsSource(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "acme"))
	mustWrite(t, filepath.Join(root, "acme", "repo"),
		"jira.base=https://jira.example.com\n"+
			"jira.user=alice@example.com\n"+
			"jira.token_env=JIRA_API_TOKEN\n")
	deps := Deps{ConfigRoot: root, Getenv: func(string) string { return "" }}

	srcs, warns, err := loadSources(deps, "acme/repo")
	if err != nil {
		t.Fatalf("loadSources: %v", err)
	}
	if len(srcs) != 0 {
		t.Errorf("sources = %v, want none (token env unset drops the source)", srcs)
	}
	if len(warns) != 1 {
		t.Fatalf("warnings = %v, want exactly one", warns)
	}
	if !strings.Contains(warns[0], "JIRA_API_TOKEN") {
		t.Errorf("warning %q must name the unset env var JIRA_API_TOKEN", warns[0])
	}
	if !strings.HasPrefix(warns[0], "FOUNDRY:") {
		t.Errorf("warning %q must start with FOUNDRY:", warns[0])
	}
}

func TestLoadSourcesResolvesBothSources(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "acme"))
	mustWrite(t, filepath.Join(root, "acme", "repo"),
		"jira.base=https://jira.example.com/\n"+
			"jira.user=alice@example.com\n"+
			"jira.token_env=JIRA_API_TOKEN\n"+
			"confluence.base=https://wiki.example.com\n"+
			"confluence.user=bob@example.com\n"+
			"confluence.token_env=CONF_API_TOKEN\n")
	env := map[string]string{
		"JIRA_API_TOKEN": "jira-tok-value",
		"CONF_API_TOKEN": "conf-tok-value",
	}
	deps := Deps{ConfigRoot: root, Getenv: func(k string) string { return env[k] }}

	srcs, warns, err := loadSources(deps, "acme/repo")
	if err != nil {
		t.Fatalf("loadSources: %v", err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v, want none when both tokens resolve", warns)
	}
	if len(srcs) != 2 {
		t.Fatalf("sources = %v, want jira and confluence", srcs)
	}
	want := []source{
		{kind: "jira", base: "https://jira.example.com", user: "alice@example.com", token: "jira-tok-value"},
		{kind: "confluence", base: "https://wiki.example.com", user: "bob@example.com", token: "conf-tok-value"},
	}
	for i, w := range want {
		got := srcs[i]
		if got.kind != w.kind || got.base != w.base || got.user != w.user || got.token != w.token {
			t.Errorf("source[%d] = {kind:%s base:%s user:%s token:%q}, want {kind:%s base:%s user:%s token:%q}",
				i, got.kind, got.base, got.user, got.token, w.kind, w.base, w.user, w.token)
		}
	}
}
