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

func TestMissingSysEntry(t *testing.T) {
	const (
		mount  = `{"errors":["No secret engine mount at team/kv/"]}`
		auth   = `{"errors":["No auth engine at team/approle/"]}`
		header = `{"errors":["Could not find header in config"]}`
		atlas  = `{"errors":["1 error occurred:\n\t* empty config entry\n\n"]}`
		consul = `{"errors":["access credentials for the backend itself haven't been configured; please configure them at the '/config/access' endpoint"]}`
		ca     = `{"errors":["keys haven't been configured yet"]}`
		other  = `{"errors":["invalid request"]}`
	)
	for _, check := range []struct {
		method, path string
		status       int
		body         string
		want         bool
	}{
		{http.MethodGet, "/sys/mounts/team/kv", http.StatusBadRequest, mount, true},
		{http.MethodGet, "/sys/auth/team/approle", http.StatusBadRequest, auth, true},
		{http.MethodGet, "/sys/config/auditing/request-headers/X-Example", http.StatusBadRequest, header, true},
		{http.MethodGet, "/team/ssh/config/ca", http.StatusBadRequest, ca, true},
		{http.MethodPost, "/team/ssh/config/ca", http.StatusBadRequest, ca, false},
		{http.MethodGet, "/team/ssh/config/ca", http.StatusBadRequest, other, false},
		{http.MethodGet, "/team/consul/config/access", http.StatusBadRequest, consul, true},
		{http.MethodGet, "/team/consul/roles/access", http.StatusBadRequest, consul, false},
		{http.MethodPost, "/team/consul/config/access", http.StatusBadRequest, consul, false},
		{http.MethodGet, "/team/atlas/config", http.StatusInternalServerError, atlas, true},
		{http.MethodGet, "/team/atlas/config", http.StatusInternalServerError, other, false},
		{http.MethodPost, "/team/atlas/config", http.StatusInternalServerError, atlas, false},
		{http.MethodGet, "/team/ssh/roles/ca", http.StatusBadRequest, ca, false},
		{http.MethodPost, "/sys/mounts/team/kv", http.StatusBadRequest, mount, false},
		{http.MethodGet, "/sys/mounts/team", http.StatusBadRequest, mount, false},
		{http.MethodGet, "/sys/mounts/team/kv", http.StatusForbidden, mount, false},
		{http.MethodGet, "/sys/mounts/team/kv", http.StatusBadRequest, other, false},
		{http.MethodGet, "/sys/auth/team/kv", http.StatusBadRequest, mount, false},
		{http.MethodGet, "/other/team/kv", http.StatusBadRequest, mount, false},
	} {
		if got := Vendor.NotFoundReq(check.method, check.path, check.status, []byte(check.body)); got != check.want {
			t.Errorf("%s %s, status %d, body %s: absent is %v, want %v", check.method, check.path, check.status, check.body, got, check.want)
		}
	}
}
