"""Compare pinned-Go statement coverage for a test-only work package."""
import collections
import json
import pathlib
import re
import sys


def tests(path):
    return set(re.findall(r"^(?:Test|Fuzz|Benchmark)\w+$", path.read_text(), re.M))


def blocks(path):
    lines = path.read_text().splitlines()
    if lines[0] != "mode: set":
        raise ValueError("expected set-mode coverage")
    result = {}
    for line in lines[1:]:
        pos, n, count = line.rsplit(" ", 2)
        key = (pos, int(n))
        result[key] = max(result.get(key, 0), int(count))
    return result


def summarize(data):
    result = collections.defaultdict(lambda: [0, 0])
    for (pos, n), count in data.items():
        file = pos.rsplit(":", 1)[0]
        result[file][0] += n if count else 0
        result[file][1] += n
    return result


def main():
    root = pathlib.Path(sys.argv[1])
    a, b = tests(root / "before.list"), tests(root / "after.list")
    old, new = blocks(root / "before.cover"), blocks(root / "after.cover")
    if old.keys() != new.keys():
        raise SystemExit("production coverage block inventory changed")
    lost = [k for k in old if old[k] and not new[k]]
    before, after = summarize(old), summarize(new)
    modules = []
    for file, (covered, total) in sorted(after.items()):
        prev = before[file][0]
        modules.append({
            "file": file, "statements": total, "covered_before": prev,
            "covered_after": covered, "before_pct": round(100 * prev / total, 2),
            "after_pct": round(100 * covered / total, 2),
        })
    total = sum(n for _, n in old)
    old_count = sum(k[1] for k, v in old.items() if v)
    new_count = sum(k[1] for k, v in new.items() if v)
    report = {
        "tests_before": len(a), "tests_after": len(b),
        "lost_tests": sorted(a - b), "added_tests": sorted(b - a),
        "covered_before": old_count, "covered_after": new_count,
        "statements": total, "before_pct": round(100 * old_count / total, 2),
        "after_pct": round(100 * new_count / total, 2),
        "lost_blocks": lost, "modules": modules,
        "overall_target_pct": 75, "overall_target_met": new_count / total >= 0.75,
    }
    # CLI instrumentation is supplementary, not a replacement for unit coverage.
    integration_path = root / "integration.cover"
    if integration_path.exists():
        cli = blocks(integration_path)
        unknown = cli.keys() - new.keys()
        if unknown:
            raise SystemExit(f"integration block inventory differs: {sorted(unknown)[:10]}")
        combined = {k: max(v, cli.get(k, 0)) for k, v in new.items()}
        combined_count = sum(k[1] for k, v in combined.items() if v)
        report.update({
            "combined_covered": combined_count,
            "combined_pct": round(100 * combined_count / total, 2),
            "combined_target_met": combined_count / total >= 0.75,
            "integration_additional_statements": combined_count - new_count,
        })
        lines = ["mode: set"] + [
            f"{pos} {n} {int(bool(v))}" for (pos, n), v in sorted(combined.items())
        ]
        (root / "combined.cover").write_text("\n".join(lines) + "\n")
    (root / "summary.json").write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps(report, indent=2))
    if a - b or lost or new_count <= old_count:
        raise SystemExit("coverage regression or no improvement")
    if not report["overall_target_met"]:
        raise SystemExit("overall 75% unit statement coverage floor not met")
    print("PASS: original tests and covered blocks retained; statement coverage improved")
    print("PASS: overall unit coverage floor 75% met")


if __name__ == "__main__":
    main()
