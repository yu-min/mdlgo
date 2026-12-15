#!/usr/bin/env python3
"""Keep the full SAST signal; accept only explicitly reviewed source-bound findings."""
import collections
import json
import pathlib
import subprocess
import sys

root = pathlib.Path(__file__).resolve().parent.parent
report_path = pathlib.Path(sys.argv[1])
if not report_path.is_file():
    raise SystemExit("gosec report missing; scan not verified")
report = json.loads(report_path.read_text())
policy = json.loads((root / "tools/sast-reviewed.json").read_text())
if policy["schema"] != 1 or policy["scanner"] != "gosec v2.30.0":
    raise SystemExit("unrecognized SAST review policy")
approved = {}
for item in policy["findings"]:
    key = (item["file"], item["line"], item["rule"])
    if key in approved or not item["rationale"]:
        raise SystemExit("duplicate or incomplete SAST review entry")
    approved[key] = item
issues = report.get("Issues") or []
errors = report.get("Golang errors") or {}
stats = report.get("Stats")
if not isinstance(stats, dict) or int(stats.get("files", 0)) < 1:
    raise SystemExit("SAST report has no scanned files")
print("gosec metrics:", stats)
print("gosec issue severities:", dict(collections.Counter(x.get("severity") for x in issues)))
seen = set()
unreviewed = 0
for issue in issues:
    try:
        path = pathlib.Path(issue["file"])
        if not path.is_absolute():
            path = root / path
        rel = path.resolve().relative_to(root).as_posix()
        line = int(str(issue["line"]).split("-")[0])
        key = (rel, line, issue["rule_id"])
        item = approved.get(key)
        blob = subprocess.check_output(["git", "hash-object", "--", str(path)], cwd=root, text=True).strip()
        reviewed = item is not None and item["blob"] == blob and key not in seen
    except (KeyError, ValueError, OSError, subprocess.CalledProcessError):
        reviewed = False
        key = ("unresolved", 0, str(issue.get("rule_id")))
    print("REVIEWED residual:" if reviewed else "UNREVIEWED:", key, issue.get("severity"), issue.get("confidence"))
    if reviewed:
        seen.add(key)
    else:
        unreviewed += 1
unused = set(approved) - seen
for key in sorted(unused):
    print("review record not observed in this scan:", key)
print("reviewed:", len(seen), "unreviewed:", unreviewed, "Go error groups:", len(errors), "scanner exit:", sys.argv[2])
# A scanner exit 1 with findings is expected. All other failures block.
rc = int(sys.argv[2])
if unreviewed or errors or rc not in (0, 1) or (rc == 1 and not issues):
    raise SystemExit(1)
print("PASS scoped development SAST review gate; raw findings remain visible; independent audit pending")
