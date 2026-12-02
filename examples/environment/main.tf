terraform {
  required_providers {
    replicas = {
      source = "replicas-group/replicas"
    }
  }
}

provider "replicas" {}

resource "replicas_environment" "staging" {
  name        = "Staging"
  description = "Managed by Terraform"

  configuration = jsonencode({
    repositories  = ["acme/web"]
    workspaceSize = "auto"
    variables     = { APP_MODE = "staging" }
    systemPrompt  = "Run tests before opening a pull request."
    startHook     = "echo Workspace ready"
    memory        = { read = true, write = true }
    gpu           = false
    mobileTesting = false
  })
}

output "environment_id" {
  value = replicas_environment.staging.id
}
