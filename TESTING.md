# Local acceptance tests

`test/acceptance.test.ts` exercises the provider against a local Replicas API. It is skipped unless `RUN_TERRAFORM_ACCEPTANCE=1`. It requires Bun, Go, Terraform 1.5 or later, and a local backend with a temporary organization API key and at least one connected repository.

The suite creates and deletes test environments. It rejects endpoints outside `localhost` and `127.0.0.1`; never point it at production. Fixture secret strings in the test are synthetic and verify that sensitive values do not enter exported configuration or Terraform state.

## Build and select the local provider

From this repository, using Bash or Zsh:

```sh
mkdir -p dist .local
go build -trimpath -o ./dist/terraform-provider-replicas .

cat > .local/acceptance.tfrc <<EOF_CONFIG
provider_installation {
  dev_overrides {
    "replicas-group/replicas" = "$PWD/dist"
  }
  direct {}
}
EOF_CONFIG

export TF_CLI_CONFIG_FILE="$PWD/.local/acceptance.tfrc"
```

Set `REPLICAS_API_KEY` securely to the temporary local organization's API key, then run:

```sh
RUN_TERRAFORM_ACCEPTANCE=1 REPLICAS_ENDPOINT=http://127.0.0.1:8585 \
  bun test test/acceptance.test.ts
```

Change the local port to match your backend. Set `TERRAFORM_PATH` if Terraform is not on PATH. Development overrides let the suite invoke the provider without Registry installation.

The suite covers creation, updates, clean plans, drift repair, import and configuration generation, secret redaction, missing-secret recovery, parent replacement, concurrent-edit fingerprints, deletion and cleanup. It uses the real HTTP routes and does not mock the Replicas API.

Run `bun test test/acceptance.test.ts` without the opt-in to confirm it skips safely. Go build, vet and release package checks continue to run in the normal GitHub Actions workflow; this suite needs the separate local backend and is run explicitly by maintainers.
