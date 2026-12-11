# Home PC View

This directory contains only the desktop presentation for the Home route.

- Allowed: PC Vue components, PC layout imports, PC style imports, and PC assets.
- Forbidden: Mobile component, layout, style, or asset imports; API transport and mutable domain state.
- Maintenance: consume Home shared state and keep PC loading, success, failure, request ID, and retry behavior synchronized with the Mobile view.
