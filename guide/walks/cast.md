# cast's walk

Five clicks on the split page and cast's own page. Each step has two notes: `prepare` shows while the agent is still getting the step ready (what it is doing, what the learner will do next; "Nothing to prepare." means the step has none), then the note once the control is there: its first line is what to press, the rest what is happening. The end card says what the learner learned and leads to the next walk. The intro card opens the walk: what the tool is for and what the learner will do, with Start, while the agent prepares step 1.

## intro
title: cast: your sessions.
text: cast keeps your work in sessions: one terminal for each piece of work, in its workspace. In five clicks you'll see your session's split page and the tabs beside it, and cast's lists of your sessions and workspaces.

## 1
tool: cast
target: split
press: ok
look: the divider between the terminal and the tabs
agent: Nothing more: cast guide start opened this split page beside the terminal.
prepare: Nothing to prepare.

Press OK.
This window is a session: a terminal for one piece of work in one workspace, named after both, like workspace/work. Your agent runs on the left. The session keeps running even if you close this window, so you can step away and come back to it.

## 2
tool: cast
target: cast-tab
press: ok
look: the right-hand side, where cast's page now shows
agent: Nothing: cast opens its own page on the right of this split page when the walk reaches this step.
prepare: Your agent is opening cast's own page on the right. When it's there, you'll press OK.

Press OK.
The right side holds the pages your agent opens for this session, one tab each: a plan, a document, this list. Terminal on the left, pages on the right: that's the split page.

## 3
tool: cast
target: sessions-tab
look: the sessions tab on cast's page
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press sessions.
These are your sessions, running or stopped; the one you're in is among them. Starting a new piece of work starts a new session, so each keeps its own terminal and pages. A session waiting on you is marked needs you, so you can see where you're wanted. Use Open for a running session. Restore brings a stopped session back in its saved folder. If the saved conversation is missing, the agent starts fresh.

## 4
tool: cast
target: open-ghostty
press: ok
look: Open in Ghostty, in the menu under Open ▾ on your session's row
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press OK.
On a Mac with the suite set up, look under Open ▾. Chrome puts the terminal beside its pages. Ghostty shows the same session in a plain terminal app, without the pages. Opening it in Ghostty moves it there, and Chrome brings it back with its pages.

## 5
tool: cast
target: folders-tab
look: the folders tab on cast's page
agent: Nothing: wait for the learner's click.
prepare: Nothing to prepare.

Press folders.
These are the folders cast knows. A folder of workspaces, like your GitHub folder, makes each folder inside it a workspace. A single workspace is one folder on its own, and it can hold several repos, so one session can work across all of them. Ask your agent to add a folder.

## end
learned: A session is a terminal for one piece of work in one workspace, and it keeps running when you close its window.
learned: On a Mac, Chrome shows the terminal beside its pages. Ghostty shows just the terminal. You can switch between them.
learned: cast's page lists your workspaces and your sessions, running or stopped.
learned: Restore reopens a stopped session. It can resume the conversation only if the transcript is still available.
learned: A workspace is one folder that can hold several repos, so one session can work across them.
next: Plan a small change on diazo's page.
next_tool: diazo
