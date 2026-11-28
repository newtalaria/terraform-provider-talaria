# Terraform Provider for Talaria

Provider name: **talaria**. Terraform source: `newtalaria/talaria`. Go module: [`github.com/newtalaria/terraform-provider-talaria`](https://github.com/newtalaria/terraform-provider-talaria).

This provider talks to the Talaria public REST API (`https://api.newtalaria.com/api/v1`). It is **not published to the Terraform Registry** yet; use a local build with `provider_installation.dev_overrides` until a Registry release is approved.

## Configuration

| Argument                   | Env var                           | Description |
|----------------------------|-----------------------------------|-------------|
| `endpoint`                 | `TALARIA_ENDPOINT`                | API base URL. Defaults to `https://api.newtalaria.com`. |
| `token`                    | `TALARIA_TOKEN`                   | Org API token (Bearer). Required (attribute or env). Sensitive. |
| `max_requests_per_minute`  | `TALARIA_MAX_REQUESTS_PER_MINUTE` | Client-side rate limit. Defaults to `50` (under the server limit of 60). |

```hcl
terraform {
  required_providers {
    talaria = {
      source = "newtalaria/talaria"
    }
  }
}

provider "talaria" {
  # endpoint                 = "https://api.newtalaria.com"  # optional
  # token                    = var.talaria_token              # or set TALARIA_TOKEN
  # max_requests_per_minute  = 50                             # optional; default 50
}
```

Managed resources need a token that includes the `write` scope (or a project-scoped write). Read-only data sources work with a `read` token.

The HTTP client retries `429`, `5xx`, and transport errors with exponential backoff and jitter (up to 5 attempts). When the API returns `Retry-After`, that delay is honoured. A client-side rate limiter (default 50 requests/minute) paces outbound calls under the server's 60/min cap.

## Local install (dev overrides)

1. Build the binary from the repository root:

```bash
go build -o terraform-provider-talaria .
```

2. Point Terraform/OpenTofu at the built binary with a CLI config file (for example `~/.terraformrc` or `~/.tofurc`):

```hcl
provider_installation {
  dev_overrides {
    "registry.terraform.io/newtalaria/talaria" = "/absolute/path/to/this/repo"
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

## Resources

| Type                         | Purpose |
|------------------------------|---------|
| `talaria_project`            | Create, update, or delete a project |
| `talaria_alert`              | Project alert |
| `talaria_monitor`            | Uptime monitor |
| `talaria_cron_monitor`       | Cron check-in monitor (ping token is write-only) |
| `talaria_heartbeat_monitor`  | Heartbeat check-in monitor (ping token is write-only) |
| `talaria_api_key`            | Project API key (the secret is write-only) |

See `examples/basic` for a copy-paste config that uses the data sources.

## Development

- Go 1.27 or later.
- Isolated tests talk to `net/http/httptest` only; they do not call production.
- Release scaffolding (`.goreleaser.yml`, `terraform-registry-manifest.json`) is in the repo for a later Registry publish. Do not tag or register this provider until that is approved.

## License

MIT. Copyright (c) 2026 Talaria.
