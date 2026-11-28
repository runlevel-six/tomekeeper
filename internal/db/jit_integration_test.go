package db_test

import (
	"os"
	"testing"

	"github.com/runlevel-six/tomekeeper/internal/db"
	"github.com/runlevel-six/tomekeeper/internal/dbtest"
)

// JIT compilation cost more than it saved on every query a page is drawn from, so
// db.Open turns it off. This checks it actually is off on a connection the pool
// hands out — a runtime parameter that silently failed to apply would leave every
// list paying for compilation again with nothing to say so.
func TestOpenTurnsJITOff(t *testing.T) {
	url := os.Getenv(dbtest.EnvVar)
	if url == "" {
		t.Skipf("%s is not set; skipping integration test", dbtest.EnvVar)
	}

	pool, err := db.Open(t.Context(), url)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	t.Cleanup(pool.Close)

	var jit string
	if err := pool.QueryRow(t.Context(), "SHOW jit").Scan(&jit); err != nil {
		t.Fatalf("SHOW jit = %v", err)
	}
	if jit != "off" {
		t.Errorf("jit = %q on a pooled connection, want off", jit)
	}
}

// An operator who wants JIT back can say so in the URL, and that must win.
func TestOpenLeavesAnExplicitJITChoiceAlone(t *testing.T) {
	url := os.Getenv(dbtest.EnvVar)
	if url == "" {
		t.Skipf("%s is not set; skipping integration test", dbtest.EnvVar)
	}

	sep := "?"
	for _, c := range url {
		if c == '?' {
			sep = "&"
		}
	}
	pool, err := db.Open(t.Context(), url+sep+"jit=on")
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	t.Cleanup(pool.Close)

	var jit string
	if err := pool.QueryRow(t.Context(), "SHOW jit").Scan(&jit); err != nil {
		t.Fatalf("SHOW jit = %v", err)
	}
	if jit != "on" {
		t.Errorf("jit = %q with jit=on in the URL, want on", jit)
	}
}
