---
name: kempt
summary: Shows what's installed on your machine, sets it up and updates it.
weight: core
asks:
  - Which subaud tools do I have, and are any out of date?
  - Bring my tools up to date with kempt.
  - Install the new ‹tool› release.
---

## When to reach for it

- A release has shipped and you want it on your machine.
- You want to know what you have and what's behind.
- Setting up a new machine like your old one.

## When to skip it

- A tool you're building and testing locally: your agent installs that build directly.

## Where it sits

Start with kempt to set up your machine. Later, ask your agent what's behind and which updates are available for the tools you selected.

## Pointers

- **Preview changes to your settings.** Ask your agent to show you what would change before applying it. Interactive setup asks for confirmation; the account setup line can apply changes without stopping to ask.
- **Ask for an update.** kempt respects pinned versions (ones set to stay at a particular release). If it holds a major upgrade, such as version 1 to 2, review the named tool and approve that upgrade separately.
- **Running it twice is safe.** If nothing changed, it does nothing.
- **It keeps itself current too,** along with the tools it installed.
- **Keep personal changes in your own layer,** a set of settings applied over the starter. Updates can replace files managed by kempt.
