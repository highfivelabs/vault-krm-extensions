// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// Every kind, against the fake API built from types.yaml: create, update,
// drift repair, delete. It proves the descriptors and the controller agree;
// it does not prove Vault's API behaves as the descriptors say.
func TestEveryKindOnFake(t *testing.T) {
	kindtest.EveryKind(t, Types, Vendor, nil)
}

// Vault's metadata DELETE also permanently deletes all versions of the secret.
func TestKVMetadataRetainsSecretVersions(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range types.Kinds {
		if kind.Kind == "KvSecretV2Metadata" {
			if kind.Shape != descriptor.Settings || kind.Delete != nil {
				t.Fatal("KV metadata must not delete the Vault path")
			}
			return
		}
	}
	t.Fatal("missing KV v2 metadata kind")
}

func TestCertRevocationsRemainInEffectAfterDeletion(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range types.Kinds {
		if kind.Kind == "CertAuthBackendCrl" {
			if kind.Shape != descriptor.Settings || kind.Delete != nil {
				t.Fatal("deleting the Kubernetes object must leave the Vault CRL in effect")
			}
			return
		}
	}
	t.Fatal("missing certificate revocation list kind")
}

func TestAppRoleIdentifierIsASecretOutput(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range types.Kinds {
		if kind.Kind == "ApproleAuthBackendRoleId" {
			if !slices.Contains(kind.SecretOutputs, "role_id") {
				t.Fatal("the AppRole identifier must stay out of status")
			}
			return
		}
	}
	t.Fatal("missing AppRole identifier kind")
}
