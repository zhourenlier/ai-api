# Web Route Registry

This directory owns the single Web route registry and router construction.

- Allowed: stable route names and paths plus the PC/Mobile loader pair for each route.
- Forbidden: endpoint-specific business state, presentation implementation, or routes with only one terminal view.
- Maintenance: add a complete PC/Mobile pair to `routes.ts` in the same change as every business route, and keep `assertRoutePairs` passing.
