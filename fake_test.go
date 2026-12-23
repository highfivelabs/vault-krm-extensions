// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"context"
	"testing"
)

// Kinds tested on a fake API of their own. DatabaseSecretsMount makes a mount
// at Mount's path and connections at DatabaseSecretBackendConnection's, and
// the runtime's fake answers a path from the first kind that has it. Vault has
// one object there, whichever kind made it, so only the fake needs this: the
// live run and its replay test the kinds together.
//
// The others keep a login method's settings at /auth/{mount}/config, where
// most methods' settings cannot be deleted. Theirs can, but the fake does not
// know a mount's type, and another method's settings answer once they are gone.
// Nomad's settings share a path with Consul's in the same way, and an SSH
// engine's CA key shares one with the PKI engine's import.
var ownFake = map[string]bool{
	"Mount":                           true,
	"DatabaseSecretBackendConnection": true,
	"AzureAuthBackendConfig":          true,
	"CfAuthBackendConfig":             true,
	"NomadSecretBackend":              true,
	"OciAuthBackend":                  true,
	"SshSecretBackendCa":              true,
}

// fakeAPIs splits a list of kinds (types.yaml, live.yaml) in two, every kind
// in exactly one: all but ownFake's, then those.
func fakeAPIs(t *testing.T, list []byte) (rest, own []byte) {
	t.Helper()
	head, kinds, ok := bytes.Cut(list, []byte("\nkinds:\n"))
	if !ok {
		t.Fatal("no list of kinds")
	}
	found := 0
	rest, own = append(bytes.Clone(head), "\nkinds:\n"...), append(bytes.Clone(head), "\nkinds:\n"...)
	for i, item := range bytes.Split(append([]byte("\n"), kinds...), []byte("\n- ")) {
		if i == 0 {
			continue // what is above the first kind: nothing, or comments
		}
		item = append([]byte("- "), append(item, '\n')...)
		name, _, _ := bytes.Cut(bytes.TrimPrefix(item, []byte("- kind: ")), []byte("\n"))
		if ownFake[string(name)] {
			own = append(own, item...)
			found++
		} else {
			rest = append(rest, item...)
		}
	}
	if found != len(ownFake) {
		t.Fatalf("%d of the %d kinds with a fake of their own are in the list", found, len(ownFake))
	}
	return rest, own
}

// withoutProtection drops a set kind's deletion protection, for EveryKind
// alone: its steps for a set delete the object without the annotation the
// protection waits for. The live run and its replay delete with it.
func withoutProtection(t *testing.T, types []byte, kind string) []byte {
	t.Helper()
	at := bytes.Index(types, []byte("\n- kind: "+kind+"\n"))
	if at < 0 {
		t.Fatalf("no kind %s", kind)
	}
	from := bytes.Index(types[at:], []byte("\n  protect: "))
	if from < 0 {
		t.Fatalf("%s is not protected", kind)
	}
	from += at
	to := bytes.IndexByte(types[from+1:], '\n')
	return append(bytes.Clone(types[:from]), types[from+1+to:]...)
}

// sampledByNewNames moves a sample's old token fields (tokenNames) to the
// names that replaced them, in the kinds whose hook does the same. Vault
// answers a field under both names; the fake keeps only what it was sent.
func sampledByNewNames(types []byte) []byte {
	out := bytes.Split(types, []byte("\n- kind: "))
	for i, kind := range out {
		name, _, _ := bytes.Cut(kind, []byte("\n"))
		body := map[string]any{"ttl": ""}
		for _, h := range Hooks[string(name)] {
			_ = h(context.Background(), nil, nil, nil, body)
		}
		at := bytes.Index(kind, []byte("\n  sample:\n"))
		if _, renames := body["token_ttl"]; !renames || at < 0 {
			continue
		}
		sample := bytes.Clone(kind[at:])
		for old, now := range tokenNames {
			sample = bytes.Replace(sample, []byte("\n    "+old+": "), []byte("\n    "+now+": "), 1)
		}
		out[i] = append(bytes.Clone(kind[:at]), sample...)
	}
	return bytes.Join(out, []byte("\n- kind: "))
}
