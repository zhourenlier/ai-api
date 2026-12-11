# Web API Client

This private `@project/api-client` package is the only Web runtime transport boundary.

- Allowed: generated OpenAPI types, user-facing API operations, envelope parsing, and typed transport errors.
- Forbidden: Admin operations, application UI imports, mutable global authentication state, and hand-written contract DTOs.
- Maintenance: run `npm run api:generate` after OpenAPI changes, then verify with `npm run api:check` from `apps/web`.
