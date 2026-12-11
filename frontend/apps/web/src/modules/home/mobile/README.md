# Home Mobile View

This directory contains only the mobile and tablet presentation for the Home route.

- Allowed: Mobile Vue components, Mobile layout imports, Mobile style imports, and Mobile assets.
- Forbidden: PC component, layout, style, or asset imports; API transport and mutable domain state.
- Maintenance: consume Home shared state and keep Mobile loading, success, failure, request ID, and retry behavior synchronized with the PC view.
