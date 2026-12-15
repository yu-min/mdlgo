# Release SBOM

The release workflow generates four current target-specific SPDX 2.3 inventories (first-party Apache-2.0 and separate third-party entries) from the reviewed Go toolchain and retains them inside the tested candidate bundle. Run `python3 tools/compliance.py sbom --dir /path/to/output` on the approved toolchain. Never copy stale inventories into a release.
