// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
)

func TestPolicyDocumentIsSentAsVaultStoresIt(t *testing.T) {
	for in, want := range map[string]string{
		"{\n  \"Version\": \"2012-10-17\",\n  \"Statement\": []\n}\n": `{"Version":"2012-10-17","Statement":[]}`,
		`{"b":1,"a":2}`: `{"b":1,"a":2}`, // the order stays
		"not json {":    "not json {",
	} {
		body := map[string]any{"policy_document": in}
		for _, h := range Hooks["AwsSecretBackendRole"] {
			if err := h(t.Context(), nil, nil, nil, body); err != nil {
				t.Fatal(err)
			}
		}
		if body["policy_document"] != want {
			t.Errorf("%q became %q, want %q", in, body["policy_document"], want)
		}
	}
}

// A hook is found by its kind's name: one for a kind that is not there
// would never run.
func TestHooksNameKinds(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, k := range types.Kinds {
		kinds[k.Kind] = true
	}
	for name := range Hooks {
		if !kinds[name] {
			t.Errorf("Hooks names %s, which types.yaml does not have", name)
		}
	}
}
