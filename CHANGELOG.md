# Changelog

## 0.5.3

- Supply dedicated Marketplace cover art with this release.

## 0.5.2

- Every write route (assign, add and remove a spool, correct a weight, add and remove a filament profile) refuses a request without a signed-in person (`NO_PRINCIPAL`, 401) before it reads the body or changes the stock, on top of the host's own check.
- Phone: the Rows view no longer runs past the screen; Load and the spool menu take a line of their own, so the name keeps the width.
- Names: the spool number always shows; the loaded spool and the tiles wrap a long name to two lines.
- One wording for weights: "Filament on a full spool (g)", "Filament left (g)"; the list shows "Left (g)" and "Left (%)".
- "Running out" stands apart from the materials and says its threshold (under 200 g); on a phone the material chips scroll in one line.
- Filaments: a profile in use shows its spools and no dead Remove; the colour format is written under the field.
- Light colours get a visible edge.
- The manifest declares the browser link to a spool in Filager (`egress` from `ui` to `filager_url`).
- The Add spool dialog no longer uses a variable named `location`, which the Marketplace review read as a navigation.

## 0.5.1

- Package the extension for Prusa Plugin Marketplace on x86-64 and 64-bit ARM Linux.
- The optional Filager backend now requires an explicit server URL. The built-in stock still works with the default settings.

## 0.5.0

- Management on the page: Add spool (of a filament profile, with full and remaining weight and a place), Filaments (add a profile with maker, material, colour, weights, diameter and density; remove an unused one), and on each spool Correct the weight and Remove spool. Filager archives a removed spool; the built-in stock deletes it.
- New setting `backend`: `auto` (default; Filager when `filager_token` is set, otherwise the built-in stock), `filager` or `builtin`. The built-in stock keeps everything in `stock.json` in the module's data directory, so the extension runs without Filager. It does not book filament usage by itself: correct the weight by hand.
- The module asks for its data directory (`needs.data`); approve it when you update.
- Filager mode needs filament-inventory with the `/api/connect/v1/catalog`, `spools`, `filaments` routes.

## 0.4.1

- Grouped by place, the dryer is one block (Dryer, first) instead of one block per slot; each spool in it shows its slot (`Komora A · 1`).

## 0.4.0

- Three views of the stock, chosen with Connect's view toggle and kept in the browser: Spools (a tile with a large drawing of each spool, wound as far as it is full), List (a table with material, maker, place, grams and share) and Rows (the view so far, the default). Search, filters, order and shelves work the same in all three.

## 0.3.0

- A button on each spool assigns it to the printer, after a confirmation. Needs Filager with `POST /api/connect/v1/assign`.

## 0.2.0

- The loaded spool has a card of its own, the rest is grouped by shelf.
- Filters by material and by spools running out (under 200 g), order by shelf, weight or name.
- Fill bar, multicolour swatches, and a link from each spool to Filager.
- The print dialog warns when the file is for another material than the loaded spool.
- The printer card shows the colour and says when little filament is left.

## 0.1.0

- Page with the Filager spools, the loaded spool on the printer card, and a filament check in the print dialog. Read only.
