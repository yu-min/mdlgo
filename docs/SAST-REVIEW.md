# SAST review policy

Gosec residual findings are individually reviewed, with rationale, exact file, line, rule and Git blob identity recorded in `tools/sast-reviewed.json`. `tools/review_sast.py` prints reviewed and unreviewed results and blocks changed or new findings, scanner errors and empty scans. No blanket exclusions. This is first-party triage, not independent certification. Review a changed blob against the actual code before adjusting a binding.
