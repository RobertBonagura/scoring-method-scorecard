# 04 — FR2: assessment and practice plan

**Status:** not started. **Executed by:** —

## Why

The second of the two functional requirements: after a round is complete, the user receives an
assessment and a recommended practice plan derived from their scorecard. FR1 exists to make this
possible — recording 18 holes of grades with nothing drawn from them is a scorecard, not the product.

It sits behind the client work deliberately (`CLAUDE.md`), not because it is hard.

## What

A rules-based diagnosis over the round's aggregates, exposed on the API and shown at the end of a
round in the app.

- Aggregate per published card: zone entries, down-in-3 conversions, short putts made, `O` count,
  total putts.
- Map aggregates to a diagnosis and a practice recommendation.
- An endpoint on a published scorecard returning the assessment.
- A screen in `client/` after publish, and the summary tallies it already computes reused rather
  than duplicated.

## Constraints and gotchas

- **The mappings are specified, not invented.** `docs/THE_SCORING_METHOD.md` §3 has the exact
  scenario → diagnosis pairs (high zone entry with low down-in-3 → wedge and short game; repeated
  short-putt X's → putting drills; multiple O's → club selection and course management). Implement
  those. Inventing heuristics that feel reasonable is the failure mode here.
- **This is why publish refuses an incomplete card.** A diagnosis drawn from 11 of 18 holes is a
  wrong answer rather than a partial one, which is the justification for the 409
  `incomplete_scorecard` already in place — so the assessment can assume 18 recorded holes.
- **It is also why `DELETE` on a published card is in tension with the no-data-loss NFR**
  (`BRAIN_DUMP.md:158`). Once published rounds are the history assessments read, revisit that:
  soft delete, or refuse published cards with a 409.
- Domain logic belongs in `internal/round` (or a sibling), depending on the `Querier` interface it
  declares rather than on pgx, so the rules are testable without a database. The rules table is the
  part worth testing exhaustively — one test per documented scenario.
- Whether the assessment is computed on read or stored at publish is a real decision: stored means
  a rules change does not retroactively alter a player's history; computed means fixing a bad rule
  fixes every past round. Pick one on purpose.

## Done when

Publishing a round produces an assessment that matches the scenarios in `docs/THE_SCORING_METHOD.md`
§3, visible in the app, with a test per documented scenario.
