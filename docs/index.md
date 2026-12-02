---
page_title: "Replicas Provider"
description: "Manage Replicas environments and their configuration with Terraform."
---

# Replicas Provider

Manage Replicas environments with Terraform. Authenticate with an organization API key using `REPLICAS_API_KEY`.

Terraform provider access must be enabled for your Replicas organization during preview.

## Example Usage

```terraform
terraform {
  required_providers {
    replicas = {
      source = "replicas-group/replicas"
    }
  }
}

provider "replicas" {}
```

See [replicas_environment](resources/environment.md) for environment configuration and imports, and the [configuration guide](https://docs.replicas.dev/features/environment-configuration) for supported environment settings.

## Schema

### Optional

- `api_key` (String, Sensitive) Organization API key. Defaults to `REPLICAS_API_KEY`. Prefer the environment variable to keep credentials out of configuration files.
- `endpoint` (String) API base URL. Defaults to `REPLICAS_ENDPOINT`, or `https://api.replicas.dev`. Requires HTTPS, except for local development endpoints.
