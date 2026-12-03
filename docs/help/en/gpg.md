# GPG verification

> Applies to neca v1.5.1 and later stable Releases. Release signing has two independent chains: the Release asset `checksums.txt` and the Git tag. The two chains use different keys and cannot substitute for each other.

## 1. Understand the two signature chains

| Object | Signing key | Fingerprint | Purpose |
|---|---|---|---|
| Release asset `checksums.txt` | neca release signing (2026) | `E514EB7C153AA24A3E4241F846CC03EE21F66795` | Verify all release binaries |
| Git tag | Existing personal neca key | `4DE8259A9C3E832137506D3C9398D6D10FD5A903` | Verify the commit the tag points to |

From v1.5.1 onward, Release assets are signed with the dedicated Ed25519 release key; v1.5.0 and earlier may use the existing neca key. Git tags use the existing personal key, but the historical signature chain is not continuous.

> [!WARNING]
> Git tags for v1.5.0, v1.5.1, v1.5.1-preview.1 and v1.5.2 are signed; v1.6.0, v1.7.0 and v1.7.0-preview.1..10 were released without tag signatures. v2.1.0 restored signed tags. Historical tags are not rewritten; running `git tag -v v1.7.0` still reports `no signature found`, and this is not a failure of the Release asset signature.

When verifying, do not rely only on `Good signature` in the gpg output; always check the actual signer fingerprint.

## 2. Download verification material

The current stable release v2.2.1 is used as the example; for any other release, replace the version with that Release's tag:

~~~bash
gh release download v2.2.1 --repo hyhdsl/neca \
  --pattern checksums.txt \
  --pattern checksums.txt.asc \
  --pattern neca-gpg-key.asc
~~~

The Release asset `neca-gpg-key.asc` and the repository file `keys/neca-release-signing.asc` are both public-key entry points. Checking the fingerprint through both channels is recommended.

## 3. Import the public key and check the fingerprint

~~~bash
gpg --import neca-gpg-key.asc
gpg --fingerprint E514EB7C153AA24A3E4241F846CC03EE21F66795
~~~

Expected:

~~~text
E514 EB7C 153A A24A 3E42 41F8 46CC 03EE 21F6 6795
neca release signing (2026) <release@neca.invalid>
~~~

If the fingerprint does not match, stop immediately and do not run the downloaded binaries.

## 4. Verify Release assets

~~~bash
gpg --verify checksums.txt.asc checksums.txt
sha256sum -c checksums.txt
~~~

Verification passes only when all of the following conditions hold:

1. `checksums.txt.asc` is a valid signature.
2. The signer fingerprint is `E514EB7C153AA24A3E4241F846CC03EE21F66795`.
3. `sha256sum -c` passes for every file.

## 5. Verify the Git tag

Git tags use the existing personal neca key and form a verification chain independent of Release asset signing. See section 1 for the historical gap; the signed tag is demonstrated below with v2.2.1:

~~~bash
git fetch --tags
git tag -v v2.2.1
~~~

Expected signer fingerprint:

~~~text
4DE8259A9C3E832137506D3C9398D6D10FD5A903
~~~

The v2.2.1 tag is signed; the historical v1.7.0 tag is still unsigned. Verifying Release assets alone does not prove that the build source matches the commit the tag points to.

## 6. Troubleshooting

### gpg reports Good signature but the fingerprint differs

Do not continue. `Good signature` only means the signature matches some imported public key, not that the key is the neca release key.

### The public key cannot be imported

Confirm that you downloaded `neca-gpg-key.asc` and not the signature file. On Windows you can import it with Kleopatra or with the GnuPG command line; the `gpg` path may differ depending on how it was installed.

### sha256sum fails

Delete the downloaded binary and download it again; do not try to repair or ignore a checksum failure.

### Verifying older releases

Release assets for v1.5.0 and earlier may be signed with the existing neca key; follow the public key and notes of that Release. Historical Releases are not re-signed.

## 7. Public-key sources

- Repository: `keys/neca-release-signing.asc`
- Release: `neca-gpg-key.asc`
- Public-key fingerprint: `E514EB7C153AA24A3E4241F846CC03EE21F66795`

The public key has no CA certificate chain; its trustworthiness comes from cross-checking the repository, the Release and the fingerprint.

## Related pages

- [Install, upgrade and rollback](install.md)
- [Security, permissions and backups](security.md)
- [Troubleshooting](troubleshooting.md)
