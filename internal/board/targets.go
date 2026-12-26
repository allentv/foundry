package board

import (
	"fmt"
	"os"

	"github.com/allentv/foundry/internal/registry"
)

// regStamp identifies the registry file version the live target set
// was last resolved from; a changed modtime/size means an accepted
// target action (or a terminal `target add|remove`) rewrote it.
type regStamp struct {
	valid bool
	mod   int64
	size  int64
}

// stampRegistry reads the registry's current version.
func stampRegistry() regStamp {
	st, err := os.Stat(registry.Path())
	if err != nil {
		return regStamp{}
	}
	return regStamp{valid: true, mod: st.ModTime().UnixNano(), size: st.Size()}
}

// targetsSnapshot returns the current target set for read paths
// (board projection, slug→dir mapping). The underlying array is never
// mutated in place — refreshTargets swaps in a fresh one — so handing
// out the header is safe.
func (s *server) targetsSnapshot() []Target {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.targets
}

// refreshTargets re-resolves the live target set from the registry
// when the file changed — force=true adopts it unconditionally (the
// sync target verbs call it right after their CLI run rewrote the
// file, where the mtime tick may not have advanced yet). A missing,
// empty, or fully stale registry keeps the current set: a torn or
// half-removed read must never drop the targets the board is serving
// (design decision D2). Added lines are resolved (guards + slug);
// unchanged lines keep their existing Target.
func (s *server) refreshTargets(force bool) {
	stamp := stampRegistry()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && stamp == s.regStamp {
		return
	}
	s.regStamp = stamp
	lines := registry.Read()
	if len(lines) == 0 {
		return
	}
	usable := usableTargets(lines)
	if len(usable) == 0 {
		return
	}
	old := make(map[string]Target, len(s.targets))
	for _, t := range s.targets {
		old[t.Dir] = t
	}
	next := make([]Target, 0, len(usable))
	for _, dir := range usable {
		if t, ok := old[dir]; ok {
			next = append(next, t)
			continue
		}
		slug, err := registry.Slug(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "allentv-foundry: skipping stale target: %s\n", dir)
			continue
		}
		next = append(next, Target{Dir: dir, Repo: slug})
	}
	s.targets = next
}
