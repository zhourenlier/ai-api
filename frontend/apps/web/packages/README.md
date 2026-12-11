# Application Packages

This directory contains packages that belong only to the Web application.

- Allowed: private packages resolved by this application's `package.json`.
- Forbidden: packages shared with Admin, root-level package references, or cross-application imports.
- Maintenance: keep each package independently versioned for local installation and regenerate contract types from the repository OpenAPI file.
