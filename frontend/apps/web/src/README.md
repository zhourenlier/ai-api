# Web Source

This source tree is private to the Web application and contains its route registry, shared domain state, PC presentation, and Mobile presentation.

- Allowed: Web-only Vue source that calls this application's `@project/api-client` through a domain store or composable.
- Forbidden: imports from Admin, frontend-root runtime source, Element Plus, and direct HTTP calls outside `packages/api-client`.
- Maintenance: every feature route must add PC and Mobile views, layouts, styles, assets, and tests in the same change; newly non-empty directories require a README.
