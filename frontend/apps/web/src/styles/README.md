# Web Styles

This directory contains the Web application's private visual styles.

- Allowed: global reset and design tokens plus terminal-specific styles under `pc` and `mobile`.
- Forbidden: Admin styles, cross-terminal style imports, and feature logic.
- Maintenance: put only neutral baseline rules in `base.css`; keep all presentation rules in the matching terminal directory and verify both viewport families after changes.
