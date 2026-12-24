# vault-krm-extensions

Kubernetes kinds for the Vault configuration that Terraform's
`hashicorp/vault` provider manages. HashiCorp's Vault Secrets Operator syncs
secrets into Kubernetes; it does not configure Vault. Red Hat CoP's
vault-config-operator configures auth methods, secret engines, policies and
identity, and Bank-Vaults' operator runs Vault and applies a config file.

By the numbers: `hashicorp/vault` is the #13 Terraform provider by downloads
(1,004,945,885); version 5.14.0 has 222 resources. The **217 kinds** here
stand in for **208** of them. Eleven of the kinds manage settings directly
from the Vault API.

**Next to vault-config-operator.** 81 of the 208 are types that operator
covers too, from mounts, policies and identity to logins, databases and other
secrets engines.
These
kinds reach Vault through a Connection in the object's own namespace, so one
manager can serve several Vaults; that operator takes its Vault address from
its deployment. Manage each Vault object with one of the two, never both:
each would undo the other's changes.

**Limits.** Actions Terraform models as resources (issuing or signing a certificate, logging in, rotating a key) are not desired state and are left out. A kind writes under a mount; create the mount first with a `Mount` or an `AuthBackend`. Where a Terraform "backend" resource also enables the mount (`vault_kmip_secret_backend`, `vault_saml_auth_backend`, `vault_os_secret_backend`, `vault_alicloud_secret_backend`, `vault_gcpkms_secret_backend`, `vault_kv_secret_backend_v2`), its kind is the engine's or method's configuration only. Many kinds are for Vault Enterprise (Sentinel policies, control groups, managed keys, the legacy sys/mfa methods, Transform, KMIP, Key Management, secrets sync, SAML, SPIFFE, TPM, SCEP, EST/CMPv2, OS, PKI External CA, Agent Registry): they are fake-tested only, since the live tests run the open-source server.

**Readiness: 127 of 217 kinds also proven against the real API** (Vault 2.2.2,
open source, dev mode); the others are `fake`. Every kind passes create, update, drift repair and
delete against a fake built from the same descriptors (`TestEveryKindOnFake`).
The kinds in `hack/live/live.yaml` run the same steps against a real Vault
(`TestEveryKindLive`, built only with `-tags live`); `hack/live/records.json`
holds each one's last result, and `zz_generated.report.md` marks those that
passed `live`. The sandbox also runs OpenLDAP
and a second Vault on Raft storage for the kinds that need them. The skips in
`live.yaml` give the reason for each unavailable case. Nearly all are Vault Enterprise; the rest need a real
database (DatabaseSecretBackendStaticRole), a real
cloud account (AzureSecretBackendRole, CfAuthBackendConfig, GcpSecretRoleset,
GcpSecretStaticAccount, GcpSecretImpersonatedAccount, GcpkmsSecretBackendKey and the AWS and Azure
static roles) or a wrapped key no live step can compute. IdentityMfaPingid skips the drift step: a read returns
nothing its spec sets.

```sh
task live:vault                 # Vault dev server in kind (127.0.0.1:18200, token "hfl-live-dev-root-7c1e"), every kind, records.json
task live:sandbox:vault         # just the server, with the samples' mounts, to apply samples by hand
task live:sandbox:vault:down    # delete it
```

## How it works

The kinds are generated, not hand-written. `hack/gen/vendor.yaml` pins
Vault's OpenAPI spec; [krm-rest-runtime](https://github.com/highfivelabs/krm-rest-runtime)'s
generator finds every resource the API exposes in a create/read/update/delete
shape. It selects matches to the Terraform gap list
(`hack/gen/terraform-gaps.json`) and explicit `overrides.apiKinds` paths. Run
`RUNTIME=../krm-rest-runtime hack/gen/generate.sh` with the runtime checkout
at the `sibling-ref` in `.github/workflows/hfl-ci.yml` to regenerate:

- `types.yaml`: per kind, its API calls, path parameters and Terraform equivalents
- `config/crds/`: one CRD per kind, its spec the API's request body
- `zz_generated.report.md`: the full list
- `docs/coverage/`: API coverage and the ranked work list
- `config/rbac/rbac.yaml`: the manager's access to each kind (`hack/gen/rbac.py`)

The generation script applies local patches to the pinned generator
in a temporary copy. It selects API-only resources and preserves engine
names when matching Vault paths in the coverage report.

One generic manager (`cmd/manager`) runs every kind on krm-rest-runtime's
reconciler: it creates the resource, reads it back every 10 minutes and
puts back anything changed outside Kubernetes, and deletes it with the
object. Spec fields keep Vault's own names, so the API reference
applies field for field. Path parameters are spec fields too.

Hand corrections to the automatic matching (a Terraform type matched to
the wrong API path, or not matched) are in `vendor.yaml`'s `overrides`.

Vault's OpenAPI document describes only what was mounted on the server that
generated it, and Enterprise system endpoints only as bodiless
`enterprise-stub-*` operations. What it lacks is described by hand in
`hack/gen/supplement/*.yaml` (OpenAPI 3, one file per engine or auth method,
each citing the Vault API docs and terraform-provider-vault source it was
written from), listed after the vendor's spec under `specs:` in
`vendor.yaml`. The generator reads them like the vendor's own.

## Install

```sh
kubectl kustomize config/default | KO_DOCKER_REPO=<registry> ko resolve -f - | kubectl apply --server-side -f -
```

Then, in each namespace that manages Vault, a Secret with
`token` and a Connection named `default`
(`config/samples/connection.yaml`). Objects use it unless
`spec.connectionRef.name` names another. Secret values (tokens, passwords,
secret values) go in a Kubernetes Secret, not the spec:
`spec.secretRefs: {<field>: {name, key}}` fills that body field.

To run only some API groups, install those groups' CRDs from `config/crds`
and pass `--groups` to the manager.

## Kinds

`ApproleAuthBackendRoleId` configures the identifier of an existing AppRole.
Supply the desired value through `spec.secretRefs.role_id`. Changing an ID
requires clients to use the new value. The runtime keeps the observed ID
out of Kubernetes status.

`SysClientCountRetention` sets the client activity retention period in
months using a Vault Connection in the root namespace. Deleting either
Kubernetes settings object leaves the last setting in Vault.

`CertAuthBackendCrl` uploads an inline PEM revocation list to an existing
TLS certificate auth mount. Vault returns the revoked serials, so the
controller writes the PEM when the spec changes or the list is missing.
Deleting the Kubernetes object leaves the list in effect in Vault.

`KvSecretV2Metadata` writes metadata for one KV v2 path and leaves that
metadata and its secret versions in Vault when the Kubernetes object is
deleted. Write `delete_version_after` as Vault reads it back (`24h0m0s`, not
`24h`). Lowering `max_versions` can remove older versions on later writes
to the secret. Vault includes custom metadata in its secret read responses.

`NomadSecretBackendLeaseConfig` sets both lease durations in seconds on a
Nomad mount. Deleting the object removes the mount's lease override.

`AwsSecretBackendLeaseConfig` and `SysKeyRotationConfig` set an AWS mount's
default leases and when Vault rotates its storage encryption key. Write the
durations as Vault reads them back (`1h0m0s`, not `1h`). Vault has no delete
for either, so deleting the object leaves the last setting.

`SshSecretBackendZeroAddressConfig` lists the roles of an SSH mount that may
issue credentials for any address. `TotpSecretBackendKey` stores a TOTP key
from another issuer; put the key in a Secret through `spec.secretRefs.key`.

`TransitSecretBackendImportedKey`, `TransformTransformationFpeImportedKey` and
`TransformTransformationTokenizationImportedKey` import a key made outside
Vault. Wrap it with the mount's wrapping key and supply the result through
`spec.secretRefs.ciphertext`. The import happens once: a later change to the
ciphertext is not sent, and new key versions are imported with Vault's own
`import_version` call. An import fails if the name is in use, so the object
deletes only the key it imported. For the two Transform kinds a changed
`name` is not noticed; make a new object instead.

Manage a transformation with one kind only. `TransformTransformation` reaches
the same objects as the FPE and masking kinds, and
`TransformTransformationTokenization` the same as its import kind, and those
two have no deletion guard.

These three kinds and `TransformTransformationFpe` destroy a key when they are
deleted. Deleting the object waits for the annotation
`krm.hfl.dev/deletion-policy: delete` (or `abandon`, which leaves the key),
and Vault refuses until `deletion_allowed` is true.

`Mount` and `AuthBackend` enable a secrets engine and an auth method at a
path. An object never takes over a path already in use: Vault refuses the
create and the object reports it. To manage an existing mount, name its path
in the annotation `krm.hfl.dev/adopt-id`. `type`, `local`, `seal_wrap` and
`external_entropy_access` are fixed once the mount exists. Deleting a mount
destroys what it holds, so deleting the object waits for the annotation
`krm.hfl.dev/deletion-policy: delete` (or `abandon`, which leaves the mount).
`DatabaseSecretsMount`, `Audit` and `TransitSecretBackendKey` wait for it
too, but they do take over a mount, device or key that already has their path
or name. User lockout settings
are not fields of `AuthBackend`: Vault takes them in one form and answers
them in another.

`IdentityEntity` and `IdentityGroup` are named by their Vault name, and take
over one that has it already. Deleting the object waits for the same
annotation: a deleted entity or group loses its aliases and its ID. So does
`DatabaseSecretBackendConnection`: Vault may hold the only copy of its
password. Where an
`IdentityEntityAssignment` or `IdentityGroupAssignment` manages its policies
or members, leave those fields unset. `IdentityOidcClient` never shows its client
secret: name a Secret in `spec.writeSecretRef` to receive it.
`DatabaseSecretBackendConnection` manages one connection on a mount that
exists and applies every change to it. Before Vault rotates its root
password, remove the password's `secretRefs` entry: every write sends it, a
drift repair included. `DatabaseSecretsMount` makes the mount
and removes any connection it does not list, so use one or the other on a
mount.

Vault can rotate the root credentials it uses for a cloud
(`AwsAuthBackendClient`, `AwsSecretBackend`, `AzureAuthBackendConfig`,
`AzureSecretBackend`, `GcpAuthBackend`, `GcpSecretBackend`). Before it does,
remove the key and its `secretRefs` entry from the object: every write sends
them, a drift repair included, and would put the old key back. Deleting the
AWS client or an Azure configuration waits for the deletion annotation.

The same goes for `LdapSecretBackend`'s bind password. A static role
(`LdapSecretBackendStaticRole`, `DatabaseSecretBackendStaticRole`) takes over
an account's password when it is made; deleting the role or the LDAP
configuration waits for the deletion annotation, because Vault may hold the
only copy. `skip_import_rotation` is sent only when the role is made.

`GcpAuthBackendRole` and `KubernetesAuthBackendRole` see a limit on who may log
in that somebody lifted in Vault, and put it back. The one exception is
`bound_labels`, which Vault reads back in another form. Login roles take
Vault's old names for the token fields (`ttl`, `policies` and others) and send
them as the `token_*` names, so a change to one is put back too.
`ConsulSecretBackendRole` sees an emptied list in the same way.

`SshSecretBackendCa` makes or takes in an SSH engine's signing key once. Vault
keeps the private half and takes no change to it. Deleting the object waits for
the deletion annotation; if somebody deletes the key in Vault, the object makes
another, whose public key is in its status, and hosts must be told of it.
`Namespace` waits for the annotation too: everything in a namespace goes with
it. So does `NomadSecretBackend`: given no token, Vault bootstraps Nomad's
ACLs and holds the only copy of the management token. `RabbitmqSecretBackend` cannot be read back, so it is written when its spec
changes and a change made elsewhere is not seen.

An object that only observes (`krm.hfl.dev/reconcile-policy: observe`) compares
its spec as written. An AWS `policy_document` over several lines is reported as
different there, because Vault keeps it on one.

`QuotaRateLimit` with no `path` limits every request to Vault, this
manager's included.

| Kind | Terraform equivalent | Shape | Read |
| --- | --- | --- | --- |
| `activation.vault.hfl.dev/v1alpha1` `ActivationFlag` | `vault_activation_flags` | settings | `GET /sys/activation-flags` (finds `feature`) |
| `agent.vault.hfl.dev/v1alpha1` `AgentRegistration` | `vault_agent_registration` | crud | `GET /agent-registry/registration/id/{id}` |
| `alicloud.vault.hfl.dev/v1alpha1` `AlicloudAuthBackendRole` | `vault_alicloud_auth_backend_role` | upsert | `GET /auth/{alicloud_mount_path}/role/{role}` |
| `alicloud.vault.hfl.dev/v1alpha1` `AlicloudSecretBackend` | `vault_alicloud_secret_backend` | upsert | `GET /{alicloud_mount_path}/config` |
| `alicloud.vault.hfl.dev/v1alpha1` `AlicloudSecretBackendRole` | `vault_alicloud_secret_backend_role` | upsert | `GET /{alicloud_mount_path}/role/{name}` |
| `approle.vault.hfl.dev/v1alpha1` `ApproleAuthBackendRole` | `vault_approle_auth_backend_role` | upsert | `GET /auth/{approle_mount_path}/role/{role_name}` |
| `approle.vault.hfl.dev/v1alpha1` `ApproleAuthBackendRoleCustomSecretId` | `vault_approle_auth_backend_role_secret_id` | crud | `POST /auth/{approle_mount_path}/role/{role_name}/secret-id-accessor/lookup` |
| `approle.vault.hfl.dev/v1alpha1` `ApproleAuthBackendRoleId` | | settings | `GET /auth/{approle_mount_path}/role/{role_name}/role-id` |
| `approle.vault.hfl.dev/v1alpha1` `ApproleAuthBackendRoleSecretId` | `vault_approle_auth_backend_role_secret_id` | crud | `POST /auth/{approle_mount_path}/role/{role_name}/secret-id-accessor/lookup` |
| `audit.vault.hfl.dev/v1alpha1` `Audit` | `vault_audit` | upsert | `GET /sys/audit` (finds `{path}/`) |
| `audit.vault.hfl.dev/v1alpha1` `AuditRequestHeader` | `vault_audit_request_header` | upsert | `GET /sys/config/auditing/request-headers/{header}` (finds `{header}`) |
| `auth.vault.hfl.dev/v1alpha1` `AuthBackend` | `vault_auth_backend` | crud | `GET /sys/auth/{id}` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendCert` | `vault_aws_auth_backend_cert` | upsert | `GET /auth/{aws_mount_path}/config/certificate/{cert_name}` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendClient` | `vault_aws_auth_backend_client` | upsert | `GET /auth/{aws_mount_path}/config/client` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendConfigIdentity` | `vault_aws_auth_backend_config_identity` | settings | `GET /auth/{aws_mount_path}/config/identity` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendIdentityWhitelist` | `vault_aws_auth_backend_identity_whitelist` | upsert | `GET /auth/{aws_mount_path}/config/tidy/identity-whitelist` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendRole` | `vault_aws_auth_backend_role` | upsert | `GET /auth/{aws_mount_path}/role/{role}` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendRoletagBlacklist` | `vault_aws_auth_backend_roletag_blacklist` | upsert | `GET /auth/{aws_mount_path}/roletag-blacklist/{role_tag}` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendRoletagDenylistTidy` | | upsert | `GET /auth/{aws_mount_path}/config/tidy/roletag-denylist` |
| `aws.vault.hfl.dev/v1alpha1` `AwsAuthBackendStsRole` | `vault_aws_auth_backend_sts_role` | upsert | `GET /auth/{aws_mount_path}/config/sts/{account_id}` |
| `aws.vault.hfl.dev/v1alpha1` `AwsSecretBackend` | `vault_aws_secret_backend` | settings | `GET /{aws_mount_path}/config/root` |
| `aws.vault.hfl.dev/v1alpha1` `AwsSecretBackendLeaseConfig` | | settings | `GET /{aws_mount_path}/config/lease` |
| `aws.vault.hfl.dev/v1alpha1` `AwsSecretBackendRole` | `vault_aws_secret_backend_role` | upsert | `GET /{aws_mount_path}/roles/{name}` |
| `aws.vault.hfl.dev/v1alpha1` `AwsSecretBackendStaticRole` | `vault_aws_secret_backend_static_role` | upsert | `GET /{aws_mount_path}/static-roles/{name}` |
| `azure.vault.hfl.dev/v1alpha1` `AzureAuthBackendConfig` | `vault_azure_auth_backend_config` | upsert | `GET /auth/{azure_mount_path}/config` |
| `azure.vault.hfl.dev/v1alpha1` `AzureAuthBackendRole` | `vault_azure_auth_backend_role` | upsert | `GET /auth/{azure_mount_path}/role/{name}` |
| `azure.vault.hfl.dev/v1alpha1` `AzureSecretBackend` | `vault_azure_secret_backend` | upsert | `GET /{azure_mount_path}/config` |
| `azure.vault.hfl.dev/v1alpha1` `AzureSecretBackendRole` | `vault_azure_secret_backend_role` | upsert | `GET /{azure_mount_path}/roles/{name}` |
| `azure.vault.hfl.dev/v1alpha1` `AzureSecretBackendStaticRole` | `vault_azure_secret_backend_static_role` | upsert | `GET /{azure_mount_path}/static-roles/{name}` |
| `cert.vault.hfl.dev/v1alpha1` `CertAuthBackendConfig` | | settings | `GET /auth/{cert_mount_path}/config` |
| `cert.vault.hfl.dev/v1alpha1` `CertAuthBackendCrl` | | settings | `GET /auth/{cert_mount_path}/crls/{name}` |
| `cert.vault.hfl.dev/v1alpha1` `CertAuthBackendRole` | `vault_cert_auth_backend_role` | upsert | `GET /auth/{cert_mount_path}/certs/{name}` |
| `cf.vault.hfl.dev/v1alpha1` `CfAuthBackendConfig` | `vault_cf_auth_backend_config` | upsert | `GET /auth/{cf_mount_path}/config` |
| `cf.vault.hfl.dev/v1alpha1` `CfAuthBackendRole` | `vault_cf_auth_backend_role` | upsert | `GET /auth/{cf_mount_path}/roles/{role}` |
| `config.vault.hfl.dev/v1alpha1` `ConfigControlGroup` | `vault_config_control_group` | upsert | `GET /sys/config/control-group` |
| `config.vault.hfl.dev/v1alpha1` `ConfigGroupPolicyApplication` | `vault_config_group_policy_application` | settings | `GET /sys/config/group-policy-application` |
| `config.vault.hfl.dev/v1alpha1` `ConfigUiCustomMessage` | `vault_config_ui_custom_message` | crud | `GET /sys/config/ui/custom-messages/{id}` |
| `config.vault.hfl.dev/v1alpha1` `ConfigUiDefaultAuth` | `vault_config_ui_default_auth` | upsert | `GET /sys/config/ui/login/default-auth/{name}` |
| `config.vault.hfl.dev/v1alpha1` `ConfigUiHeader` | `vault_config_ui_header` | upsert | `GET /sys/config/ui/headers/{header}` |
| `consul.vault.hfl.dev/v1alpha1` `ConsulSecretBackend` | `vault_consul_secret_backend` | settings | `GET /{consul_mount_path}/config/access` |
| `consul.vault.hfl.dev/v1alpha1` `ConsulSecretBackendRole` | `vault_consul_secret_backend_role` | upsert | `GET /{consul_mount_path}/roles/{name}` |
| `database.vault.hfl.dev/v1alpha1` `DatabaseSecretBackendConnection` | `vault_database_secret_backend_connection` | upsert | `GET /{database_mount_path}/config/{name}` |
| `database.vault.hfl.dev/v1alpha1` `DatabaseSecretBackendRole` | `vault_database_secret_backend_role` | upsert | `GET /{database_mount_path}/roles/{name}` |
| `database.vault.hfl.dev/v1alpha1` `DatabaseSecretBackendStaticRole` | `vault_database_secret_backend_static_role` | upsert | `GET /{database_mount_path}/static-roles/{name}` |
| `database.vault.hfl.dev/v1alpha1` `DatabaseSecretsMount` | `vault_database_secrets_mount` | set | `GET /{path}/config` |
| `egp.vault.hfl.dev/v1alpha1` `EgpPolicy` | `vault_egp_policy` | upsert | `GET /sys/policies/egp/{name}` |
| `gcp.vault.hfl.dev/v1alpha1` `GcpAuthBackend` | `vault_gcp_auth_backend` | settings | `GET /auth/{gcp_mount_path}/config` |
| `gcp.vault.hfl.dev/v1alpha1` `GcpAuthBackendRole` | `vault_gcp_auth_backend_role` | upsert | `GET /auth/{gcp_mount_path}/role/{name}` |
| `gcp.vault.hfl.dev/v1alpha1` `GcpSecretBackend` | `vault_gcp_secret_backend` | settings | `GET /{gcp_mount_path}/config` |
| `gcp.vault.hfl.dev/v1alpha1` `GcpSecretImpersonatedAccount` | `vault_gcp_secret_impersonated_account` | upsert | `GET /{gcp_mount_path}/impersonated-account/{name}` |
| `gcp.vault.hfl.dev/v1alpha1` `GcpSecretRoleset` | `vault_gcp_secret_roleset` | upsert | `GET /{gcp_mount_path}/roleset/{name}` |
| `gcp.vault.hfl.dev/v1alpha1` `GcpSecretStaticAccount` | `vault_gcp_secret_static_account` | upsert | `GET /{gcp_mount_path}/static-account/{name}` |
| `gcpkms.vault.hfl.dev/v1alpha1` `GcpkmsSecretBackend` | `vault_gcpkms_secret_backend` | upsert | `GET /{gcpkms_mount_path}/config` |
| `gcpkms.vault.hfl.dev/v1alpha1` `GcpkmsSecretBackendKey` | `vault_gcpkms_secret_backend_key` | upsert | `GET /{gcpkms_mount_path}/keys/{key}` |
| `generic.vault.hfl.dev/v1alpha1` `GenericEndpoint` | `vault_generic_endpoint` | upsert | `GET /{+path}` |
| `github.vault.hfl.dev/v1alpha1` `GithubAuthBackend` | `vault_github_auth_backend` | settings | `GET /auth/{github_mount_path}/config` |
| `github.vault.hfl.dev/v1alpha1` `GithubTeam` | `vault_github_team` | upsert | `GET /auth/{github_mount_path}/map/teams/{key}` |
| `github.vault.hfl.dev/v1alpha1` `GithubUser` | `vault_github_user` | upsert | `GET /auth/{github_mount_path}/map/users/{key}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityEntity` | `vault_identity_entity` | upsert | `GET /identity/entity/name/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityEntityAlias` | `vault_identity_entity_alias` | crud | `GET /identity/entity-alias/id/{id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityEntityAssignment` | `vault_identity_entity_policies` | settings | `GET /identity/entity/id/{entity_id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityGroup` | `vault_identity_group` | upsert | `GET /identity/group/name/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityGroupAlias` | `vault_identity_group_alias` | crud | `GET /identity/group-alias/id/{id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityGroupAssignment` | `vault_identity_group_member_entity_ids`, `vault_identity_group_member_group_ids`, `vault_identity_group_policies` | settings | `GET /identity/group/id/{group_id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityMfaDuo` | `vault_identity_mfa_duo` | crud | `GET /identity/mfa/method/duo/{method_id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityMfaLoginEnforcement` | `vault_identity_mfa_login_enforcement` | upsert | `GET /identity/mfa/login-enforcement/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityMfaOkta` | `vault_identity_mfa_okta` | crud | `GET /identity/mfa/method/okta/{method_id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityMfaPingid` | `vault_identity_mfa_pingid` | crud | `GET /identity/mfa/method/pingid/{method_id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityMfaTotp` | `vault_identity_mfa_totp` | crud | `GET /identity/mfa/method/totp/{method_id}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidc` | `vault_identity_oidc` | settings | `GET /identity/oidc/config` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcAssignment` | `vault_identity_oidc_assignment` | upsert | `GET /identity/oidc/assignment/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcClient` | `vault_identity_oidc_client` | upsert | `GET /identity/oidc/client/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcKey` | `vault_identity_oidc_key` | upsert | `GET /identity/oidc/key/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcKeyAllowedClientId` | `vault_identity_oidc_key_allowed_client_id` | upsert | `GET /identity/oidc/key/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcProvider` | `vault_identity_oidc_provider` | upsert | `GET /identity/oidc/provider/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcRole` | `vault_identity_oidc_role` | upsert | `GET /identity/oidc/role/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityOidcScope` | `vault_identity_oidc_scope` | upsert | `GET /identity/oidc/scope/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityTpm` | `vault_identity_tpm` | upsert | `GET /identity/tpm/name/{name}` |
| `identity.vault.hfl.dev/v1alpha1` `IdentityTpmGroup` | `vault_identity_tpm_group` | crud | `GET /identity/tpmgroup/id/{id}` |
| `jwt.vault.hfl.dev/v1alpha1` `JwtAuthBackend` | `vault_jwt_auth_backend` | settings | `GET /auth/{jwt_mount_path}/config` |
| `jwt.vault.hfl.dev/v1alpha1` `JwtAuthBackendRole` | `vault_jwt_auth_backend_role` | upsert | `GET /auth/{jwt_mount_path}/role/{name}` |
| `kerberos.vault.hfl.dev/v1alpha1` `KerberosAuthBackendConfig` | `vault_kerberos_auth_backend_config` | settings | `GET /auth/{kerberos_mount_path}/config` |
| `kerberos.vault.hfl.dev/v1alpha1` `KerberosAuthBackendGroup` | `vault_kerberos_auth_backend_group` | upsert | `GET /auth/{kerberos_mount_path}/groups/{name}` |
| `kerberos.vault.hfl.dev/v1alpha1` `KerberosAuthBackendLdapConfig` | `vault_kerberos_auth_backend_ldap_config` | settings | `GET /auth/{kerberos_mount_path}/config/ldap` |
| `keymgmt.vault.hfl.dev/v1alpha1` `KeymgmtDistributeKey` | `vault_keymgmt_distribute_key` | upsert | `GET /{keymgmt_mount_path}/kms/{name}/key/{key_name}` |
| `keymgmt.vault.hfl.dev/v1alpha1` `KeymgmtKey` | `vault_keymgmt_key` | upsert | `GET /{keymgmt_mount_path}/key/{name}` |
| `keymgmt.vault.hfl.dev/v1alpha1` `KeymgmtKmsProvider` | `vault_keymgmt_aws_kms`, `vault_keymgmt_azure_kms`, `vault_keymgmt_gcp_kms` | upsert | `GET /{keymgmt_mount_path}/kms/{name}` |
| `kmip.vault.hfl.dev/v1alpha1` `KmipSecretBackend` | `vault_kmip_secret_backend` | settings | `GET /{kmip_mount_path}/config` |
| `kmip.vault.hfl.dev/v1alpha1` `KmipSecretCaGenerated` | `vault_kmip_secret_ca_generated` | upsert | `GET /{kmip_mount_path}/ca/{name}` |
| `kmip.vault.hfl.dev/v1alpha1` `KmipSecretCaImported` | `vault_kmip_secret_ca_imported` | upsert | `GET /{kmip_mount_path}/ca/{name}` |
| `kmip.vault.hfl.dev/v1alpha1` `KmipSecretListener` | `vault_kmip_secret_listener` | upsert | `GET /{kmip_mount_path}/listener/{name}` |
| `kmip.vault.hfl.dev/v1alpha1` `KmipSecretRole` | `vault_kmip_secret_role` | upsert | `GET /{kmip_mount_path}/scope/{scope}/role/{role}` |
| `kmip.vault.hfl.dev/v1alpha1` `KmipSecretScope` | `vault_kmip_secret_scope` | upsert | `GET /{kmip_mount_path}/scope` |
| `kubernetes.vault.hfl.dev/v1alpha1` `KubernetesAuthBackendConfig` | `vault_kubernetes_auth_backend_config` | settings | `GET /auth/{kubernetes_mount_path}/config` |
| `kubernetes.vault.hfl.dev/v1alpha1` `KubernetesAuthBackendRole` | `vault_kubernetes_auth_backend_role` | upsert | `GET /auth/{kubernetes_mount_path}/role/{name}` |
| `kubernetes.vault.hfl.dev/v1alpha1` `KubernetesSecretBackend` | `vault_kubernetes_secret_backend` | upsert | `GET /{kubernetes_mount_path}/config` |
| `kubernetes.vault.hfl.dev/v1alpha1` `KubernetesSecretBackendRole` | `vault_kubernetes_secret_backend_role` | upsert | `GET /{kubernetes_mount_path}/roles/{name}` |
| `kv.vault.hfl.dev/v1alpha1` `KvSecret` | `vault_generic_secret`, `vault_kv_secret` | upsert | `GET /{kv_v1_mount_path}/{path}` |
| `kv.vault.hfl.dev/v1alpha1` `KvSecretBackendV2` | `vault_kv_secret_backend_v2` | settings | `GET /{kv_v2_mount_path}/config` |
| `kv.vault.hfl.dev/v1alpha1` `KvSecretV2Metadata` | | settings | `GET /{kv_v2_mount_path}/metadata/{path}` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapAuthBackend` | `vault_ldap_auth_backend` | settings | `GET /auth/{ldap_mount_path}/config` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapAuthBackendGroup` | `vault_ldap_auth_backend_group` | upsert | `GET /auth/{ldap_mount_path}/groups/{name}` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapAuthBackendUser` | `vault_ldap_auth_backend_user` | upsert | `GET /auth/{ldap_mount_path}/users/{name}` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapSecretBackend` | `vault_ldap_secret_backend` | upsert | `GET /{ldap_mount_path}/config` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapSecretBackendDynamicRole` | `vault_ldap_secret_backend_dynamic_role` | upsert | `GET /{ldap_mount_path}/role/{name}` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapSecretBackendLibrarySet` | `vault_ad_secret_library`, `vault_ldap_secret_backend_library_set` | upsert | `GET /{ldap_mount_path}/library/{name}` |
| `ldap.vault.hfl.dev/v1alpha1` `LdapSecretBackendStaticRole` | `vault_ldap_secret_backend_static_role` | upsert | `GET /{ldap_mount_path}/static-role/{name}` |
| `managed.vault.hfl.dev/v1alpha1` `ManagedKey` | `vault_managed_keys` | upsert | `GET /sys/managed-keys/{type}/{name}` |
| `mfa.vault.hfl.dev/v1alpha1` `MfaDuo` | `vault_mfa_duo` | upsert | `GET /sys/mfa/method/duo/{name}` |
| `mfa.vault.hfl.dev/v1alpha1` `MfaOkta` | `vault_mfa_okta` | upsert | `GET /sys/mfa/method/okta/{name}` |
| `mfa.vault.hfl.dev/v1alpha1` `MfaPingid` | `vault_mfa_pingid` | upsert | `GET /sys/mfa/method/pingid/{name}` |
| `mfa.vault.hfl.dev/v1alpha1` `MfaTotp` | `vault_mfa_totp` | upsert | `GET /sys/mfa/method/totp/{name}` |
| `mongodbatlas.vault.hfl.dev/v1alpha1` `MongodbatlasSecretBackend` | `vault_mongodbatlas_secret_backend` | settings | `GET /{mongodbatlas_mount_path}/config` |
| `mongodbatlas.vault.hfl.dev/v1alpha1` `MongodbatlasSecretRole` | `vault_mongodbatlas_secret_role` | upsert | `GET /{mongodbatlas_mount_path}/roles/{name}` |
| `mount.vault.hfl.dev/v1alpha1` `Mount` | `vault_mount` | crud | `GET /sys/mounts/{id}` |
| `namespace.vault.hfl.dev/v1alpha1` `Namespace` | `vault_namespace` | upsert | `GET /sys/namespaces/{path}` |
| `nomad.vault.hfl.dev/v1alpha1` `NomadSecretBackend` | `vault_nomad_secret_backend` | upsert | `GET /{nomad_mount_path}/config/access` |
| `nomad.vault.hfl.dev/v1alpha1` `NomadSecretBackendLeaseConfig` | | upsert | `GET /{nomad_mount_path}/config/lease` |
| `nomad.vault.hfl.dev/v1alpha1` `NomadSecretRole` | `vault_nomad_secret_role` | upsert | `GET /{nomad_mount_path}/role/{name}` |
| `oauth.vault.hfl.dev/v1alpha1` `OauthResourceServerConfigProfile` | `vault_oauth_resource_server_config_profile` | upsert | `GET /sys/config/oauth-resource-server/{name}` |
| `oci.vault.hfl.dev/v1alpha1` `OciAuthBackend` | `vault_oci_auth_backend` | upsert | `GET /auth/{oci_mount_path}/config` |
| `oci.vault.hfl.dev/v1alpha1` `OciAuthBackendRole` | `vault_oci_auth_backend_role` | upsert | `GET /auth/{oci_mount_path}/role/{role}` |
| `okta.vault.hfl.dev/v1alpha1` `OktaAuthBackend` | `vault_okta_auth_backend` | settings | `GET /auth/{okta_mount_path}/config` |
| `okta.vault.hfl.dev/v1alpha1` `OktaAuthBackendGroup` | `vault_okta_auth_backend_group` | upsert | `GET /auth/{okta_mount_path}/groups/{name}` |
| `okta.vault.hfl.dev/v1alpha1` `OktaAuthBackendUser` | `vault_okta_auth_backend_user` | upsert | `GET /auth/{okta_mount_path}/users/{name}` |
| `os.vault.hfl.dev/v1alpha1` `OsSecretBackend` | `vault_os_secret_backend` | settings | `GET /{os_mount_path}/config` |
| `os.vault.hfl.dev/v1alpha1` `OsSecretBackendAccount` | `vault_os_secret_backend_account` | upsert | `GET /{os_mount_path}/hosts/{host_ref}/accounts/{name}` |
| `os.vault.hfl.dev/v1alpha1` `OsSecretBackendHost` | `vault_os_secret_backend_host` | upsert | `GET /{os_mount_path}/hosts/{name}` |
| `password.vault.hfl.dev/v1alpha1` `PasswordPolicy` | `vault_password_policy` | upsert | `GET /sys/policies/password/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendAcmeAccount` | `vault_pki_external_ca_secret_backend_acme_account` | upsert | `GET /{pki_external_ca_mount_path}/config/acme-account/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendDnsProviderAwsRoute53` | `vault_pki_external_ca_secret_backend_dns_provider_aws_route53` | upsert | `GET /{pki_external_ca_mount_path}/config/dns/aws-route53/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendDnsProviderAzure` | `vault_pki_external_ca_secret_backend_dns_provider_azure` | upsert | `GET /{pki_external_ca_mount_path}/config/dns/azure-dns/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendDnsProviderGcp` | `vault_pki_external_ca_secret_backend_dns_provider_gcp` | upsert | `GET /{pki_external_ca_mount_path}/config/dns/google-cloud-dns/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendDnsProviderRfc2136` | `vault_pki_external_ca_secret_backend_dns_provider_rfc2136` | upsert | `GET /{pki_external_ca_mount_path}/config/dns/rfc2136/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendOrder` | `vault_pki_external_ca_secret_backend_order` | crud | `GET /{pki_external_ca_mount_path}/role/{name}/order/{id}/status` |
| `pki.vault.hfl.dev/v1alpha1` `PkiExternalCaSecretBackendRole` | `vault_pki_external_ca_secret_backend_role` | upsert | `GET /{pki_external_ca_mount_path}/role/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendAcmeEab` | `vault_pki_secret_backend_acme_eab` | crud | `GET /{pki_mount_path}/eab/` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigAcme` | `vault_pki_secret_backend_config_acme` | settings | `GET /{pki_mount_path}/config/acme` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigAutoTidy` | `vault_pki_secret_backend_config_auto_tidy` | settings | `GET /{pki_mount_path}/config/auto-tidy` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigCa` | `vault_pki_secret_backend_config_ca` | crud | `GET /{pki_mount_path}/issuer/{issuer_ref}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigCluster` | `vault_pki_secret_backend_config_cluster` | settings | `GET /{pki_mount_path}/config/cluster` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigCmpv2` | `vault_pki_secret_backend_config_cmpv2` | settings | `GET /{pki_mount_path}/config/cmp` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigEst` | `vault_pki_secret_backend_config_est` | settings | `GET /{pki_mount_path}/config/est` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigIssuers` | `vault_pki_secret_backend_config_issuers` | settings | `GET /{pki_mount_path}/config/issuers` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigScep` | `vault_pki_secret_backend_config_scep` | settings | `GET /{pki_mount_path}/config/scep` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendConfigUrls` | `vault_pki_secret_backend_config_urls` | settings | `GET /{pki_mount_path}/config/urls` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendCrlConfig` | `vault_pki_secret_backend_crl_config` | settings | `GET /{pki_mount_path}/config/crl` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendExportKey` | `vault_pki_secret_backend_export_key` | crud | `GET /{pki_mount_path}/export/{id}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendIntermediateCertRequest` | `vault_pki_secret_backend_intermediate_cert_request` | crud | `GET /{pki_mount_path}/key/{key_ref}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendIntermediateSetSigned` | `vault_pki_secret_backend_intermediate_set_signed` | crud | `GET /{pki_mount_path}/issuer/{issuer_ref}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendIssuer` | `vault_pki_secret_backend_issuer` | upsert | `GET /{pki_mount_path}/issuer/{issuer_ref}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendKey` | `vault_pki_secret_backend_key` | upsert | `GET /{pki_mount_path}/key/{key_ref}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendKeyConfig` | | settings | `GET /{pki_mount_path}/config/keys` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendRole` | `vault_pki_secret_backend_role` | upsert | `GET /{pki_mount_path}/roles/{name}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendRootCert` | `vault_pki_secret_backend_root_cert` | crud | `GET /{pki_mount_path}/issuer/{issuer_ref}` |
| `pki.vault.hfl.dev/v1alpha1` `PkiSecretBackendWrappedKeyImport` | `vault_pki_secret_backend_wrapped_key_import` | crud | `GET /{pki_mount_path}/key/{id}` |
| `plugin.vault.hfl.dev/v1alpha1` `Plugin` | `vault_plugin` | upsert | `GET /sys/plugins/catalog/{type}/{name}` |
| `plugin.vault.hfl.dev/v1alpha1` `PluginPinnedVersion` | `vault_plugin_pinned_version` | upsert | `GET /sys/plugins/pins/{type}/{name}` |
| `plugin.vault.hfl.dev/v1alpha1` `PluginRuntime` | `vault_plugin_runtime` | upsert | `GET /sys/plugins/runtimes/catalog/{type}/{name}` |
| `policy.vault.hfl.dev/v1alpha1` `Policy` | `vault_policy` | upsert | `GET /sys/policies/acl/{name}` |
| `quota.vault.hfl.dev/v1alpha1` `QuotaConfig` | `vault_quota_config` | settings | `GET /sys/quotas/config` |
| `quota.vault.hfl.dev/v1alpha1` `QuotaLeaseCount` | `vault_quota_lease_count` | upsert | `GET /sys/quotas/lease-count/{name}` |
| `quota.vault.hfl.dev/v1alpha1` `QuotaRateLimit` | `vault_quota_rate_limit` | upsert | `GET /sys/quotas/rate-limit/{name}` |
| `rabbitmq.vault.hfl.dev/v1alpha1` `RabbitmqSecretBackend` | `vault_rabbitmq_secret_backend` | settings | `POST /{rabbitmq_mount_path}/config/connection` (never read) |
| `rabbitmq.vault.hfl.dev/v1alpha1` `RabbitmqSecretBackendLease` | | settings | `GET /{rabbitmq_mount_path}/config/lease` |
| `rabbitmq.vault.hfl.dev/v1alpha1` `RabbitmqSecretBackendRole` | `vault_rabbitmq_secret_backend_role` | upsert | `GET /{rabbitmq_mount_path}/roles/{name}` |
| `radius.vault.hfl.dev/v1alpha1` `RadiusAuthBackend` | `vault_radius_auth_backend` | settings | `GET /auth/{radius_mount_path}/config` |
| `radius.vault.hfl.dev/v1alpha1` `RadiusAuthBackendUser` | `vault_radius_auth_backend_user` | upsert | `GET /auth/{radius_mount_path}/users/{name}` |
| `raft.vault.hfl.dev/v1alpha1` `RaftAutopilot` | `vault_raft_autopilot` | settings | `GET /sys/storage/raft/autopilot/configuration` |
| `raft.vault.hfl.dev/v1alpha1` `RaftSnapshotAgentConfig` | `vault_raft_snapshot_agent_config` | upsert | `GET /sys/storage/raft/snapshot-auto/config/{name}` |
| `rgp.vault.hfl.dev/v1alpha1` `RgpPolicy` | `vault_rgp_policy` | upsert | `GET /sys/policies/rgp/{name}` |
| `rotation.vault.hfl.dev/v1alpha1` `RotationPolicy` | `vault_rotation_policy` | upsert | `GET /sys/policies/rotation/{name}` |
| `saml.vault.hfl.dev/v1alpha1` `SamlAuthBackend` | `vault_saml_auth_backend` | settings | `GET /auth/{saml_mount_path}/config` |
| `saml.vault.hfl.dev/v1alpha1` `SamlAuthBackendRole` | `vault_saml_auth_backend_role` | upsert | `GET /auth/{saml_mount_path}/role/{name}` |
| `scep.vault.hfl.dev/v1alpha1` `ScepAuthBackendRole` | `vault_scep_auth_backend_role` | upsert | `GET /auth/{scep_mount_path}/role/{name}` |
| `scim.vault.hfl.dev/v1alpha1` `ScimClient` | `vault_scim_client` | upsert | `GET /identity/scim/client/{client_name}` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncAssociation` | `vault_secrets_sync_association` | upsert | `GET /sys/sync/associations/destinations` (finds `{type}/{name}`) |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncAwsDestination` | `vault_secrets_sync_aws_destination` | upsert | `GET /sys/sync/destinations/aws-sm/{name}` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncAzureDestination` | `vault_secrets_sync_azure_destination` | upsert | `GET /sys/sync/destinations/azure-kv/{name}` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncConfig` | `vault_secrets_sync_config` | settings | `GET /sys/sync/config` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncGcpDestination` | `vault_secrets_sync_gcp_destination` | upsert | `GET /sys/sync/destinations/gcp-sm/{name}` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncGhDestination` | `vault_secrets_sync_gh_destination` | upsert | `GET /sys/sync/destinations/gh/{name}` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncGithubApp` | `vault_secrets_sync_github_apps` | upsert | `GET /sys/sync/github-apps/{name}` |
| `secrets.vault.hfl.dev/v1alpha1` `SecretsSyncVercelDestination` | `vault_secrets_sync_vercel_destination` | upsert | `GET /sys/sync/destinations/vercel-project/{name}` |
| `spiffe.vault.hfl.dev/v1alpha1` `SpiffeAuthBackendConfig` | `vault_spiffe_auth_backend_config` | settings | `GET /auth/{spiffe_mount_path}/config` |
| `spiffe.vault.hfl.dev/v1alpha1` `SpiffeAuthBackendRole` | `vault_spiffe_auth_backend_role` | upsert | `GET /auth/{spiffe_mount_path}/role/{name}` |
| `spiffe.vault.hfl.dev/v1alpha1` `SpiffeSecretBackendConfig` | `vault_spiffe_secret_backend_config` | settings | `GET /{spiffe_mount_path}/config` |
| `spiffe.vault.hfl.dev/v1alpha1` `SpiffeSecretBackendRole` | `vault_spiffe_secret_backend_role` | upsert | `GET /{spiffe_mount_path}/role/{name}` |
| `ssh.vault.hfl.dev/v1alpha1` `SshSecretBackendCa` | `vault_ssh_secret_backend_ca` | upsert | `GET /{ssh_mount_path}/config/ca` |
| `ssh.vault.hfl.dev/v1alpha1` `SshSecretBackendRole` | `vault_ssh_secret_backend_role` | upsert | `GET /{ssh_mount_path}/roles/{role}` |
| `ssh.vault.hfl.dev/v1alpha1` `SshSecretBackendZeroAddressConfig` | | upsert | `GET /{ssh_mount_path}/config/zeroaddress` |
| `sys.vault.hfl.dev/v1alpha1` `SysClientCountRetention` | | settings | `GET /sys/internal/counters/config` |
| `sys.vault.hfl.dev/v1alpha1` `SysConfigCors` | `vault_sys_config_cors` | upsert | `GET /sys/config/cors` |
| `sys.vault.hfl.dev/v1alpha1` `SysKeyRotationConfig` | | settings | `GET /sys/rotate/config` |
| `terraform.vault.hfl.dev/v1alpha1` `TerraformCloudSecretBackend` | `vault_terraform_cloud_secret_backend` | upsert | `GET /{terraform_mount_path}/config` |
| `terraform.vault.hfl.dev/v1alpha1` `TerraformCloudSecretRole` | `vault_terraform_cloud_secret_role` | upsert | `GET /{terraform_mount_path}/role/{name}` |
| `token.vault.hfl.dev/v1alpha1` `Token` | `vault_token` | crud | `POST /auth/token/lookup-accessor` |
| `token.vault.hfl.dev/v1alpha1` `TokenAuthBackendRole` | `vault_token_auth_backend_role` | upsert | `GET /auth/token/roles/{role_name}` |
| `totp.vault.hfl.dev/v1alpha1` `TotpSecretBackendKey` | | upsert | `GET /{totp_mount_path}/keys/{name}` |
| `tpm.vault.hfl.dev/v1alpha1` `TpmAuthBackendConfig` | `vault_tpm_auth_backend_config` | settings | `GET /auth/{tpm_mount_path}/config` |
| `tpm.vault.hfl.dev/v1alpha1` `TpmAuthBackendRole` | `vault_tpm_auth_backend_role` | upsert | `GET /auth/{tpm_mount_path}/role/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformAlphabet` | `vault_transform_alphabet` | upsert | `GET /{transform_mount_path}/alphabet/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformKeyConfiguration` | `vault_transform_key_configuration` | settings | `GET /{transform_mount_path}/tokenization/keys/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformRole` | `vault_transform_role` | upsert | `GET /{transform_mount_path}/role/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTemplate` | `vault_transform_template` | upsert | `GET /{transform_mount_path}/template/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformation` | `vault_transform_transformation` | upsert | `GET /{transform_mount_path}/transformation/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformationFpe` | `vault_transform_transformation_fpe` | upsert | `GET /{transform_mount_path}/transformation/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformationFpeImportedKey` | `vault_transform_transformation_fpe_imported_key` | crud | `GET /{transform_mount_path}/transformation/{id}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformationMasking` | `vault_transform_transformation_masking` | upsert | `GET /{transform_mount_path}/transformation/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformationTokenization` | `vault_transform_transformation_tokenization` | upsert | `GET /{transform_mount_path}/transformations/tokenization/{name}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformationTokenizationImportedKey` | `vault_transform_transformation_tokenization_imported_key` | crud | `GET /{transform_mount_path}/transformations/tokenization/{id}` |
| `transform.vault.hfl.dev/v1alpha1` `TransformTransformationTokenizationStore` | `vault_transform_transformation_tokenization_store` | upsert | `GET /{transform_mount_path}/stores/{name}` |
| `transit.vault.hfl.dev/v1alpha1` `TransitSecretBackendCacheConfig` | `vault_transit_secret_cache_config` | settings | `GET /{transit_mount_path}/cache-config` |
| `transit.vault.hfl.dev/v1alpha1` `TransitSecretBackendImportedKey` | `vault_transit_secret_backend_imported_key` | crud | `GET /{transit_mount_path}/keys/{id}` |
| `transit.vault.hfl.dev/v1alpha1` `TransitSecretBackendKey` | `vault_transit_secret_backend_key` | upsert | `GET /{transit_mount_path}/keys/{name}` |
| `transit.vault.hfl.dev/v1alpha1` `TransitSecretBackendKeyConfig` | | settings | `GET /{transit_mount_path}/config/keys` |
| `userpass.vault.hfl.dev/v1alpha1` `UserpassAuthBackendUser` | `vault_userpass_auth_backend_user` | upsert | `GET /auth/{userpass_mount_path}/users/{username}` |

## Not covered

<!-- BEGIN generated: not covered (krmgen.py, from vendor.yaml hardBlocks and draftNotes) -->
13 of the 221 Terraform gap types have no kind: 13 are not built (`hardBlocks` in `hack/gen/vendor.yaml`).

| Terraform | Status | Why |
| --- | --- | --- |
| `vault_ad_secret_backend` | not built | Removed from Vault: the Active Directory secrets engine is under "Removed" on Vault's deprecation page (announced March 2023, removal CY25 Q1); `vault_ldap_secret_backend` and its static roles replace it. |
| `vault_ad_secret_role` | not built | Removed from Vault: the Active Directory secrets engine is under "Removed" on Vault's deprecation page (announced March 2023, removal CY25 Q1); `vault_ldap_secret_backend` and its static roles replace it. |
| `vault_approle_auth_backend_login` | not built | A login, which issues a token (Terraform keeps the token and looks it up); not a resource to manage. |
| `vault_aws_auth_backend_login` | not built | A login, which issues a token (Terraform keeps the token and looks it up); not a resource to manage. |
| `vault_aws_auth_backend_role_tag` | not built | `POST .../role/:role/tag` answers a signed tag Vault keeps nowhere; Terraform's read and delete do nothing. |
| `vault_keymgmt_key_rotate` | not built | One `POST .../rotate` or `.../replicate`; Terraform's destroy does nothing ("rotation is permanent", "replication is not a physical resource"). |
| `vault_keymgmt_replicate_key` | not built | One `POST .../rotate` or `.../replicate`; Terraform's destroy does nothing ("rotation is permanent", "replication is not a physical resource"). |
| `vault_pki_external_ca_secret_backend_order_certificate` | not built | A lookup (`GET .../order/:id/fetch-cert` of a completed order); it writes nothing. |
| `vault_pki_external_ca_secret_backend_order_challenge_fulfilled` | not built | One `POST .../fulfilled-challenge`; Terraform reads and deletes nothing. |
| `vault_pki_secret_backend_cert` | not built | Issues a certificate (`.../issue/:role`, `.../sign/:role`, `.../root/sign-intermediate`); Terraform reads nothing back (only checks the mount and its renewal window) and revokes on destroy if asked. |
| `vault_pki_secret_backend_root_sign_intermediate` | not built | Issues a certificate (`.../issue/:role`, `.../sign/:role`, `.../root/sign-intermediate`); Terraform reads nothing back (only checks the mount and its renewal window) and revokes on destroy if asked. |
| `vault_pki_secret_backend_sign` | not built | Issues a certificate (`.../issue/:role`, `.../sign/:role`, `.../root/sign-intermediate`); Terraform reads nothing back (only checks the mount and its renewal window) and revokes on destroy if asked. |
| `vault_terraform_cloud_secret_creds` | not built | `GET .../creds/:role` issues an HCP Terraform token under a lease; Terraform looks the lease up and revokes it. Not a resource to manage. |
<!-- END generated: not covered -->

Five paths of Vault's API have no kind and count as gaps in
[`docs/coverage`](docs/coverage/README.md):

| Path | Why there is no kind |
| --- | --- |
| `/{kv_v2_mount_path}/data/{path}` | Not built yet. |
| `/auth/{centrify_mount_path}/config` | The Centrify login is not in Vault 2.2.2's plugin catalog, so nothing answers it. |
| `/cubbyhole/{path}` | Private to the token that writes it: only this controller could read it. |
| `/sys/loggers/{name}` | A log level lasts until the Vault server restarts, on that server alone. |
| `/sys/raw/{path}` | Vault's own storage, off unless the server's configuration turns it on. |

Paths that are not resources of their own, such as a login or a second name
for one that has a kind, are not counted. `excludePathPrefixes` in
`hack/gen/vendor.yaml` lists each with its reason.

A root CA (`PkiSecretBackendRootCert`) is the issuer Vault makes: deleting
the object deletes that issuer (`DELETE .../issuer/:id`), not the mount's
whole CA as Terraform's `DELETE .../root` did before multiple issuers.
`PkiSecretBackendConfigCa` and `PkiSecretBackendIntermediateSetSigned` are
read as the first issuer their import made, and
`PkiSecretBackendIntermediateCertRequest` as the key it made (its CSR and,
`exported`, private key go to `spec.writeSecretRef`); like Terraform's
resources, deleting them leaves what they made. An AppRole SecretID is
`ApproleAuthBackendRoleSecretId` (Vault makes it; it goes to
`spec.writeSecretRef`) or `ApproleAuthBackendRoleCustomSecretId` (you set
it); response wrapping (`wrapping_ttl`) is not covered. `GenericEndpoint`
writes any path (`spec.path`, the other spec fields its body), compares
only what the read answers, and always reads and deletes the path
(Terraform's `disable_read` and `disable_delete` have no counterpart).

`Token` (`vault_token`) makes a token with `POST /auth/token/create`; the
token is answered once and goes to `spec.writeSecretRef`. It is read back
by `POST /auth/token/lookup-accessor` and revoked with the object. Only
what the lookup answers as written is compared (`meta`, `renewable`,
`type`); the rest is sent once. It is not renewed (Terraform's
`renew_min_lease`), cannot be made with a token role
(`/auth/token/create/:role_name`), and a change to any field means a new
token: delete and re-create the object.

`DatabaseSecretsMount` (`vault_database_secrets_mount`) makes the mount
(`type: database`) and holds every connection in it: one in the mount and
not in the spec is deleted, and deleting the object deletes the mount and
its connections. The mount's own fields are set only when it is made.
Connections' passwords are in the spec (`spec.secretRefs` fills only
top-level fields). The same desired state is also vault-config-operator's
SecretEngineMount and DatabaseSecretEngineConfig: use one or the other for
a mount.

## Reading back

A read that gives a field back in another form than it was written is not
compared: the field is sent again only when the spec changes. Vault sorts
and lowercases some lists: write the LDAP and RADIUS users' `policies`
(and the Google Cloud KMS engine's `scopes`) sorted and in lower case, or
every resync sees drift and writes them again. The KV version 2 engine
reads `delete_version_after` back in Go's long form: write `1h0m0s`, not
`1h`.

## For agents (MCP)

`cmd/mcp` serves this repository's kinds over the Model Context Protocol
(stdio), from `types.yaml`, `config/crds` and the live tests' records.
`.mcp.json` registers it, so an agent session opened in this repository
has it without setup. Elsewhere, run it from the repository root:

```sh
go run ./cmd/mcp
```

Its tools: `list_kinds`, `find_kinds_for_terraform`, `describe_kind` (every
field, the REST calls, the live record), `example` (the live-tested spec
where there is one), `validate_manifest` (the CRD schema, as the API server
checks it) and `plan_on_fake` (the controller run against the fake API,
with every REST call it makes). Nothing it does reaches the real API.
krm-rest-runtime's README ("For agents") has the details.

## Regenerate

```sh
hack/gen/generate.sh   # needs python3 + pyyaml, and krm-rest-runtime beside this repo
go test ./...
```
