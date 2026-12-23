// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// Every kind moves from one cluster to another, and back, on the fake API
// without a write (docs/relocation.md in krm-rest-runtime): fenced,
// released, adopted observed, then managed.
func TestRelocation(t *testing.T) {
	rest, own := fakeAPIs(t, sampledByNewNames(Types))
	kindtest.Relocation(t, rest, Vendor, Hooks, nil)
	kindtest.Relocation(t, own, Vendor, Hooks, nil)
}
