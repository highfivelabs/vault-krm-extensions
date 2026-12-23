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
		kindtest.Rehearse(t, Types, Vendor, nil, liveYAML)
		return
	}
	// Recorded in two passes (fakeAPIs), replayed in one. Each pass empties
	// the directory it writes, so Mount's is kept beside and moved in.
	types, mountTypes := fakeAPIs(t, Types)
	live, mountLive := fakeAPIs(t, liveYAML)
	kindtest.Rehearse(t, types, Vendor, nil, live)
	dir := t.TempDir()
	t.Setenv(kindtest.EnvLiveCassettes, dir)
	kindtest.Rehearse(t, mountTypes, Vendor, nil, mountLive)
	const name = "Mount.mount.vault.hfl.dev.json"
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.FromSlash(kindtest.FakeCassetteDir), name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
