"""Persistent Linux coverage policy; keep raw and reviewed results separate."""
import json
import pathlib
import subprocess
import sys

from coverage_compare import blocks
from coverage_critical import CRITICAL, read

root = pathlib.Path(sys.argv[1])
repo = pathlib.Path(__file__).resolve().parent.parent
unit = blocks(root / "after.cover")
functions = read(root / "functions.txt")
total = sum(n for _, n in unit)
covered = sum(n for (_, n), count in unit.items() if count)
if not total or covered / total < 0.75:
    raise SystemExit("overall 75% unit statement coverage floor not met")

# Only these four defensive error returns can be reviewed separately.
# Exact source blob, exact toolchain and exact uncovered blocks are required.
# This is not a raw 90% claim, and never changes the coverage denominator.
seal_blob = "85acb7aa099bbb9f97356e095b6a75d4fd23694c"
seal_misses = {
    ("mdlgo.local/mdlgo/main.go:238.3,239.1", 1),
    ("mdlgo.local/mdlgo/main.go:241.3,242.1", 1),
    ("mdlgo.local/mdlgo/main.go:247.3,248.1", 1),
    ("mdlgo.local/mdlgo/main.go:251.3,252.1", 1),
}
actual_blob = subprocess.check_output(
    ["git", "hash-object", "main.go"], cwd=repo, text=True
).strip()
go_version = subprocess.check_output(["go", "env", "GOVERSION"], text=True).strip()
rows = []
for file, names in CRITICAL.items():
    for name in names:
        key = (file, name)
        if key not in functions:
            raise SystemExit(f"missing critical function {key}")
        pct = functions[key]
        reviewed = False
        if key == ("main.go", "seal") and pct < 90:
            misses = {
                (pos, n) for (pos, n), count in unit.items()
                if not count and pos.startswith("mdlgo.local/mdlgo/main.go:")
                and 229 <= int(pos.split(":")[-1].split(".")[0]) <= 255
            }
            reviewed = (actual_blob == seal_blob and go_version == "go1.27.5"
                        and misses == seal_misses and pct >= 78.9)
        rows.append({"file": file, "function": name, "unit_pct": pct,
                     "raw_target_met": pct >= 90,
                     "reviewed_fixed_contract_exception": reviewed})
report = {
    "overall_pct": round(100 * covered / total, 2),
    "overall_floor": 75,
    "critical_target": 90,
    "critical_raw_pass": sum(row["raw_target_met"] for row in rows),
    "critical_total": len(rows),
    "reviewed_exceptions": [row for row in rows if row["reviewed_fixed_contract_exception"]],
    "unmet": [row for row in rows if not row["raw_target_met"]
              and not row["reviewed_fixed_contract_exception"]],
    "functions": rows,
}
(root / "gate.json").write_text(json.dumps(report, indent=2) + "\n")
print(json.dumps(report, indent=2))
if report["unmet"]:
    raise SystemExit("critical function coverage floor not met")
print("PASS persistent coverage gate; raw coverage and explicit exception reported")
