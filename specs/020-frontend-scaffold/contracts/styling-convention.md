# Contract: Styling Convention Doc (Mantine vs Tailwind)

**Feature**: 020-frontend-scaffold — FR-013, FR-024 · Edge case "component styling responsibilities"

The repository MUST ship a short (≈1 page) convention doc at `web/dashboard/CONTRIBUTING-styling.md` defining the component-styling-vs-layout-styling rule for contributors.

## Required content

| Topic | Rule the doc MUST state |
|---|---|
| Components | **Mantine v8 owns all component styling** — buttons, inputs, tables, modals, drawers, notifications, etc. use Mantine props/`styles`/theme, not Tailwind classes. |
| Layout | **Tailwind v4 is for layout only** — flexbox/grid, spacing, sizing, responsive layout utilities. No Tailwind component restyling. |
| Reset | Tailwind **preflight/base reset is disabled** (research R5) so it does not clobber Mantine base styles; CSS layer order keeps Mantine authoritative for conflicts. |
| Theme | App-wide tokens (colors, spacing scale, radius) come from the **Mantine theme**, not Tailwind config, to keep one source of truth. |
| When in doubt | If a concern is "what a thing looks like" → Mantine. If it's "where things sit on the page" → Tailwind. |

## Acceptance

- **AC-SC1** (FR-013/FR-024): `web/dashboard/CONTRIBUTING-styling.md` exists and states the Mantine-for-components / Tailwind-for-layout-only rule and the preflight-disabled note.
- **AC-SC2**: The doc is discoverable from the project root (linked from the project README if one is added).
