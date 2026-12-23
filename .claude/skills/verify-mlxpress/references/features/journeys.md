# Journeys

Multi-surface flows. Run them after the per-surface files in a full sweep.

1. **Discover → Library → OpenCode:** search a tiny model, download it, see it in the Library with the **OpenCode** badge, `jq` the key in `opencode.json`, run **Test**, then delete it, and check both the cache dir and the key are gone.
2. **Stop → resume:** start a download, stop it from the *menu bar extra*, check that the Library row shows **Incomplete**, resume from the row's `…` menu, and check it completes.
3. **Server default:** set a test model as the server default from the Library, check that the plist `--model` changed and the server restarted (a new start time), then restore the original default.
4. **Window lifecycle:** open from the menu bar, Cmd+Tab away and back (Foreground), close the window (UIElement), and reopen it.
5. **Server off:** stop the server, check that the menu bar icon dims and that **Test** reports a clear error, then start it again.
