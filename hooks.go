// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/reconciler"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Hooks change a kind's request body before it is compared and sent.
var Hooks = map[string][]reconciler.Hook{
	"AwsSecretBackendRole": {compactJSON("policy_document")},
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
