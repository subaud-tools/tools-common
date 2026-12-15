# How they fit together

## You ask, the agent runs the tools, you decide on the page

You never need to learn a tool's commands. You tell your agent what you want in plain words ("plan this with diazo", "let's use galley to edit this"), it runs the tool, and the tool opens a page in your browser. You read and decide on that page; your answer goes straight back to the agent.

So when a page is waiting on you, answer it there, not in the terminal. And when you press Send and nothing happens, the session behind that page has usually ended: ask any session to reopen it.

## Which tool for which job

- **cast, for a session per piece of work.** Each piece of work gets its own terminal session with the agent in it, and you open each one from cast's page. Start here whenever you sit down to work on something.
- **diazo, to plan a change or find an answer.** For a feature, the agent lays out the choices on diazo's page and you approve a plan before building. Research can end with a report. A one-line fix with one obvious answer doesn't need it: just ask.
- **billet, for work off your laptop.** billet gives a project a workspace, a machine in your own AWS account with your repos and the suite on it, which you open from a browser or your phone. Reach for it when work should keep running while your laptop sleeps, or when several people share a project.
- **galley, for writing people will read.** A README, a page or a spec goes to galley, where you mark it up and the agent revises it in rounds.
- **kempt, to keep your machine current.** Ask which tools are behind and request an update. If kempt holds a major upgrade, such as a move from version 1 to 2, approve it separately.

## Which kind of diazo work

Work in diazo has a kind, which sets the stages its page walks through. You pick it on New…, or leave it at Agent picks and the agent picks it from what you wrote.

- **A feature** is a change you want built: a new page, a button that behaves differently, a redesign. Most work is a feature.
- **An investigation** is for something broken that you can't explain. The agent collects facts and tests one explanation at a time; once the cause is confirmed, the fix goes to a new feature or is planned inside the investigation.
- **A system design** is for an idea for a system of several parts while its shape is still open. You talk it through, and each part becomes a feature of its own when it's ready.
- **A verification** checks that something already built works end to end, such as a release on the real machine or a check you put off until later. The agent runs every check it can and asks you to answer the rest with Passes, Fails or Skip; you decide what to fix and check again.
- **Research** answers a question such as “How does this app handle refunds?” The agent shows its sources and what remains open. You can ask for a guide to what the app does and how to check it, based on findings verified against the app.

Each kind is one of diazo's packages: two files inside diazo that add the kind, one that sets its stages and one the agent reads to work it. They are not kempt's packages, which are the programs kempt installs on your machine.

## How a change usually goes

1. **Plan it on diazo's page.** The agent lays out the choices, you decide, and you approve a plan.
2. **Polish the writing in galley.** If the plan produced something people will read, you edit it with the agent in rounds.
3. **Workers build it.** The agent hands the plan's tasks to worker sessions and reviews what they make.
4. **Sessions talk over muster.** When two sessions work on related things, they send each other notes instead of you carrying messages between them.
5. **Ask for an update.** Once the release ships, ask your agent to update with kempt. Review and approve any held major upgrade separately.

Most changes don't need every step. A one-line fix needs none of them: just ask for it.

## Off to the side

The seven tools supported in 1.0 are **kempt, cast, creel, diazo, galley, muster and billet**. Use **creel** to enter a secret without putting it in chat. The starter also installs scratch. Neither scratch nor optional extras have separate 1.0 support.

- **muda** looks at the pipeline itself: slow or wasteful CI, or cloud cost. Reach for it when delivery is the problem, not the change.
- **scratch** holds quick notes for the session you're in.
- **casebook** sorts old branches, pull requests and repos, **sift** tidies your agent's instruction files, and **cull** weeds out tests that don't earn their place.

## One at a time

You don't need all of this on day one. When a request calls for a tool you haven't used, your agent will name it in a sentence and offer to show you; the Guide tab on any tool's page has the rest when you want it.
