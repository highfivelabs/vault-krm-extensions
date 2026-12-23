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
	spec := map[string]any{"pkiMountPath": "pki", "default": "key-name"}
	if !specRejected(t, "PkiSecretBackendKeyConfig", "pki.vault.hfl.dev", spec, "spec.default") {
		t.Fatal("default key name must be rejected")
	}
}

// Vault reads a duration back in Go's long form; another spelling never matches.
func TestKVMetadataDurationRequiresReadbackForm(t *testing.T) {
	for value, rejected := range map[string]bool{
		"0s": false, "30s": false, "5m0s": false, "1h0m0s": false, "24h0m30s": false,
		"24h": true, "30m": true, "90s": true, "1h": true, "0h0m1s": true,
	} {
		spec := map[string]any{"kvV2MountPath": "kv", "path": "app", "delete_version_after": value}
		if got := specRejected(t, "KvSecretV2Metadata", "kv.vault.hfl.dev", spec, "spec.delete_version_after"); got != rejected {
			t.Errorf("%q: rejected = %v, want %v", value, got, rejected)
		}
	}
}

func TestCertCRLRequiresList(t *testing.T) {
	spec := map[string]any{"certMountPath": "cert", "name": "revoked"}
	if !specRejected(t, "CertAuthBackendCrl", "cert.vault.hfl.dev", spec, "spec") {
		t.Fatal("an object without a list must be rejected")
	}
	spec["secretRefs"] = map[string]any{"crl": map[string]any{"name": "list", "key": "crl"}}
	if specRejected(t, "CertAuthBackendCrl", "cert.vault.hfl.dev", spec, "spec") {
		t.Fatal("a list from a Secret must be accepted")
	}
}

// specRejected reports whether the kind's CRD refuses spec with an error at field.
func specRejected(t *testing.T, kind, group string, spec map[string]any, field string) bool {
	t.Helper()
	crds, err := crdcheck.Load(os.DirFS("config/crds"))
	if err != nil {
		t.Fatal(err)
	}
	schema := crdcheck.Schema(crds[kind+"."+group], "v1alpha1")
	if schema == nil {
		t.Fatalf("missing %s CRD", kind)
	}
	problems, err := crdcheck.Validate(schema, map[string]any{
		"apiVersion": group + "/v1alpha1",
		"kind":       kind,
		"metadata":   map[string]any{"name": "object", "namespace": "default"},
		"spec":       spec,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		if problem.Error && problem.Field == field {
			return true
		}
	}
	return false
}
