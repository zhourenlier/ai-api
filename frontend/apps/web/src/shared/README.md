# Shared Web Logic

This directory contains non-presentation capabilities shared inside the Web application only.

- Allowed: device resolution, domain composables, and utilities with no PC/Mobile presentation dependency.
- Forbidden: imports from `modules/**/pc`, `modules/**/mobile`, terminal layouts, terminal styles, terminal assets, or Admin.
- Maintenance: preserve one-way imports from PC/Mobile presentation into this directory and test shared behavior without presentation coupling.
