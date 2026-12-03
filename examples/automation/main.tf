terraform {
  required_providers {
    replicas = {
      source = "replicas-group/replicas"
    }
  }
}

provider "replicas" {}

resource "replicas_environment" "staging" {
  name = "Staging"
}

resource "replicas_automation" "nightly_deps" {
  environment_id = replicas_environment.staging.id
  name           = "Nightly dependency check"
  prompt         = "Check for outdated dependencies and open one pull request with safe updates."

  triggers = jsonencode([
    {
      type   = "cron"
      config = { schedule = "0 3 * * *", timezone = "America/New_York" }
    },
  ])

  workspace_lifecycle_policy = "archive_when_done"
}

resource "replicas_automation" "review_comments" {
  environment_id = replicas_environment.staging.id
  name           = "Answer review comments"
  description    = "Reply to new review comments and push fixes."
  prompt         = "Reply to new review comments on this pull request and push the fixes."
  enabled        = false

  triggers = jsonencode([
    {
      type   = "github"
      config = { event = "pull_request.review_comment" }
    },
  ])

  workspace_size   = "auto"
  agent_provider   = "claude"
  thinking_level   = "high"
  max_runs         = 50
  debounce_seconds = 120
  reuse_workspace  = false
}

output "nightly_deps_id" {
  value = replicas_automation.nightly_deps.id
}
