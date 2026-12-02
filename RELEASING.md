# Releasing the provider

Releases use the repository Actions secrets `GPG_PRIVATE_KEY` and `PASSPHRASE`. Register the matching public GPG key under the `replicas-group` HCP Terraform public namespace.

## Verify locally

Requires Go, GoReleaser v2.20.3 and GPG for signing:

```sh
go vet ./...
go test ./...
goreleaser check
goreleaser release --snapshot --clean --skip=sign,publish
```

Snapshot builds do not use release credentials or publish anything. Inspect `dist/` for six platform ZIPs (macOS, Linux and Windows; AMD64 and ARM64) and SHA256 checksums. The checksum file also covers `terraform-registry-manifest.json`, which is uploaded under a versioned filename during a release.

## Create a release

After the release commit is merged to `main` and checks pass, choose a new semantic version and push its `v`-prefixed tag. The tag must point to a commit on `main`.

The Release workflow signs the checksum file and creates a **draft** GitHub release. Verify its ZIPs, manifest, checksums and detached signature before manually publishing the draft. Never replace an already published version's assets.

For the first release, register the provider through HCP Terraform → Registry → Public namespaces → replicas-group → Publish → Provider, selecting this repository. Check that Registry processing succeeds, then verify installation with `terraform init` in a fresh directory without development overrides or a local mirror.
