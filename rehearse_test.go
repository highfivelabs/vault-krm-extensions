// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// Every kind's live steps against the runtime's fake API: the kinds in
// hack/live/live.yaml with their live specs, the rest with their samples,
// replayed from hack/fake/cassettes (KRM_FAKE_RECORD=1 records them again).
// A full request and response example of every kind; nothing about the real
// API. How it works: krm-rest-runtime docs/live.md "Rehearsal".
func TestEveryKindRehearsal(t *testing.T) {
	if os.Getenv(kindtest.EnvFakeRecord) != "1" {
		kindtest.Rehearse(t, Types, Vendor, Hooks, liveYAML)
		return
	}
	// Recorded in two passes (fakeAPIs), replayed in one. Each pass empties
	// the directory it writes, so the second's is kept beside and its kinds moved in.
	types, ownTypes := fakeAPIs(t, Types)
	live, ownLive := fakeAPIs(t, liveYAML)
	kindtest.Rehearse(t, types, Vendor, Hooks, live)
	dir := t.TempDir()
	t.Setenv(kindtest.EnvLiveCassettes, dir)
	kindtest.Rehearse(t, ownTypes, Vendor, Hooks, ownLive)
	recorded, err := filepath.Glob(filepath.Join(dir, "[^_]*.json"))
	if err != nil || len(recorded) != len(ownFake) {
		t.Fatalf("recorded %d kinds on their own fake, want %d (%v)", len(recorded), len(ownFake), err)
	}
	for _, from := range recorded {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(filepath.FromSlash(kindtest.FakeCassetteDir), filepath.Base(from)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
