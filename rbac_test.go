// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// The manager's ClusterRole grants every kind the install bundle has: without
// the grant the manager cannot watch the kind, and its objects are never
// reconciled.
func TestRBACGrantsEveryKind(t *testing.T) {
	type rule struct {
		APIGroups []string `json:"apiGroups"`
		Resources []string `json:"resources"`
		Verbs     []string `json:"verbs"`
	}
	raw, err := os.ReadFile("config/rbac/rbac.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var rules []rule
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		var role struct {
			Kind  string `json:"kind"`
			Rules []rule `json:"rules"`
		}
		if err := yaml.Unmarshal([]byte(doc), &role); err != nil {
			t.Fatal(err)
		}
		if role.Kind == "ClusterRole" {
			rules = append(rules, role.Rules...)
		}
	}
	granted := func(group, resource, verb string) bool {
		return slices.ContainsFunc(rules, func(r rule) bool {
			return slices.Contains(r.APIGroups, group) && slices.Contains(r.Resources, resource) && slices.Contains(r.Verbs, verb)
		})
	}

	crds, err := filepath.Glob("config/crds/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, f := range crds {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var crd struct {
			Kind string `json:"kind"`
			Spec struct {
				Group string `json:"group"`
				Names struct {
					Plural string `json:"plural"`
				} `json:"names"`
			} `json:"spec"`
		}
		if err := yaml.Unmarshal(b, &crd); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		// Connections are only read, and have their own rule.
		if crd.Kind != "CustomResourceDefinition" || crd.Spec.Names.Plural == "connections" {
			continue
		}
		seen++
		group, plural := crd.Spec.Group, crd.Spec.Names.Plural
		for resource, verbs := range map[string][]string{
			plural:                 {"get", "list", "watch", "update", "patch"},
			plural + "/status":     {"get", "update", "patch"},
			plural + "/finalizers": {"update"},
		} {
			for _, verb := range verbs {
				if !granted(group, resource, verb) {
					t.Errorf("config/rbac/rbac.yaml does not grant %s on %s in %s", verb, resource, group)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no CRDs found in config/crds")
	}
}
