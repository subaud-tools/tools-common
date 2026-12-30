# cast's walk

Three clicks on cast's own page, beside the terminal. The intro card opens the walk. Each step has two notes: `prepare` shows while the agent is still getting the step ready ("Nothing to prepare." means the step has none), then the note once the control is there. A step with `after` shows a second note once its control is pressed, with OK. The end card says what the learner learned and leads to diazo.

## intro
title: cast: your sessions.
text: A session is one piece of work, with your agent in it. cast keeps them all.

## 1
tool: cast
target: cast-tab
press: ok
look: the right-hand side, where cast's page shows
agent: Nothing: cast opens its own page on the right of this split page when the walk reaches this step.
prepare: Your agent is opening cast's page on the right. If it asks you something on the left, answer it there.

Press OK.
On the left you talk to your agent. On the right are the pages it opens for you.

## 2
tool: cast
target: sessions-tab
after: Your work is here.
after_note: Each piece of work has its own session. It goes on when you close the window, and you find it again here.
look: Sessions on cast's page
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press Sessions.

## 3
tool: cast
target: folders-tab
after: Your projects go here.
after_note: A project's folder is called a workspace. You can add yours after the walk.
look: Folders on cast's page
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press Folders.

## end
learned: Your agent is on the left, its pages are on the right.
learned: Closing the window doesn't stop the work. Open it again from Sessions.
next: Next: plan a small change.
next_tool: diazo
