# Styling convention

This document defines how we style the Operator Dashboard. For the full contract, see [`specs/020-frontend-scaffold/contracts/styling-convention.md`](../../specs/020-frontend-scaffold/contracts/styling-convention.md).

## The rule

**Mantine for component styling; Tailwind for layout only.**

- **Mantine v8** owns how components look: buttons, inputs, tables, modals, drawers, notifications, and similar UI. Use Mantine props, the `styles` API, and theme tokens — not Tailwind classes — to style them.
- **Tailwind v4** is for page layout only: flexbox, grid, spacing, sizing, and responsive layout utilities. Do not use Tailwind to restyle Mantine components.

When in doubt: if the question is *what a thing looks like*, use Mantine. If it is *where things sit on the page*, use Tailwind.

## Why Tailwind preflight is disabled

Tailwind’s preflight/base reset normalizes browser defaults globally. That reset would **clobber Mantine’s base styles** (typography, form controls, margins, and other component foundations).

In `src/index.css`, we import only Tailwind’s theme and utilities layers — not the preflight/base layer — and order CSS layers so Mantine wins conflicts. Mantine stays authoritative for component appearance.

## Design tokens

App-wide tokens — colors, spacing scale, radius, and related design values — come from the **Mantine theme** configured in `MantineProvider`, not from Tailwind config. Keep one source of truth for design tokens so tabs and shared components stay visually consistent.
