# Release engineering and governance

Beta.1 was [published](https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1) on 2026-12-15. Its four platform binaries were built with reviewed Go 1.27.5 and standard vendor mode, scanned and packaged by the same successful Linux CI job. The bundle includes four current SPDX inventories, root LICENSE and NOTICE, third-party notices, user documentation and SHA-256 manifests. The other three CI workflows passed on the identical executable commit. See [acceptance](BETA1-ACCEPTANCE.md) and [provenance](RELEASE-PROVENANCE.md).

## Next-release policy

- Freeze scope and version; review all staged changes, third-party rights, exact dependencies, compiler patches and public content. Keep old private development artifacts out of the public repository.
- Build, test, scan and package on a single exact source commit. Require all four acceptance workflows to pass on that commit. Preserve the exact tested bytes, four target SPDX inventories, notices, integrity checksums and build metadata.
- Create the release Tag on the exact tested build commit. Do not tag a later documentation or code commit. Check the resolved Tag before uploading; if the tree differs, stop. Do not silently move a published Tag or overwrite release assets. For any substantive correction publish a new version with its own evidence.
- Verify the original CI artifact digest and both release asset digests before announcing; include the build commit, CI links, hashes and limitations in Release Notes. Do not claim signing or attestation without verifiable evidence. Retain the provenance record after CI artifacts expire.
- Seek owner approval for releases, changes to signing keys and security settings. Do not store secrets in source, issues, logs or test fixtures. Separate private vulnerability reports from public bug reports.
- Use protected main and release-tag rules appropriate for a small maintainer project, no force pushes/deletions, scoped workflow permissions, Secret Scanning/Push Protection, Dependabot alerts/security updates where compatible with the pinned vendor policy, and private vulnerability reporting. Dependency updates must be reviewed, not blindly merged. Confirm these settings in GitHub; this policy file does not enable them.
- Public Beta is for evaluation. GA requires independent security review, native Intel Mac and live provider/Claude integration validation in controlled environments, current advisories and a reviewed publisher signing/attestation policy. No account or inference probes are part of MDLGo itself.

Current Beta.1 exception: the Tag points to a documentation-only successor of the actual binary build commit. The exact difference and digest evidence are recorded in [release provenance](RELEASE-PROVENANCE.md). Existing Tag and assets remain unchanged.
