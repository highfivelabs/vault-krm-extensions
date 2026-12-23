#!/usr/bin/env python3
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""Write the manager's rules for its own kinds into config/rbac/rbac.yaml.

  rbac.py <repository root>

One set of rules per API group, from the CRDs in config/crds, between the
"kinds" markers. A kind with a CRD and no rule here is installed but never
reconciled: the manager may not watch it. Connections are only read; their
rule, and the rest of the file, is written by hand.
"""
import glob
import os
import sys

import yaml

BEGIN = "# BEGIN generated: kinds (hack/gen/rbac.py, from config/crds)\n"
END = "# END generated: kinds\n"
VERBS = (("", "get, list, watch, update, patch"), ("/status", "get, update, patch"), ("/finalizers", "update"))


def main():
    root = sys.argv[1]
    groups = {}
    for path in glob.glob(os.path.join(root, "config", "crds", "*.yaml")):
        with open(path) as f:
            crd = yaml.load(f, getattr(yaml, "CSafeLoader", yaml.SafeLoader))
        if crd.get("kind") != "CustomResourceDefinition" or crd["spec"]["names"]["kind"] == "Connection":
            continue
        groups.setdefault(crd["spec"]["group"], []).append(crd["spec"]["names"]["plural"])
    if not groups:
        sys.exit("rbac.py: no CRDs in config/crds")
    rules = ""
    for group, plurals in sorted(groups.items()):
        for sub, verbs in VERBS:
            rules += f"- apiGroups: [{group}]\n  resources:\n"
            rules += "".join(f"  - {p}{sub}\n" for p in sorted(plurals))
            rules += f"  verbs: [{verbs}]\n"
    file = os.path.join(root, "config", "rbac", "rbac.yaml")
    with open(file) as f:
        text = f.read()
    if text.count(BEGIN) != 1 or text.count(END) != 1:
        sys.exit(f"rbac.py: {file} needs the kinds markers once each")
    head, rest = text.split(BEGIN)
    with open(file, "w") as f:
        f.write(head + BEGIN + rules + END + rest.split(END)[1])


if __name__ == "__main__":
    main()
