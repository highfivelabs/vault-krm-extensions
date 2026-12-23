// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/crdcheck"
	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/kindtest"
)

// Every kind, against the fake API built from types.yaml: create, update,
// drift repair, delete. It proves the descriptors and the controller agree;
// it does not prove Vault's API behaves as the descriptors say.
func TestEveryKindOnFake(t *testing.T) {
	rest, own := fakeAPIs(t, sampledByNewNames(Types))
	kindtest.EveryKind(t, withoutProtection(t, rest, "DatabaseSecretsMount"), Vendor, Hooks)
	kindtest.EveryKind(t, own, Vendor, Hooks)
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

// Vault keeps a policy list sorted. A kind that compared one in the spec's
// order would find drift on every read and write it again each time.
func TestPolicyListsCompareUnordered(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	crds, err := crdcheck.Load(os.DirFS("config/crds"))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range types.Kinds {
		spec := crdcheck.Schema(crds[kind.Kind+"."+kind.Group], kind.Version).Properties["spec"]
		for _, field := range []string{"policies", "token_policies", "allowed_policies", "disallowed_policies"} {
			if spec.Properties[field].Type != "array" || kind.IsWriteOnly(field) || slices.Contains(kind.CreateOnly, field) {
				continue
			}
			if kind.Compare[field] != descriptor.CompareUnordered {
				t.Errorf("%s: %s must compare unordered (overrides.compare)", kind.Kind, field)
			}
		}
	}
}

// A set's status is its elements as the spec has them: a connection's
// password would be copied into it. And deleting the object deletes a mount.
func TestDatabaseSecretsMountKeepsItsGuards(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range types.Kinds {
		if kind.Kind == "DatabaseSecretsMount" {
			if !kind.IsWriteOnly("connections") {
				t.Fatal("DatabaseSecretsMount would copy its connections, passwords included, into status.atProvider")
			}
			if kind.Protect == "" {
				t.Fatal("deleting a DatabaseSecretsMount must wait for the deletion policy annotation")
			}
			return
		}
	}
	t.Fatal("missing DatabaseSecretsMount")
}

// Vault leaves an empty field out of these roles' reads. Compared only by
// what a read returns, a field somebody emptied would look in sync.
func TestEmptiedFieldsAreDrift(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, kind := range types.Kinds {
		if slices.Contains([]string{"ConsulSecretBackendRole", "GcpAuthBackendRole", "KubernetesAuthBackendRole"}, kind.Kind) {
			seen++
			if kind.CompareReturnedOnly {
				t.Errorf("%s must compare every field", kind.Kind)
			}
		}
	}
	if seen != 3 {
		t.Errorf("found %d of the 3 kinds", seen)
	}
}

// Fields that hold a secret wherever they appear.
var secretNames = []string{
	"api_token", "bindpass", "client_key", "client_secret", "client_tls_key", "credentials", "keytab",
	"password", "private_key", "secret", "secret_key", "service_account_jwt", "token",
}

// A field that holds a secret, by its name or because its description says to
// take it from one, never reaches an object's status, whether or not a read
// answers the value.
func TestSecretInputsStayOutOfStatus(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	crds, err := crdcheck.Load(os.DirFS("config/crds"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, kind := range types.Kinds {
		spec := crdcheck.Schema(crds[kind.Kind+"."+kind.Group], kind.Version).Properties["spec"]
		for field, schema := range spec.Properties {
			if !strings.Contains(schema.Description, "through spec.secretRefs.") && !slices.Contains(secretNames, field) {
				continue
			}
			seen++
			if !kind.IsWriteOnly(field) && !slices.Contains(kind.SecretOutputs, field) {
				t.Errorf("%s: %s must be write-only (overrides.writeOnly)", kind.Kind, field)
			}
		}
	}
	if seen == 0 {
		t.Error("found no field that holds a secret")
	}
}
