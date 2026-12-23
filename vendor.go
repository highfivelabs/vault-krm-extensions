// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/rest"
)

// Vendor is how the manager reaches Vault.
var Vendor = &rest.Vendor{
	Name:           "vault",
	DefaultBaseURL: "", // every Connection names its Vault
	// No AllowedHosts: A Vault is the customer's own, at any host; under the
	// "public" endpoint policy (--endpoints), any public https host.
	CredentialKeys: []string{"token"},
	Authorize: func(r *http.Request, c map[string]string) {
		r.Header.Set("X-Vault-Token", c["token"])
		if ns := c["namespace"]; ns != "" {
			r.Header.Set("X-Vault-Namespace", ns)
		}
	},
	NotFoundReq: func(method, path string, status int, body []byte) bool {
		return isMissingCertCRL(method, path, status, body) || isMissingSysEntry(method, path, status, body) || isUnconfiguredEngine(method, path, status, body)
	},
	// A read of a PKI issuer or key that does not exist (deleted, or never
	// made) is an HTTP 500 naming the reference, not a 404. A Google Cloud
	// KMS engine's read or delete of a key it does not hold is an HTTP 400
	// (vault-plugin-secrets-gcpkms: ErrKeyNotFound as an invalid request), as
	// is a lookup of a token accessor that is revoked or expired.
	NotFound: func(status int, body []byte) bool {
		b := string(body)
		switch status {
		case http.StatusInternalServerError:
			return strings.Contains(b, "unable to find PKI issuer for reference") || strings.Contains(b, "unable to find PKI key for reference")
		case http.StatusBadRequest:
			// A revoked or expired token's accessor (terraform-provider-vault
			// util.IsExpiredTokenErr).
			return strings.Contains(b, "encryption key not found") || strings.Contains(b, "invalid accessor") ||
				strings.Contains(b, "failed to find accessor entry")
		}
		return false
	},
}

// A named cert auth CRL returns 400 when it is absent. Match Vault's
// specific message on the read path so other request errors still surface.
func isMissingCertCRL(method, path string, status int, body []byte) bool {
	if method != http.MethodGet || status != http.StatusBadRequest {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 4 || parts[0] != "auth" || parts[len(parts)-2] != "crls" {
		return false
	}
	name := parts[len(parts)-1]
	var failure struct {
		Errors []string `json:"errors"`
	}
	return name != "" && json.Unmarshal(body, &failure) == nil &&
		len(failure.Errors) == 1 && failure.Errors[0] == "no such CRL "+strings.ToLower(name)
}

// A read of a secrets engine or auth method that is not enabled, or of an
// audited request header that is not set, returns 400, not 404. Match the
// read's own path and Vault's exact message for it: taking another refusal
// for an absent resource would try to make it again.
func isMissingSysEntry(method, path string, status int, body []byte) bool {
	if method != http.MethodGet || status != http.StatusBadRequest {
		return false
	}
	var want string
	if name, ok := strings.CutPrefix(path, "/sys/mounts/"); ok {
		want = "No secret engine mount at " + unescaped(name) + "/"
	} else if name, ok := strings.CutPrefix(path, "/sys/auth/"); ok {
		want = "No auth engine at " + unescaped(name) + "/"
	} else if strings.HasPrefix(path, "/sys/config/auditing/request-headers/") {
		want = "Could not find header in config"
	} else {
		return false
	}
	var failure struct {
		Errors []string `json:"errors"`
	}
	return json.Unmarshal(body, &failure) == nil &&
		len(failure.Errors) == 1 && failure.Errors[0] == want
}

// Some engines answer a read of settings nobody has written with an error of
// their own rather than a 404. The path and the exact message are matched, as
// for isMissingSysEntry.
func isUnconfiguredEngine(method, path string, status int, body []byte) bool {
	if method != http.MethodGet {
		return false
	}
	var failure struct {
		Errors []string `json:"errors"`
	}
	if json.Unmarshal(body, &failure) != nil || len(failure.Errors) != 1 {
		return false
	}
	message := failure.Errors[0]
	switch {
	case strings.HasSuffix(path, "/config/ca"): // SSH
		return status == http.StatusBadRequest && message == "keys haven't been configured yet"
	case strings.HasSuffix(path, "/config/access"): // Consul
		return status == http.StatusBadRequest && strings.HasPrefix(message, "access credentials for the backend itself haven't been configured")
	case strings.HasSuffix(path, "/config"): // MongoDB Atlas
		return status == http.StatusInternalServerError && strings.TrimSpace(message) == "1 error occurred:\n\t* empty config entry"
	}
	return false
}

// unescaped is a request path's segments as Vault names them in a message.
func unescaped(segments string) string {
	name, err := url.PathUnescape(strings.Trim(segments, "/"))
	if err != nil {
		return segments
	}
	return name
}
