# 05 — Dockerfile, Kubernetes manifests, EKS

**Status:** not started. **Executed by:** —

## Why

The non-functional requirements in `BRAIN_DUMP.md` — 99.99% availability, no data loss, p95 < 300ms
— are what justify the whole architecture. None of them is currently demonstrated: the API runs from
`make run` against a Docker Compose Postgres. `/healthz` and `/readyz` were written for probes that
do not exist yet.

This repo is also explicitly a systems-design exercise, and EKS is one of the two skills it is meant
to develop. Leaving the deployment undone leaves the central claim untested.

## What

- A Dockerfile for the API — multi-stage, small final image, non-root.
- Kubernetes manifests: Deployment, Service, and the probes wired up — `/healthz` to liveness,
  `/readyz` to readiness.
- Multi-AZ node placement and a HorizontalPodAutoscaler, which is the actual availability and
  scale-up argument.
- Aurora PostgreSQL in place of the Compose database, and how migrations run against it.

## Constraints and gotchas

- **The probes were designed for this and the distinction matters.** `/healthz` deliberately does
  not touch the database: a database blip should drain traffic via readiness, not restart pods via
  liveness. Wiring both to the same endpoint would throw that away.
- **Migrations need an owner in a cluster.** `goose` is a Go tool run by hand today. An init
  container racing across replicas, or a Job run before rollout — decide, because concurrent goose
  runs against one database is a real failure mode.
- **Config is env-driven already** (`.env.example`), including `CORS_ALLOWED_ORIGINS`, which is off
  unless set. Keep it off in any deployment where the client is not browser-served.
- **Graceful shutdown already exists** in `cmd/api` — it is what makes a rolling deploy not drop
  in-flight requests. Make sure `terminationGracePeriodSeconds` actually allows for it.
- Tie each choice back to a stated NFR rather than to best practice, per `CLAUDE.md`. Multi-AZ and
  the pod disruption budget are the 99.99% argument; Aurora's replication is the durability
  argument; the autoscaler and connection pooling are the p95 argument.
- Cost is a genuine constraint for a personal project — an EKS control plane bills by the hour
  whether or not anyone is using it. Worth deciding up front whether this runs continuously or is
  stood up to demonstrate and torn down.

## Done when

The API runs on EKS against Aurora, with probes wired, surviving a rolling deploy and a node loss
without dropped requests.
