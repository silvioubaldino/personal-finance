# OpenTelemetry Collector sidecar

This directory holds the versioned configuration for the OpenTelemetry Collector
that runs as a **Cloud Run sidecar** alongside the personal-finance API. It is
the observability foundation decided in the AyD (§5.4).

## What it does

The API container exports OTLP metrics over HTTP to the collector on
`localhost:4318` (the collector also listens on `:4317` for gRPC). The collector
has **no external ingress** — it is only reachable from the API container in the
same Cloud Run service.

The collector splits metrics by name prefix and routes them to two backends:

| Metrics                         | Pipeline           | Backend                  |
| ------------------------------- | ------------------ | ------------------------ |
| operational (everything else)   | `metrics/health`   | Grafana Cloud (OTLP/HTTP) |
| business (`biz_*` prefix)       | `metrics/business` | Google Cloud Monitoring  |

Splitting is done with the `filter` processor using a regex on the metric name
(`^biz_.*`).

## How it ships

1. The collector image is built from a tag via **Cloud Build**; `config.yaml` in
   this directory is **baked into the image** at build time.
2. The image is deployed as a **Cloud Run sidecar** container (no ingress) next
   to the API.
3. The Grafana endpoint and token are provided as environment variables,
   sourced from **Secret Manager** at deploy time:
   - `GRAFANA_OTLP_ENDPOINT`
   - `GRAFANA_OTLP_TOKEN` (full `Authorization` header value, e.g. `Bearer <id>:<token>`)

   These are never hardcoded in the config or the image.
4. Google Cloud Monitoring export uses the Cloud Run service account; the GCP
   project is auto-detected via the `resourcedetection` processor.

## Services that need the sidecar

Every Cloud Run service built from this image exports metrics, so both `api`
(`service.name=personal-finance`) and `api-mcp` (`MODE=mcp`,
`service.name=personal-finance-mcp`) need the collector container. Without it the
logs show `failed to upload metrics: ... localhost:4318: connection refused`
every minute.

To add it to `api-mcp`:

1. Export both services: `gcloud run services describe <service> --region <region> --format export > <service>.yaml`.
2. Copy the collector entry under `spec.template.spec.containers` (image, env,
   secrets, resources) from the `api` file into the `api-mcp` file, plus any
   related `volumes` and `container-dependencies` annotation. Only one container
   (the app) may declare `ports`, and each container needs a `name`. Remove
   `spec.template.metadata.name` so Cloud Run generates a new revision name.
3. Make sure the `api-mcp` service account can read both Grafana secrets
   (`roles/secretmanager.secretAccessor`) and write metrics
   (`roles/monitoring.metricWriter`).
4. Apply: `gcloud run services replace api-mcp.yaml --region <region>`.
5. If the `api-mcp` deploy step runs `gcloud run ... --image`, add
   `--container <app container name>` before `--image`: it is required once the
   service has more than one container.

## Environment variables

| Variable                | Source         | Purpose                                 |
| ----------------------- | -------------- | --------------------------------------- |
| `GRAFANA_OTLP_ENDPOINT` | Secret Manager | Grafana Cloud OTLP/HTTP endpoint        |
| `GRAFANA_OTLP_TOKEN`    | Secret Manager | `Authorization` header for Grafana Cloud (HTTP Basic auth: `Basic <base64(instanceID:apiToken)>` — percent-decode the value from Grafana's own `OTEL_EXPORTER_OTLP_HEADERS` onboarding snippet, e.g. `%20` -> space) |

## Local note

The API defaults to `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318`. Set
`OTEL_SDK_DISABLED=true` to disable metric export entirely (e.g. local dev
without a collector running).
