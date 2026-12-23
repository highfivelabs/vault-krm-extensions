// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Hooks change a kind's request body before it is compared and sent.
var Hooks = map[string][]reconciler.Hook{
	"AlicloudAuthBackendRole":         {renamed(tokenNames)},
	"ApproleAuthBackendRole":          {renamed(tokenNames)},
	"AwsAuthBackendRole":              {renamed(tokenNames)},
	"AwsSecretBackendRole":            {compactJSON("policy_document")},
	"AzureAuthBackendRole":            {renamed(tokenNames)},
	"CertAuthBackendRole":             {renamed(tokenNames), renamed(map[string]string{"lease": "token_ttl"})},
	"CfAuthBackendRole":               {renamed(tokenNames)},
	"ConsulSecretBackendRole":         {renamed(map[string]string{"policies": "consul_policies"})},
	"DatabaseSecretBackendStaticRole": {onlyWhenMade("skip_import_rotation")},
	"GithubAuthBackend":               {renamed(tokenNames)},
	"JwtAuthBackendRole":              {renamed(tokenNames)},
	"KubernetesAuthBackendRole":       {renamed(tokenNames)},
	"LdapSecretBackendStaticRole":     {onlyWhenMade("skip_import_rotation")},
	"OktaAuthBackend":                 {renamed(tokenNames)},
	"SshSecretBackendRole":            {listValues("allowed_user_key_lengths")},
	"UserpassAuthBackendUser":         {renamed(tokenNames)},
}

// tokenNames are the login methods' old names for the fields that say what a
// login's token may do, and what Vault calls them now.
var tokenNames = map[string]string{
	"policies":    "token_policies",
	"bound_cidrs": "token_bound_cidrs",
	"ttl":         "token_ttl",
	"max_ttl":     "token_max_ttl",
	"period":      "token_period",
	"num_uses":    "token_num_uses",
}

// onlyWhenMade leaves a field out when what the object names is there already:
// Vault takes it from the write that makes the resource and refuses it from
// any other.
func onlyWhenMade(field string) reconciler.Hook {
	return func(ctx context.Context, c *rest.Client, k *descriptor.Kind, params map[string]string, body map[string]any) error {
		if _, ok := body[field]; !ok {
			return nil
		}
		path, err := rest.Expand(k.Read.Path, params)
		if err != nil {
			return err
		}
		_, err = c.Do(ctx, k.Read.Method, path, nil)
		if errors.Is(err, rest.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		delete(body, field)
		return nil
	}
}

// renamed sends each field under the name Vault gave it since (old to new).
// Vault takes both, but a read has the old one only when it is set to
// something, so a limit somebody lifted would not be seen under it. Where an
// object sets both, the new one is kept.
func renamed(names map[string]string) reconciler.Hook {
	return func(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
		for old, name := range names {
			v, ok := body[old]
			if !ok {
				continue
			}
			if _, set := body[name]; !set {
				body[name] = v
			}
			delete(body, old)
		}
		return nil
	}
}

// compactJSON takes the white space out of a field that holds a JSON
// document. Vault stores it so, and would answer a document written over
// several lines differently on every read. Text that is not JSON is left as
// it is, for Vault to refuse.
func compactJSON(field string) reconciler.Hook {
	return func(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
		doc, ok := body[field].(string)
		if !ok {
			return nil
		}
		var out bytes.Buffer
		if json.Compact(&out, []byte(doc)) == nil {
			body[field] = out.String()
		}
		return nil
	}
}

// listValues makes each value of an object a list. Vault takes a number for
// one length and reads every one back in a list.
func listValues(field string) reconciler.Hook {
	return func(_ context.Context, _ *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
		given, ok := body[field].(map[string]any)
		if !ok {
			return nil
		}
		lists := make(map[string]any, len(given))
		for k, v := range given {
			if _, ok := v.([]any); !ok {
				v = []any{v}
			}
			lists[k] = v
		}
		body[field] = lists
		return nil
	}
}
