# 06 — Hole entry follow-ups

**Status:** not started. **Executed by:** —

Two loose ends left by the hole navigation work in `28caf14`, which added the prev/next chevrons to
`client/lib/widgets/hole_strip.dart`. Both are small and independent of everything else in this
backlog.

## Auto-advance when a hole is complete

**Why:** moving on is the most common thing the player does all round. The chevrons made it explicit;
having it happen on its own would make it free.

**The catch that stopped it being built already:** `holesRecorded` counts the four *grades* and
deliberately excludes `total_strokes` — it is context for the player, not one of the four things The
Scoring Method grades. So a hole is "complete" the moment the fourth grade lands, and a player who
enters strokes last would be yanked off the hole mid-entry, every hole, all round.

**Options, if picked up:** advance only when strokes are already set or still empty after a beat; or
advance always but pair it with an undo. Either way it needs a real device test, not just a widget
test — the annoyance is a timing thing that does not show up in `pumpAndSettle`.

## Swipe does not work over the Total strokes row

**Why:** `_HolePage` builds "Total strokes" as a horizontally-scrolling `ListView` (`scrollable:
true` in `NumberRow`), because 12 stroke values are too wide to divide the screen by. It occupies
roughly a fifth of the page, and a horizontal drag started there scrolls the numbers instead of
paging the `PageView`. On that strip of screen, swiping to the next hole silently does nothing.

The chevrons route around it, so this is no longer blocking — but swipe working everywhere except
one band is the kind of inconsistency that reads as a bug.

**Fix means that row stops being a horizontal list:** two wrapped rows of six, a narrower default
range with a way to reach the rare high scores, or a different control entirely. Whatever replaces it
has to keep the tap-again-to-clear behaviour every control on the screen shares, and keep fitting
without scrolling — a control that has to be scrolled to is a control that gets skipped between shots.
