// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"testing"
)

// mountKind is tested on a fake API of its own. DatabaseSecretsMount makes
// and reads its engine at the same path, /sys/mounts/{path}, and the
// runtime's fake answers a path from the first kind that has it. Vault has
// one mount there, whichever kind made it, so only the fake needs this: the
// live run and its replay test both kinds together.
const mountKind = "Mount"

// fakeAPIs splits a list of kinds (types.yaml, live.yaml) in two, every kind
// in exactly one: all but Mount, then Mount alone.
func fakeAPIs(t *testing.T, list []byte) (rest, mount []byte) {
	t.Helper()
	start := bytes.Index(list, []byte("\nkinds:\n"))
	at := bytes.Index(list, []byte("\n- kind: "+mountKind+"\n"))
	if start < 0 || at < start {
		t.Fatalf("no %s in the list of kinds", mountKind)
	}
	end := len(list)
	if n := bytes.Index(list[at+1:], []byte("\n- ")); n >= 0 {
		end = at + 1 + n
	}
	head := list[:start+len("\nkinds:\n")]
	rest = append(bytes.Clone(list[:at]), list[end:]...)
	mount = append(bytes.Clone(head), list[at+1:end]...)
	return rest, append(mount, '\n')
}
