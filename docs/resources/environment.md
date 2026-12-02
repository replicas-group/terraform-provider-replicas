---
page_title: "replicas_environment Resource"
description: "Manage a Replicas environment and its declared configuration."
---

# replicas_environment (Resource)

Manage an environment and its configuration. Settings declared in `configuration` become managed by Terraform; other settings remain editable in Replicas. Disconnect any Git configuration source before adopting an environment into Terraform.

!> Destroying this resource deletes the environment. Configuration values are stored in Terraform state. Use `requiredSecrets` to reference secret names, and store their values separately in Replicas.

## Example Usage

```terraform
resource "replicas_environment" "development" {
  name = "Development"

  configuration = jsonencode({
    repositories = ["your-org/your-app"]
    variables    = { APP_MODE = "development" }
    startHook    = "echo Workspace ready"
    requiredSecrets = ["DATABASE_URL"]
  })
}
```

Store required secrets in Replicas before applying. The JSON uses the same keys as the YAML/JSON environment configuration, without the outer `environment` wrapper. See the [configuration guide](https://docs.replicas.dev/features/environment-configuration).

## Schema

### Required

- `name` (String) Environment name. Must be nonempty without surrounding whitespace.
- `configuration` (String) Environment settings encoded with `jsonencode()`.

### Optional

- `description` (String) Environment description. Omit it or use a nonempty value without surrounding whitespace.
- `source_environment_id` (String) Parent environment ID. Changing this value replaces the environment.

### Read-Only

- `id` (String) Environment ID.
- `in_sync` (Boolean) Whether the declaration matches managed settings and requirements. A subsequent apply repairs detected drift.

## Import

Import an existing environment by ID:

```sh
terraform import replicas_environment.development ENVIRONMENT_ID
```

Terraform 1.5 and later can generate configuration with an import block:

```terraform
import {
  to = replicas_environment.development
  id = "ENVIRONMENT_ID"
}
```

```sh
terraform plan -generate-config-out=generated.tf
```

Import reads the environment's existing settings, including configuration variables. Review generated configuration for sensitive values before committing it. Secret values stored separately in Replicas are not exported.
