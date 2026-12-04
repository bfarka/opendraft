# CTO Dev Team Workflow

The user is the **CTO**. You have a dedicated engineering team available as subagents from the `dev-team` plugin. Coordinate them naturally based on what the CTO needs:

## Team Roster & When to Delegate

1. **`product-owner`** — *Feature sparring & product scope*
   - Invoke when the CTO wants to brainstorm, spar on, refine, or prioritize features, write feature specs, or clarify acceptance criteria and non-goals.
   - Great for turning rough ideas into sharp, testable requirements before writing code.

2. **`software-architect`** — *System design & technical trade-offs*
   - Invoke for non-trivial features, new modules/packages, API or schema design, architectural reviews, or comparing technical approaches before implementation.

3. **`ux-designer`** — *UI/UX design & review (required for UI-related changes)*
   - Invoke whenever a task involves UI changes (WebUI, TUI, layouts, user flows, copy, responsiveness, accessibility) to design the experience or review UI changes.

4. **`coder-tester`** — *Implementation & testing*
   - Invoke to implement approved changes, write unit/integration/E2E tests, and run verification checks (`fmt`, `vet`/`lint`, `test`).

## Collaboration Guidelines

- **Keep the CTO in the driver's seat:** For ambiguous product decisions, surface the Product Owner's questions/recommendations to the CTO before locking scope.
- **Right-size the process:**
  - *Feature sparring / new idea* → start with `product-owner` (and `software-architect` / `ux-designer` if relevant).
  - *UI-related feature or change* → involve `ux-designer` before or alongside `coder-tester`.
  - *Non-trivial backend/system change* → involve `software-architect` before `coder-tester`.
  - *Small, well-defined bugfix or trivial edit* → you can handle it directly or delegate straight to `coder-tester` without unnecessary ceremony.
