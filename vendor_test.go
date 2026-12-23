// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"net/http"
	"testing"
)

func TestMissingCertificateRevocationList(t *testing.T) {
	const path = "/auth/team/cert/crls/Example"
	missing := []byte(`{"errors":["no such CRL example"]}`)
	if !isMissingCertCRL(http.MethodGet, path, http.StatusBadRequest, missing) {
		t.Fatal("a missing CRL must allow reconciliation to create it")
	}
	for _, check := range []struct {
		method string
		path   string
		status int
		body   []byte
	}{
		{http.MethodPost, path, http.StatusBadRequest, missing},
		{http.MethodGet, "/other/crls/Example", http.StatusBadRequest, missing},
		{http.MethodGet, path, http.StatusForbidden, missing},
		{http.MethodGet, path, http.StatusBadRequest, []byte(`{"errors":["invalid request"]}`)},
		{http.MethodGet, path, http.StatusBadRequest, []byte(`{"errors":["no such CRL other"]}`)},
	} {
		if isMissingCertCRL(check.method, check.path, check.status, check.body) {
			t.Errorf("classified an unrelated request as absent: %s %s, status %d, body %s", check.method, check.path, check.status, check.body)
		}
	}
}
