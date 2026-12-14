# Interface guidelines

A server owner should be able to identify the selected game, see its state and find the next action at a glance. Keep the same information available on a phone.

## Layout and actions

- Use the existing page headers, flat surfaces, square controls and fine dividers. Group related tasks and keep the primary action visible.
- Name the affected server or file in confirmations. Explain what will be replaced or lost. Keep **Stop** and **Force stop** distinct.
- Label missing data as unavailable. Reserve zero for a measured value. Pair status colors with readable text.
- Allow long paths, player names and console lines to remain accessible without widening the page.

## Visual conventions

Use the tokens in [style.css](source/web/src/style.css). Warm neutral surfaces, amber selection, green success and red danger should be legible in **System**, **Dark** and **Light** modes.

Use `--font-display` for headings, `--font-ui` for controls and `--font-mono` for commands, paths and logs. Align changing numbers with tabular figures. The frontend bundles Projekt Blackbird and Space Grotesk locally. Follow the [font](source/web/FONT-LICENSES.md) and [icon](source/web/ICON-LICENSES.md) licenses.

## Before shipping

[Open the demo](source/web/README.md#preview-with-sample-data). Test with a keyboard, mouse and touch. Check visible focus, reduced motion, dialog dismissal, light and dark themes, narrow screens, long labels and empty or failed requests. Verify live behavior separately with an isolated test installation.
