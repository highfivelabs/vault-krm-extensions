// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"os"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/crdcheck"
	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

func TestCRDsAreValid(t *testing.T) { kindtest.ValidCRDs(t, "config/crds") }

// Every kind's sample and live spec is one the API server would accept:
// the fake and live tests run on an in-memory Kubernetes that checks no
// schema.
func TestExamplesMatchCRDs(t *testing.T) { kindtest.ValidExamples(t, Types, liveYAML, "config/crds") }

func TestPkiDefaultKeyRequiresUUID(t *testing.T) {
	crds, err := crdcheck.Load(os.DirFS("config/crds"))
	if err != nil {
		t.Fatal(err)
	}
	schema := crdcheck.Schema(crds["PkiSecretBackendKeyConfig.pki.vault.hfl.dev"], "v1alpha1")
	if schema == nil {
		t.Fatal("missing PKI key configuration CRD")
	}
	problems, err := crdcheck.Validate(schema, map[string]any{
		"apiVersion": "pki.vault.hfl.dev/v1alpha1",
		"kind":       "PkiSecretBackendKeyConfig",
		"metadata":   map[string]any{"name": "key-config", "namespace": "default"},
		"spec":       map[string]any{"pkiMountPath": "pki", "default": "key-name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		if problem.Error && problem.Field == "spec.default" {
			return
		}
	}
	t.Fatalf("default key name must be rejected, got %v", problems)
}
