"""Report each reviewed security-critical function; do not hide weak functions in an average."""
import json
import pathlib
import re
import sys

CRITICAL = {
    "main.go": ("presetIdentity", "endpoint", "validate", "bindingVersion", "seal",
                "unseal", "privateDir", "safeParents", "readPrivate", "strictJSON",
                "uniqueJSON", "writeAtomic", "newApp", "envFor", "readState",
                "inspectSettings", "checkSettings", "validateArgs", "safeClaude"),
    "catalog.go": ("validateCredential", "rejectRemovedModels"),
    "catalog_signed.go": ("verifyMetadata", "readMetadataInput"),
    "catalog_versions.go": ("validateMetadataVersions", "advanceMetadataVersions"),
    "context.go": ("validateContextBounds", "applyContext"),
    "context_dynamic.go": ("recommendDynamicContext", "revalidateDynamicSession"),
    "public_transport.go": ("allowedPublicRequest", "RoundTrip"),
}

def read(path):
    rows = {}
    for line in path.read_text().splitlines():
        m = re.match(r".*/([^/]+\.go):\d+:\s+(\S+)\s+([\d.]+)%$", line)
        if m:
            rows[(m[1], m[2])] = float(m[3])
    return rows

def main():
    root = pathlib.Path(sys.argv[1])
    unit = read(root / "functions.txt")
    combined = read(root / "combined-functions.txt")
    rows = []
    for file, names in CRITICAL.items():
        for name in names:
            key = (file, name)
            if key not in unit or key not in combined:
                raise SystemExit(f"missing critical function {key}")
            rows.append({"file": file, "function": name, "unit_pct": unit[key],
                         "combined_pct": combined[key], "unit_target_met": unit[key] >= 90,
                         "combined_target_met": combined[key] >= 90})
    report = {"target_pct": 90, "functions": rows,
              "unit_pass": sum(x["unit_target_met"] for x in rows),
              "combined_pass": sum(x["combined_target_met"] for x in rows),
              "total": len(rows)}
    (root / "critical.json").write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
