---
page_title: "replicas_automation Resource"
description: "Manage a Replicas automation with Terraform."
---

# replicas_automation (Resource)

Manage a Replicas automation as a first-class resource alongside its environment.

!> Destroying this resource deletes the automation. Do not manage an automation with both Terraform and a repository configuration file at the same time.

## Example Usage

```terraform
resource "replicas_automation" "nightly_deps" {
  environment_id = replicas_environment.development.id
  name           = "Nightly dependency check"
  prompt         = "Check for outdated dependencies and open one pull request with safe updates."
  triggers = jsonencode([
    {
      type = "cron"
      config = {
        schedule = "0 3 * * *"
        timezone = "America/New_York"
      }
    }
  ])

  workspace_lifecycle_policy = "archive_when_done"
  agent_provider             = "claude"
}
```

## Schema

### Required

- `environment_id` (String) Environment ID that the automation runs in.
- `name` (String) Automation name. Must be nonempty without surrounding whitespace.
- `prompt` (String) Instructions each automation run starts with.
- `triggers` (String) Non-empty JSON array of `{ type, config }` trigger objects encoded with `jsonencode()`.

### Optional

- `description` (String) Summary shown in the automations list.
- `enabled` (Boolean) Whether the automation runs on its triggers. Defaults to `true`.
- `debounce_seconds` (Number) Wait window for collapsing bursts of events into a single run.
- `github_check_names` (List of String) GitHub check names to wait for before running.
- `workspace_size` (String) Workspace size for runs.
- `workspace_lifecycle_policy` (String) What happens to a run's workspace after completion (`default`, `archive_when_done`, `sleep_when_done`, `delete_when_done`).
- `workspace_auto_stop_minutes` (Number) Minutes of inactivity before stopping the run workspace.
- `reuse_workspace` (Boolean) Whether runs reuse the same workspace.
- `max_runs` (Number) Maximum number of runs before stopping.
- `agent_provider` (String) Coding agent provider for runs.
- `model` (String) Model override for the selected agent provider.
- `thinking_level` (String) Reasoning effort for runs.
- `goal_mode` (Boolean) Enable goal mode for runs.
- `fast_mode` (Boolean) Enable fast mode for runs.

### Read-Only

- `id` (String) Automation ID.

## Import

Import an existing automation by its ID:

```sh
terraform import replicas_automation.nightly_deps AUTOMATION_ID
```
