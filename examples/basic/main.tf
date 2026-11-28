provider "talaria" {
  # endpoint defaults to https://api.newtalaria.com (or TALARIA_ENDPOINT)
  # token from TALARIA_TOKEN, or set explicitly:
  # token = var.talaria_token
}

data "talaria_organization" "current" {}

data "talaria_projects" "all" {
  # search = "my-app"  # optional
}

data "talaria_project" "one" {
  id = var.project_id
}

data "talaria_reports" "all" {}

data "talaria_report" "one" {
  id = var.report_id
}

variable "project_id" {
  type        = string
  description = "Project ID for talaria_project."
}

variable "report_id" {
  type        = string
  description = "Saved report ID for talaria_report."
}

output "organization" {
  value = {
    id   = data.talaria_organization.current.id
    name = data.talaria_organization.current.name
    slug = data.talaria_organization.current.slug
  }
}

output "projects" {
  value = data.talaria_projects.all.projects
}

output "project" {
  value = {
    id   = data.talaria_project.one.id
    name = data.talaria_project.one.name
    slug = data.talaria_project.one.slug
  }
}

output "reports" {
  value = data.talaria_reports.all.reports
}

output "report" {
  value = {
    id   = data.talaria_report.one.id
    name = data.talaria_report.one.name
    kind = data.talaria_report.one.kind
  }
}
