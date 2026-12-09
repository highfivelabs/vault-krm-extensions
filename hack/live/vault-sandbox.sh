#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# A Vault dev server in a kind cluster: no account, no secret, a known root
# token. The live tests point at it (task live:vault); so can a person
# applying the samples by hand.
#
#   hack/live/vault-sandbox.sh up      # cluster, Vault, the samples' mounts
#   hack/live/vault-sandbox.sh creds   # the credentials JSON KRM_LIVE_CREDS takes
#   hack/live/vault-sandbox.sh run     # up, then TestEveryKindLive (-tags live)
#   hack/live/vault-sandbox.sh down    # delete the cluster
#
# Dev mode keeps everything in memory: down (or a pod restart) forgets it.
# Enterprise-only plugins (namespaces, Sentinel, MFA enforcement on Enterprise
# paths) are not in the open-source image and stay out of scope.
set -o errexit -o nounset -o pipefail
cd "$(dirname "$0")/../.."

cluster=${VAULT_SANDBOX_CLUSTER:-hfl-live-vault}
image=${VAULT_IMAGE:-hashicorp/vault:2.2.2}
port=${VAULT_PORT:-18200}
raft_port=${VAULT_RAFT_PORT:-18201}
ldap_image=${LDAP_IMAGE:-osixia/openldap:1.5.0}
# The dev server's root token: not a secret, the server listens on 127.0.0.1
# only. Not a plain word: cassettes replace the token wherever it appears, so
# "root" would also replace the /root/ of a PKI path and namespace_id "root",
# and those calls would never replay.
token=hfl-live-dev-root-7c1e
addr="http://127.0.0.1:${port}"
ctx="kind-${cluster}"
raft_state=.vault-sandbox-raft # the Raft server's root token (gitignored)

# The mounts the generated samples name, so `kubectl apply` of a sample works
# as is. The live tests make their own per-run mounts (hack/live/live.yaml).
mounts=(
  "sys/mounts/example-kv-v1-mount-path:{\"type\":\"kv\",\"options\":{\"version\":\"1\"}}"
  "sys/mounts/example-pki-mount-path:{\"type\":\"pki\"}"
  "sys/mounts/example-transit-mount-path:{\"type\":\"transit\"}"
  "sys/auth/example-userpass-mount-path:{\"type\":\"userpass\"}"
  "sys/auth/example-aws-mount-path:{\"type\":\"aws\"}"
)

vault() { # METHOD PATH [BODY]
  curl -fsS -X "$1" -H "X-Vault-Token: ${token}" ${3:+-d "$3"} "${addr}/v1/$2"
}

up() {
  if ! kind get clusters 2>/dev/null | grep -qx "$cluster"; then
    kind create cluster --name "$cluster" --wait 120s --config - <<EOF
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraPortMappings:
  - {containerPort: 30820, hostPort: ${port}, listenAddress: "127.0.0.1"}
  - {containerPort: 30821, hostPort: ${raft_port}, listenAddress: "127.0.0.1"}
EOF
  fi
  kubectl --context "$ctx" apply -f - >/dev/null <<EOF
apiVersion: apps/v1
kind: Deployment
metadata: {name: vault, namespace: default, labels: {app: vault}}
spec:
  replicas: 1
  selector: {matchLabels: {app: vault}}
  template:
    metadata: {labels: {app: vault}}
    spec:
      containers:
      - name: vault
        image: ${image}
        # A plugin directory holding one stand-in file, so the Plugin kind can
        # register a catalog entry (registration checks the file and its
        # SHA-256; nothing runs it until a mount uses it).
        command: [sh, -c]
        args:
        - mkdir -p /vault/plugins && printf '#!/bin/sh\\nexit 1\\n' > /vault/plugins/hfl-live-plugin &&
          chmod 755 /vault/plugins/hfl-live-plugin && exec docker-entrypoint.sh server -dev
        env:
        - {name: VAULT_LOCAL_CONFIG, value: '{"plugin_directory": "/vault/plugins"}'}
        - {name: VAULT_DEV_ROOT_TOKEN_ID, value: ${token}}
        - {name: VAULT_DEV_LISTEN_ADDRESS, value: "0.0.0.0:8200"}
        - {name: SKIP_SETCAP, value: "true"}
        ports: [{containerPort: 8200}]
        readinessProbe:
          httpGet: {path: /v1/sys/health, port: 8200}
          periodSeconds: 2
---
apiVersion: v1
kind: Service
metadata: {name: vault, namespace: default}
spec:
  type: NodePort
  selector: {app: vault}
  ports: [{port: 8200, targetPort: 8200, nodePort: 30820}]
EOF
  backends
  kubectl --context "$ctx" rollout status deploy/vault --timeout=180s >/dev/null
  for _ in $(seq 60); do
    curl -fsS "${addr}/v1/sys/health" >/dev/null 2>&1 && break
    sleep 1
  done
  curl -fsS "${addr}/v1/sys/health" >/dev/null
  local have m path body
  have=$(vault GET sys/mounts)$(vault GET sys/auth)
  for m in "${mounts[@]}"; do
    path=${m%%:*} body=${m#*:}
    grep -q "\"${path#sys/*/}/\"" <<<"$have" || vault POST "$path" "$body" >/dev/null
  done
  echo "vault: ${addr} (root token '${token}', kind context ${ctx})" >&2
}

# The servers some kinds need beside the dev server: OpenLDAP (LDAP service
# account libraries) and a second Vault on Integrated Storage (Raft
# autopilot), which dev mode's memory storage lacks. Both keep nothing on
# disk; their passwords are for the sandbox only.
backends() {
  kubectl --context "$ctx" apply -f - >/dev/null <<EOF
apiVersion: apps/v1
kind: Deployment
metadata: {name: openldap, namespace: default}
spec:
  selector: {matchLabels: {app: openldap}}
  template:
    metadata: {labels: {app: openldap}}
    spec:
      containers:
      - name: openldap
        image: ${ldap_image}
        env: [{name: LDAP_ADMIN_PASSWORD, value: hfl-live-not-a-secret}]
        readinessProbe:
          exec: {command: [ldapsearch, -x, -H, "ldap://127.0.0.1", -D, "cn=admin,dc=example,dc=org", -w, hfl-live-not-a-secret, -b, "dc=example,dc=org", -s, base]}
          periodSeconds: 2
---
apiVersion: v1
kind: Service
metadata: {name: openldap, namespace: default}
spec: {selector: {app: openldap}, ports: [{port: 389}]}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: vault-raft, namespace: default}
spec:
  selector: {matchLabels: {app: vault-raft}}
  template:
    metadata: {labels: {app: vault-raft}}
    spec:
      containers:
      - name: vault
        image: ${image}
        command: [sh, -c]
        args: ["mkdir -p /tmp/raft && exec vault server -config=/vault/config-raft/vault.json"]
        env: [{name: SKIP_SETCAP, value: "true"}]
        volumeMounts: [{name: config, mountPath: /vault/config-raft}]
        ports: [{containerPort: 8200}]
        readinessProbe: {tcpSocket: {port: 8200}, periodSeconds: 2}
      volumes: [{name: config, configMap: {name: vault-raft}}]
---
apiVersion: v1
kind: ConfigMap
metadata: {name: vault-raft, namespace: default}
data:
  vault.json: |
    {"storage": {"raft": {"path": "/tmp/raft", "node_id": "n1"}},
     "listener": {"tcp": {"address": "0.0.0.0:8200", "tls_disable": true}},
     "api_addr": "http://127.0.0.1:8200", "cluster_addr": "http://127.0.0.1:8201", "disable_mlock": true}
---
apiVersion: v1
kind: Service
metadata: {name: vault-raft, namespace: default}
spec:
  type: NodePort
  selector: {app: vault-raft}
  ports: [{port: 8200, targetPort: 8200, nodePort: 30821}]
EOF
  local d
  for d in openldap vault-raft; do
    kubectl --context "$ctx" rollout status "deploy/$d" --timeout=300s >/dev/null
  done
  # The service accounts the LDAP library sets lend.
  local ldap=(kubectl --context "$ctx" exec -i deploy/openldap --) bind=(-x -H ldap://127.0.0.1 -D cn=admin,dc=example,dc=org -w hfl-live-not-a-secret)
  # The image restarts slapd once after its first boot, so try again until the
  # accounts are there.
  for _ in $(seq 60); do
    "${ldap[@]}" ldapsearch "${bind[@]}" -b cn=hfl-live-b,ou=people,dc=example,dc=org >/dev/null 2>&1 </dev/null && break
    {
      printf 'dn: ou=people,dc=example,dc=org\nobjectClass: organizationalUnit\nou: people\n'
      local u
      for u in hfl-live-a hfl-live-b; do
        printf '\ndn: cn=%s,ou=people,dc=example,dc=org\nobjectClass: person\ncn: %s\nsn: %s\nuserPassword: hfl-live-not-a-secret\n' "$u" "$u" "$u"
      done
    } | "${ldap[@]}" ldapadd -c "${bind[@]}" >/dev/null 2>&1 || true
    sleep 2
  done
  "${ldap[@]}" ldapsearch "${bind[@]}" -b cn=hfl-live-b,ou=people,dc=example,dc=org >/dev/null </dev/null
  # Initialize and unseal the Raft server once; its root token is kept in the
  # checkout (gitignored) for creds.
  local raft="http://127.0.0.1:${raft_port}/v1" init
  for _ in $(seq 60); do curl -s -o /dev/null "${raft}/sys/init" && break; sleep 1; done
  if curl -fsS "${raft}/sys/init" | grep -q '"initialized":false'; then
    init=$(curl -fsS -X PUT -d '{"secret_shares":1,"secret_threshold":1}' "${raft}/sys/init")
    (umask 077 && jq -r .root_token <<<"$init" >"$raft_state")
    curl -fsS -X PUT -d "{\"key\":\"$(jq -r '.keys[0]' <<<"$init")\"}" "${raft}/sys/unseal" >/dev/null
  fi
  for _ in $(seq 60); do curl -fsS -o /dev/null "${raft}/sys/health" 2>/dev/null && break; sleep 1; done
  curl -fsS -o /dev/null "${raft}/sys/health"
}

down() {
  kind delete cluster --name "$cluster"
  rm -f "$raft_state"
}

creds() {
  local adc="${GOOGLE_APPLICATION_CREDENTIALS:-$HOME/.config/gcloud/application_default_credentials.json}"
  python3 -c 'import json, os, sys
token, addr, raft_addr, raft_state, adc = sys.argv[1:]
c = {"token": token, "baseURL": addr + "/v1", "raftURL": raft_addr + "/v1"}
if os.path.exists(raft_state):
    c["raftToken"] = open(raft_state).read().strip()
if os.path.exists(adc):
    c["gcpCredentials"] = open(adc).read()
print(json.dumps(c))' "$token" "$addr" "http://127.0.0.1:${raft_port}" "$raft_state" "$adc"
}

run() {
  up
  local status=0
  KRM_LIVE=1 KRM_LIVE_CREDS="$(creds)" \
    go test -tags live -run '^TestEveryKindLive$' -count=1 -v . "$@" || status=$?
  [[ -f hack/live/records.json ]] && cat hack/live/records.json
  return "$status"
}

case "${1:-}" in
  up) up ;;
  down) down ;;
  creds) creds ;;
  run) shift; run "$@" ;;
  *) echo "usage: $0 up|down|creds|run [go test args]" >&2; exit 2 ;;
esac
