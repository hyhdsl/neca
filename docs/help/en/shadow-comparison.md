# Shadow comparison (shadow)

The shadow comparison verifies that the refactored Go implementation and the retained legacy bash scripts produce consistent output and PKI state for read-only and key write operations. It is a gate in the CI `build-and-test` job.

## Goals

- Compare the `list`, `verify`, certificate issuance, export, index sync, revoke/unrevoke, platform settings and delete paths.
- Compare stdout/stderr, the key columns of `index.txt`, the meta directory and the client bundle directory tree.
- Allow dynamic values (dates, serial numbers, temporary paths) to be normalized, but never ignore real behavioral differences.

## Fixed fixture

`testdata/gen-fixture.sh` generates a minimal PKI in a temporary directory:

- `TMP01`: valid, platforms windows/android;
- `TMP02`: valid, platform ios;
- `TMP03`: revoked, and the CRL contains its serial number;
- `TMP05`: orphan certificate, used for index sync;
- `DEADBEEF...`: revoked record that appears only in the index/CRL.

The fixture lives entirely in a temporary directory and never reads or modifies a real PKI.

## Running

Inside the development container:

~~~bash
make shadow
~~~

The script builds the current binaries, starts the legacy scripts and the new commands in separate directories with consistent temporary environment variables, and diffs each case.

## Normalization rules

The following values are run-time or environment differences and are normalized before comparison:

- OpenSSL dates and remaining days;
- serial numbers and temporary absolute paths;
- the certificate chain ✓/✗ marker in the new `cert verify` output;
- time-related temporary fields in bundle directories.

Normalization removes only these explainable differences; command output, index state, CRL entries and file trees are still compared strictly.

## Pass criterion

The last line must be:

~~~text
[OK]   影子对比全部通过（diff = 0）
~~~

Any `[ERR]` item makes `make shadow` exit non-zero and blocks CI.

## Boundaries and safety

- Use only temporary fixtures; never a real CA, real client private keys or server configuration;
- Do not call Docker reload; the test configuration explicitly disables the related side effects;
- Never commit fixture passwords, private keys or generated artifacts to the repository;
- The comparison verifies behavioral consistency; it does not replace security review, real-environment regression or rollback drills.
