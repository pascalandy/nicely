# D059 Let a human type each answer, and show no button

Decided 2026-10-16. Every screen uses keyboard input without buttons. Confirmations show a translated choice, such as `[y/N]` in English or `[o/N]` in French. They accept local answers and always accept `y` or `yes`. Choices use keyboard-navigable lists. [Modes](../contract/modes.md) owns the look, including key grants.

**Why.** Pascal chose this in [M07](../../milestones/M07-forms.md). Huh's buttons showed focus by color alone, hiding the default under `NO_COLOR`. A text default survives color removal and screen readers, and the question and answer remain visible.

**Rejected.** Confirm buttons, even with No focused or a table of facts above them.
