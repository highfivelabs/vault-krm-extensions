#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Regenerate types.yaml, config/crds, config/rbac and zz_generated.report.md from the
# pinned specs. RUNTIME is a krm-rest-runtime checkout (default: ../krm-rest-runtime).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) root=$(cd "$here/../.." && pwd)
runtime=${RUNTIME:-$root/../krm-rest-runtime}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# Local patches until krm-rest-runtime selects API-only kinds itself (HFL-1640).
cp -R "$runtime/gen" "$work/gen"
patch -s -F 0 -d "$work" -p1 < "$here/krmgen-api-kinds.patch"
patch -s -F 0 -d "$work" -p1 < "$here/krmgen-api-constraints.patch"
"$here/fetch-specs.sh"
python3 "$work/gen/krmgen.py" "$here/vendor.yaml" "$root"
python3 "$runtime/gen/examples.py" "$root"
python3 "$here/rbac.py" "$root"
