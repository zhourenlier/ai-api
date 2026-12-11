# Home Shared State

This directory contains non-presentation state for the Home domain.

- Allowed: typed API access through the Web-private client, Pinia state, loading, failure, request ID, and retry behavior.
- Forbidden: Vue templates, terminal styles, terminal assets, or imports from Home PC/Mobile views.
- Maintenance: retain cached successful health data across terminal swaps and expose deterministic state for both view implementations and tests.
