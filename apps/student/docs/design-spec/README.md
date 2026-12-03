# Design spec (copied from the canvas)

Source: https://claude.ai/artifact/BTi2gNRBjXHHFpPgFoks6K — copied 2026-11-07. Re-copy if the canvas changes.

- `Mxx-*.dc.html` — one mobile screen per file (390pt wide). `TabBar.dc.html` is the shared bottom nav.
- `Main.dc.html` — overview board (groups, 5 steps, colours, principles).
- `canvas.json` — board layout, section titles (`notes`) and MVP/Phase-2 grouping.
- Web (`W*`) and admin (`A*`) boards are not copied (out of scope).

How to read a file: the markup between `</helmet>` and `</x-dc>` is the screen, with inline styles. `href="Mxx…"`
are navigation targets. `{{hole}}` values and lists/states come from the `<script data-dc-script>` block at the end.
`<dc-import name="TabBar" …>` means the tab bar is shown with those props.
Images `/_blob/<id>` are the mascots, already in `assets/images/mascots/`:
`cd4157…` = dino-egg-academy, `922652…` = dino-young-language, `8cb0c0…` = dino-graduate-higher.
