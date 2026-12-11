# Web Validation Scripts

This directory contains executable, application-private quality gates for Web.

- Allowed: deterministic checks of this application's generated contract, transport boundary, and isolation rules.
- Forbidden: Admin checks, shared frontend scripts, mutations of tracked source during validation, and network-dependent validation.
- Maintenance: keep checks runnable from `apps/web`, update them with architecture rules, and keep their output actionable for CI and local development.
