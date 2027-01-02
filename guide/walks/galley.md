# galley's walk

Four clicks on the practice README in galley, from an instruction to an approved document and its Share menu. The intro card opens the walk. Each step has two notes: `prepare` shows while the agent is still getting the step ready ("Nothing to prepare." means the step has none), then the note once the control is there. With `ready`, the note comes once that element is there: galley's Add instruction appears only after a selection. With `wait_ring`, the step rings that control while it waits: the box's own Add instruction, before Revise is there. A step with `after` shows a second note once its control is pressed, with OK. The end card says what the learner learned and leads to kempt.

## intro
title: galley: improve a text together.
text: Your agent writes the README. You mark what should change, and your agent rewrites it.

## 1
tool: galley
target: add-instruction
ready: select-passage
look: Add instruction, after you select a sentence
agent: Write the practice README, once, at the practice README path that cast guide start printed (outside the plan's folder: diazo keeps its own README.md there), ten lines as the spec says. Read it to check it, with no command, and put right what isn't, then open it with galley_open. From then on leave it as it is until the learner's first round.
prepare: Your agent is writing the README. If it asks you something on the left, answer it there.

Select a sentence, then press Add instruction.
Then write what you'd change, like "make this shorter".

## 2
tool: galley
target: revise
wait_ring: add-words
look: Revise at the top of the page, once an instruction is added
agent: Nothing: wait for the learner's click.
prepare: Write what you'd change, then press Add instruction.

Press Revise.
Your agent gets what you marked, and rewrites it.

## 3
tool: galley
target: approve
look: Approve at the top of the page, once your agent has answered the round
agent: Make the round's changes to the README, then answer the round with galley_ack.
prepare: Your agent is rewriting what you marked. If it asks you something on the left, answer it there.

Read it, then press Approve.
That ends the review.

## 4
tool: galley
target: share
after: Pass it on.
after_note: Save it, or copy it to send to somebody.
look: Share at the top of the page, at the right end of the line with the document's name
agent: Nothing: wait for the learner's click.
prepare: Your agent hears that you approved. If it asks you something on the left, answer it there.

Press Share.

## end
learned: Mark what should change, then press Revise.
learned: Approve when it reads right.
learned: For a text of your own, tell your agent: "Let's use galley to edit ‹file›."
next: Next: see what is on this device.
next_tool: kempt
