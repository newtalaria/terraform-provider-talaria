# Terraform Provider for Talaria

Provider name: **talaria**. Terraform source: `newtalaria/talaria`. Go module: `github.com/newtalaria/terraform-provider-talaria`.

Read-only data sources for the Talaria public REST API (organizations, projects, and saved reports). This provider is **not published to the Terraform Registry**; use a local build with `provider_installation.dev_overrides`.

## Configuration

| Argument   | Env var            | Description |
|------------|--------------------|-------------|
| `endpoint` | `TALARIA_ENDPOINT` | API base URL. Defaults to `https://api.newtalaria.com`. |
| `token`    | `TALARIA_TOKEN`    | Org API token (Bearer). Required (attribute or env). Sensitive. |

```hcl
provider "talaria" {
  # endpoint = "https://api.newtalaria.com"  # optional
  # token    = var.talaria_token              # or set TALARIA_TOKEN
}
```

## Local install (dev overrides)

This provider is developed in-repo. It is **not** available from the Registry.

1. Build the binary from this directory:

```bash
go build -o terraform-provider-talaria .
```

2. Point Terraform/OpenTofu at the built binary with a CLI config file (for example `~/.terraformrc` or `~/.tofurc`):

```hcl
provider_installation {
  dev_overrides {
    "registry.terraform.io/newtalaria/talaria" = "/absolute/path/to/terraform-provider-talaria"
  }
  direct {}
}
```

The override value is the **directory** that contains the `terraform-provider-talaria` binary (the folder you built into), not the binary path itself.

3. Run Terraform/OpenTofu from `examples/basic` (or your own config). With `dev_overrides`, skip `terraform init` for this provider; use `terraform plan` / `tofu plan` directly after setting `TALARIA_TOKEN`.

## Data sources

| Type                    | Purpose |
|-------------------------|---------|
| `talaria_organization`  | Organization for the configured token |
| `talaria_project`       | Single project by `id` |
| `talaria_projects`      | List projects; optional `search` |
| `talaria_report`        | Single saved report by `id` |
| `talaria_reports`       | List saved reports |

See `examples/basic` for a copy-paste config that uses all of them.

## Scope and limitations

- **Data sources only.** There are no managed resources for alerts, sinks, monitors, projects, or report writes. The public API used here has no write routes for those; write resources are deferred.
- Not published to the Terraform Registry; local `go build` + `dev_overrides` only until a Registry release is approved.
