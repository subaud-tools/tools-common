# kempt's walk

Three clicks on the sections of kempt's page, beside the terminal. The intro card opens the walk. Each step has two notes: `prepare` shows while the agent is still getting the step ready ("Nothing to prepare." means the step has none), then the note once the control is there. A step with `after` shows a second note once its control is pressed, with OK. The end card says what the learner learned and ends the walks.

## intro
title: kempt: what is on this device.
text: kempt set up everything you've seen so far, and keeps it up to date.

## 1
tool: kempt
target: section-update
after: New versions show here.
after_note: Nothing changes until you say so.
look: Update, in the row of sections at the top of kempt's page
agent: Nothing: cast opens kempt's page on the right of this split page when the walk reaches this step.
prepare: Your agent is opening kempt's page on the right. If it asks you something on the left, answer it there.

Press Update.

## 2
tool: kempt
target: section-configured
look: Configured, in the row of sections at the top of kempt's page
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press Configured.
There you see what your agents have: tools, settings and rules.

## 3
tool: kempt
target: section-layers
after: Your changes get their own layer.
after_note: The suite's setup is the layer called starter. What you change goes on top of it, and an update keeps it.
look: Layers, in the row of sections at the top of kempt's page
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press Layers.

## end
learned: To update, tell your agent: "Bring my tools up to date with kempt."
learned: Change a setting on this page, and it stays when you update.
next: That's the walk. For your own projects, tell your agent: "Help me set up my workspaces." More in the guide: subaud.tools/guide.
next_tool:
