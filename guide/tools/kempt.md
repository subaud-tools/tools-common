---
name: kempt
summary: Shows what's installed on your device and keeps it current, showing you every change before it makes it.
weight: core
asks:
  - Which subaud tools do I have, and are any out of date?
  - Bring my tools up to date with kempt.
  - Install the new ‹tool› release.
---

## When to reach for it

- A release has shipped and you want it on your device.
- You want to know what you have and what's behind.
- Setting up a new device like your old one.

## When to skip it

- A tool you're building and testing locally: your agent installs that build directly.

## Where it sits

First and last. Setup uses kempt to install the suite, and once a change ships, kempt brings the new version to your device, with the tool's plugin, which holds its skills.

## Pointers

- **Read before it runs.** kempt shows every change an update would make first, and changes nothing until you say yes.
- **A new major version waits.** kempt names the tool and holds it back until you ask for the upgrade.
- **Running it twice is safe.** If nothing changed, it does nothing.
- **It keeps itself current too,** along with the tools it installed.
- **Your own changes go in your layer,** which goes on top of the suite's setup. Change settings on kempt's page rather than in the files it manages, because an update can replace those.
- **You can stop, and come back.** On kempt's page, the ⋯ in Layers has Stop managing this device…. Your files, tools and settings stay, and Manage this device again starts it again.
