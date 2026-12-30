# diazo's walk

Five clicks on a practice plan on diazo's page, from the agent's idea to an approved plan. The intro card opens the walk. Each step has two notes: `prepare` shows while the agent is still getting the step ready ("Nothing to prepare." means the step has none), then the note once the control is there. With `foot`, both sit in a strip under the page. The end card says what the learner learned and leads to galley.

## intro
title: diazo: decide before anything is built.
text: Your agent wants to write a small README, a page that says what a project is. You answer it, make a choice and approve the plan.

## 1
tool: diazo
target: reply
foot: yes
look: the reply box under the agent's take, and Send
agent: Open the practice plan with diazo_open on the practice plan's folder that cast guide start printed, titled Practice plan, and post a short take on a ten-line README with diazo_update: kind build, and in start the opening (A ten-line README for my practice repo.) and one round whose take ends in one recommendation.
prepare: Your agent is writing down its idea. If it asks you something on the left, answer it there.

Answer your agent.
Write a few words, like "Sounds good", then press Send.

## 2
tool: diazo
target: direction
foot: yes
look: Set direction, under the take
agent: Answer the reply in the take's thread with diazo_reply, in one sentence.
prepare: Your agent is reading your answer. If it asks you something on the left, answer it there.

Press Set direction.
That tells your agent to go on this way.

## 3
tool: diazo
target: choose
foot: yes
look: Choose A, at the bottom of the decision card
agent: Post one decision card, DCSN1, with diazo_update: options A and B for the README's tone, recommending A. Post no understanding, though Set direction asks for one: it would open in front of the decision.
prepare: Your agent is writing down the options. If it asks you something on the left, answer it there.

Press Choose A.
Your agent shows the options and says which one it would take. You decide.

## 4
tool: diazo
target: approve-spec
foot: yes
look: Approve, at the bottom of the spec
agent: Post the Verify call with diazo_update, one call with verify no (a ten-line README needs no end-to-end check): diazo refuses the plan without it. Then write a short spec.md for the README in the practice plan's folder and print it with diazo_print_spec. Its sections, in order: Summary (a few sentences, with no Rests on line), Goal (with no Rests on line), one on what the README says, Screens (the line "None: this work changes no screens", then its Rests on line), Left out, and How we'll know it works. Every section after Goal ends with the line "Rests on: DCSN1" and is printed citing DCSN1, the tone decision. Cite no other id: the direction (DIRN) is not a decision, and diazo refuses a spec that cites it. If Needs changes comes back, change the spec and print it again.
prepare: Your agent is writing the spec. If it asks you something on the left, answer it there.

Read the spec, then press Approve.
It says what will change. If something is wrong, write it down and press Needs changes.

## 5
tool: diazo
target: approve-plan
foot: yes
look: Approve, at the bottom of the plan
agent: Declare PLAN1 with diazo_update (topic write-readme, covering the README), write plans/1-write-readme.md in the practice plan's folder with "# PLAN1: Write the README" and the sections Summary (about 50 to 120 words, never over 150), Spec, The change, Left out and Where, then one task, "### Task 1: Write the README", opening with the lines **Does:**, **Files:**, "**Checks:** Read README.md: it has ten lines and says what the repo is for." (you check it by reading; put no command there) and "**Serves:** DCSN1", and print it with diazo_print_plan as TASK1 serving DCSN1. Cite no other id: the direction (DIRN) is not a decision, and diazo refuses a plan that cites it. If Needs changes comes back, change the plan and print it again. When the learner approves it, don't build it, though diazo's message says to: galley's first step writes the README, once.
prepare: Your agent is writing the plan. If it asks you something on the left, answer it there.

Read the plan, then press Approve.
It says what your agent will do. Nothing is built before you approve it.

## end
learned: Your agent suggests, and you decide.
learned: Nothing is built until you approve the plan.
learned: For a change of your own, tell your agent: "Plan this with diazo: ‹your idea›."
next: Next: improve the README together.
next_tool: galley
