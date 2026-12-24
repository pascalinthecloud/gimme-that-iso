# Working on gimme-that-iso

A Go command-line tool that downloads Linux ISOs and verifies them with OpenPGP signatures and
checksums. The README covers usage and configuration.

## Layout

| Path | Purpose |
| :--- | :--- |
| `cmd/gimme-that-iso` | Flags, signals and exit codes |
| `internal/config` | Loading and strict validation of `isos.json` |
| `internal/latest` | Resolving the `*` version wildcard |
| `internal/fetch` | HTTP downloads, stall detection and progress |
| `internal/verify` | Checksum files and OpenPGP signatures |
| `internal/runner` | Worker pool and the steps for one ISO |
| `internal/ui`, `internal/format` | Banner, summary table and number formatting |
| `internal/pgptest` | Keys and signatures for tests |
| `charts/gimme-that-iso` | Helm chart |

## Rules that must keep holding

- The final file name only ever refers to a complete file that passed verification. Downloads go to
  `<name>.part` and are renamed afterwards.
- Checksums are only read from data covered by a verified signature. For cleartext-signed files, that
  is the text returned by `OpenClearsigned`, never the raw file.
- Metadata is verified before the ISO is downloaded.
- Skipping verification has to be requested with `"verification_type": "none"`, and is never reported
  as verified. Unknown configuration fields are errors.
- Any failed ISO leads to a non-zero exit code.

## Checks

```sh
go test -race ./...
golangci-lint run ./...
helm lint --strict charts/gimme-that-iso
```

Tests use local servers and generated keys, and need neither network access nor `gpg`.
