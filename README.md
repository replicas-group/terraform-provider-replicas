# Replicas Terraform provider

Manage Replicas environments and automations with Terraform. The provider source address is `replicas-group/replicas`.

Install the [published provider](https://registry.terraform.io/providers/replicas-group/replicas/latest) with `terraform init`. See the [Terraform guide](https://docs.replicas.dev/features/terraform) for setup and examples.

## Development

Requires Go 1.24 or later:

```sh
go build -trimpath -o dist/terraform-provider-replicas .
go vet ./...
```

See [examples/environment/main.tf](examples/environment/main.tf) and [examples/automation/main.tf](examples/automation/main.tf) for resource formats. Authentication uses the `REPLICAS_API_KEY` environment variable; keep credentials out of source control. Terraform state can contain configuration values, so use `requiredSecrets` for secret names and store their values in Replicas.

## Documentation and releases

See the [provider documentation](docs/index.md), [environment resource](docs/resources/environment.md), [automation resource](docs/resources/automation.md), and [release instructions](RELEASING.md).

For the optional local-backend acceptance suite, see [TESTING.md](TESTING.md).
