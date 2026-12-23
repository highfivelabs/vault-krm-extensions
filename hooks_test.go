// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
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

// Vault refuses skip_import_rotation for a role that exists.
func TestImportRotationIsSentOnlyWhenTheRoleIsMade(t *testing.T) {
	types, err := descriptor.Parse(Types)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DatabaseSecretBackendStaticRole", "LdapSecretBackendStaticRole"} {
		i := slices.IndexFunc(types.Kinds, func(k descriptor.Kind) bool { return k.Kind == name })
		if i < 0 {
			t.Fatalf("no kind %s", name)
		}
		k := &types.Kinds[i]
		for status, sent := range map[int]bool{http.StatusNotFound: true, http.StatusOK: false} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"data":{}}`))
			}))
			body := map[string]any{"username": "app", "skip_import_rotation": true}
			params := map[string]string{}
			for _, p := range k.Params {
				params[p.Name] = "x"
			}
			err := Hooks[name][0](t.Context(), rest.New(Vendor, srv.URL, nil), k, params, body)
			srv.Close()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := body["skip_import_rotation"]; ok != sent {
				t.Errorf("%s, a read answering %d: sent = %v, want %v", name, status, ok, sent)
			}
		}
	}
}

func TestOldTokenFieldsAreSentUnderTheirNewNames(t *testing.T) {
	body := map[string]any{"ttl": "1h", "policies": []any{"a"}, "period": "1h", "token_period": "2h", "audience": "x"}
	for _, h := range Hooks["KubernetesAuthBackendRole"] {
		if err := h(t.Context(), nil, nil, nil, body); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]any{"token_ttl": "1h", "token_policies": []any{"a"}, "token_period": "2h", "audience": "x"}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("sent %v, want %v", body, want)
	}
}

func TestKeyLengthsAreSentAsLists(t *testing.T) {
	body := map[string]any{"allowed_user_key_lengths": map[string]any{"rsa": 2048, "ec": []any{256, 384}}}
	for _, h := range Hooks["SshSecretBackendRole"] {
		if err := h(t.Context(), nil, nil, nil, body); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]any{"allowed_user_key_lengths": map[string]any{"rsa": []any{2048}, "ec": []any{256, 384}}}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("sent %v, want %v", body, want)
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
