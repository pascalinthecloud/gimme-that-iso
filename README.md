# gimme-that-iso

[![CI](https://github.com/pascalinthecloud/gimme-that-iso/actions/workflows/ci.yml/badge.svg)](https://github.com/pascalinthecloud/gimme-that-iso/actions/workflows/ci.yml)

`gimme-that-iso` keeps a folder of Linux ISOs up to date. It finds the latest version of each ISO you
list, downloads it and verifies it with OpenPGP signatures and checksums. Run it by hand, in a
container, or on a schedule in Kubernetes.

- **Latest versions**: a `*` in the file name is resolved to the newest release.
- **Verified by default**: a file only gets its final name after its signature and checksum have been
  checked. Skipping verification has to be requested per ISO.
- **No repeated downloads**: ISOs that are already present and still verify are skipped.
- **Made for automation**: concurrent downloads, plain log lines and meaningful exit codes.
- **Self-contained**: a single binary that does not need `gpg`.

## Installation

- **Binary**: download an archive for Linux, macOS or Windows from the
  [releases page](https://github.com/pascalinthecloud/gimme-that-iso/releases).
- **Go**: `go install github.com/pascalinthecloud/gimme-that-iso/cmd/gimme-that-iso@latest`
- **Container**: `ghcr.io/pascalinthecloud/gimme-that-iso`, for amd64 and arm64
- **Helm**: `oci://ghcr.io/pascalinthecloud/charts/gimme-that-iso`

## Usage

List your ISOs in `isos.json`, starting from the [example](isos.json), then run:

```sh
gimme-that-iso --download-dir /path/to/isos
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--config` | `isos.json` | Path to the configuration file |
| `--download-dir` | `downloads` | Directory to save ISOs in |
| `--workers` | `4` | Number of concurrent downloads |
| `--version` | | Print the version and exit |

| Exit code | Meaning |
| :--- | :--- |
| `0` | All ISOs are present and up to date |
| `1` | At least one ISO failed |
| `2` | Invalid flags or configuration |

Old versions are not deleted. `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` are honoured.

## Configuration

```json
{
  "isos": [
    {
      "name": "Debian Netinstall",
      "url": "https://cdimage.debian.org/cdimage/release/current/amd64/iso-cd/debian-*-amd64-netinst.iso",
      "signature_url": "https://cdimage.debian.org/cdimage/release/current/amd64/iso-cd/SHA512SUMS.sign",
      "checksum_file_url": "https://cdimage.debian.org/cdimage/release/current/amd64/iso-cd/SHA512SUMS",
      "gpg_key_url": "https://keyserver.ubuntu.com/pks/lookup?op=get&search=0xDF9B9C49EAA9298432589D76DA87E80D6294BE9B",
      "gpg_fingerprint": "DF9B 9C49 EAA9 2984 3258 9D76 DA87 E80D 6294 BE9B",
      "verification_type": "checksum_signed"
    }
  ]
}
```

| Field | Description |
| :--- | :--- |
| `name` | Name used in logs and the summary |
| `url` | Download URL, optionally with a version wildcard |
| `verification_type` | How to verify the ISO, see below |
| `checksum_file_url` | File with SHA-256 or SHA-512 checksums |
| `signature_url` | Detached signature of the checksum file or the ISO |
| `gpg_key_url` | Public key that made the signature |
| `gpg_fingerprint` | Full fingerprint of that key. Optional, but recommended |

Unknown fields are rejected, so a typo cannot silently turn off verification.

### Verification types

| Type | What is signed | Required fields | Examples |
| :--- | :--- | :--- | :--- |
| `checksum_signed` | The checksum file, with a separate signature | `checksum_file_url`, `signature_url`, `gpg_key_url` | Debian, Ubuntu, Proxmox |
| `checksum_embedded` | The checksum file, with the signature inside it | `checksum_file_url`, `gpg_key_url` | Fedora |
| `iso_signed` | The ISO itself | `signature_url`, `gpg_key_url` | Alpine |
| `none` | Nothing. The ISO is downloaded on every run and reported as unverified | | |

If `verification_type` is missing, `checksum_signed` or `iso_signed` is chosen from the other fields.
Without any verification fields, the configuration is rejected.

Set `gpg_fingerprint` to the fingerprint published by the distribution. Otherwise, whoever controls
`gpg_key_url` can decide which key is trusted.

### Latest versions

A single `*` in the file name of `url` stands for a version number, such as `13.2.0`, `9.1-1` or
`2026.12.01`. The newest match in the signed checksum file is downloaded. Betas and release candidates
never match, and neither do other flavours such as `debian-edu-13.2.0-amd64-netinst.iso`. To stay on
one major version, include it in the name, as in `proxmox-ve_9.*.iso`.

This needs `checksum_signed` or `checksum_embedded`. For `iso_signed`, there is no signed list of
versions, so give the exact file name.

## Docker

```sh
docker run --rm \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/isos.json:/app/isos.json:ro" \
  -v "$PWD/downloads:/downloads" \
  ghcr.io/pascalinthecloud/gimme-that-iso:latest
```

Create the `downloads` directory first. The image runs as an unprivileged user, and `--user` lets it
write to a directory that belongs to you. When passing your own flags, include
`--download-dir=/downloads`.

## Kubernetes

The Helm chart creates a `CronJob` that runs every night at 2 AM, and a volume for the ISOs.

```sh
helm install gimme-that-iso oci://ghcr.io/pascalinthecloud/charts/gimme-that-iso --values values.yaml
```

```yaml
# values.yaml
schedule: "0 2 * * *"
timeZone: Europe/Berlin
persistence:
  size: 100Gi
isos:
  - name: Debian Netinstall
    url: https://cdimage.debian.org/cdimage/release/current/amd64/iso-cd/debian-*-amd64-netinst.iso
    # and so on, with the same fields as in isos.json
```

See [values.yaml](charts/gimme-that-iso/values.yaml) for all options. The volume is kept when the
release is uninstalled.

## Development

```sh
go build ./cmd/gimme-that-iso
go test ./...
golangci-lint run ./...
```

To publish a release, push a tag such as `v1.2.3`. The [workflow](.github/workflows/release.yml) then
publishes the container image, the Helm chart and the binaries.

## License

[MIT](LICENSE)
