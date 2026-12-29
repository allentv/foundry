package dispatch

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/allentv/foundry/internal/journal"
)

// Task 3.2: a panicking shard is recovered at the worker boundary into
// a structured exit reason {target, phase, error}; sibling shards
// complete unaffected (design D5 let-it-crash, no process death).
func TestPoolIsolatesPanickingShard(t *testing.T) {
	targets := []string{"/t/a", "/t/b", "/t/c"}
	var mu sync.Mutex
	completed := map[string]bool{}

	outcomes := runPool(targets, 3, func(s *shardState) {
		mu.Lock()
		defer mu.Unlock()
		completed[s.target] = true
		if s.target == "/t/b" {
			s.phase = "fetch"
			panic("simulated gh blowup")
		}
		s.phase = "done"
	})

	if len(outcomes) != 3 {
		t.Fatalf("outcomes = %d, want 3", len(outcomes))
	}
	for i, want := range []string{"/t/a", "/t/b", "/t/c"} {
		if outcomes[i].Target != want {
			t.Errorf("outcome %d target = %s, want %s (target order preserved)", i, outcomes[i].Target, want)
		}
	}
	if !completed["/t/a"] || !completed["/t/c"] {
		t.Errorf("siblings did not complete: %v", completed)
	}
	b := outcomes[1]
	if b.Err == "" || !strings.Contains(b.Err, "panic: simulated gh blowup") {
		t.Errorf("shard b err = %q, want the panic as a structured reason", b.Err)
	}
	if b.Phase != "fetch" {
		t.Errorf("shard b phase = %q, want the phase it died in (fetch)", b.Phase)
	}
	if outcomes[0].Err != "" || outcomes[2].Err != "" {
		t.Errorf("healthy shards reported errors: %q %q", outcomes[0].Err, outcomes[2].Err)
	}
}

// Task 3.2: double delivery converges to one effect under the worker
// pool — two shards racing the same source event produce exactly one
// journal entry, one inbox message, and one spawn (concurrency-safe
// through the race detector).
func TestPoolDoubleDeliveryConverges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := t.TempDir()
		starts := swapStart(t, nil)
		msg := journal.Message{EventID: "comment:https://x/race", Kind: "comment",
			Payload: []byte(`{"excerpt":"hi"}`)}
		argv := []string{"review", target, "1"}

		outcomes := runPool([]string{target, target}, 2, func(s *shardState) {
			spawned, err := writeAheadSpawn(target, "9", msg, argv)
			if err != nil {
				s.err = err
				return
			}
			if spawned {
				s.spawned++
			}
		})
		for _, o := range outcomes {
			if o.Err != "" {
				t.Fatalf("shard failed: %+v", o)
			}
		}
		total := outcomes[0].Spawned + outcomes[1].Spawned
		if total != 1 {
			t.Errorf("summed spawned = %d, want exactly 1", total)
		}
		if len(*starts) != 1 {
			t.Errorf("start calls = %d, want 1", len(*starts))
		}

		entries := journalEntries(t, target, "9")
		if len(entries) != 1 {
			t.Errorf("journal entries = %d, want 1", len(entries))
		}
		if live := inboxLive(t, target, "9"); len(live) != 1 {
			t.Errorf("inbox live = %d, want 1", len(live))
		}
	})
}
