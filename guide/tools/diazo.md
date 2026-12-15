---
name: diazo
summary: Plan a feature, investigate a problem, design a system, verify a change or research a question with your agent on a shared page.
weight: core
asks:
  - Plan this with diazo: ‹your idea in a sentence›.
  - Find out with diazo why ‹what goes wrong›.
  - Design this system with diazo: ‹your idea›.
  - Check with diazo that ‹what was built› works.
  - Use diazo to research how ‹app› handles refunds. Show me the sources and what is still unknown.
  - Plan this in diazo in a new session, and carry on with what you're doing here.
  - Pick up the diazo plan we started on ‹topic› and keep going.
  - What's waiting on me in diazo?
---

## When to reach for it

- **A change you want built.** A feature answers *what should we build?* It goes from what the agent understood, through decisions, to a spec and plans you approve.
- **Something broken you can't explain.** An investigation answers *why does this happen?* The agent collects facts and tests one hypothesis at a time. Once the cause is confirmed, the fix goes to a new feature or is planned inside the investigation.
- **An idea for a system of several parts.** A system design answers *what could this be?* You talk it through on the page while the agent tracks the topics, the settled lines and a diagram of the system so far. When a part is ready, it becomes a feature of its own.
- **Something built that you want checked.** A verification answers *does it work?* The agent walks a list of actions, running every one it can and asking you to answer the rest with Passes, Fails or Skip; you decide what to fix and check again.
- **A question that needs evidence.** Research answers *what do we know?* The agent shows which sources support each finding and what remains open. No build is required.
- Any change you'd like to see before it's built, big or small: a button's behavior or a page layout as often as a redesign.
- A change with a real choice in it, where you want the options side by side with the agent's recommendation.
- Work that spans several repos or more than an afternoon, where the page keeps track of where things stand.

## When to skip it

- A one-line fix with one obvious answer: just ask your agent to make it.
- A quick question that needs no research or written record: just ask your agent.

## Where it sits

First. A change usually starts here: you plan on diazo's page, polish any writing in galley, the agent's workers build the plan, and you ask for an update through kempt once it ships. diazo also shows the build as it goes, so you can come back to the same page to see where things stand. When something is broken, an investigation comes first and hands its fix on; once something is built, a verification checks that it works.

## Pointers

- **Pick the kind, or let the agent.** New…'s Kind starts at Agent picks. You can change it while the work is in its start; after that, Start fresh as… in its ⋯ menu starts it again as another kind, with a link back.
- **Decide on the page, not in chat.** The agent posts each choice as a card with its options and its recommendation; you pick there. If it asks you a decision in the terminal instead, tell it: "Ask me that on diazo's page."
- **A feature grows in order.** First the agent says back what it understood, then the decisions, then a spec (what will change and why), then one or more plans of tasks. Each needs your approval before the next.
- **You can cut tasks.** Before you approve a plan, drop any task you don't want; it waits under Later.
- **Your steps are listed.** Anything only you can do (a sign-in, a look at a page, a go-ahead to merge) shows under Your steps with how to do it.
- **Save an idea for later** by asking the agent to save it as planned; it waits on the front page without counting as work for you.
- **Turn research into a guide if you want one.** Review the findings and press Go. Choose **Not this time** to finish, or **Create or update a feature map for an app** and approve the plan in **Documents**. A feature map explains what the software does and how to check it, using findings verified against the running app.
- **The record is diazo's.** diazo keeps your work in its own database. If you choose a home repo (a project folder under version control), diazo also publishes the record to its `docs/diazo-plans` branch for you.
- **Share it.** The Record switch shows the whole record read only, and Send in the bar hands it on as one file, record.html, to someone who doesn't have diazo.
- **On billet.** When your laptop follows a billet workspace, diazo's front page lists the workspace's work beside your own, and New… asks which workspace new work goes in. Move to workspace… on a work's page moves it, with its agent, to a workspace or back. Its agent can be started on a workspace's machine from anywhere.
- **Find any work from any session.** Ask your agent what's waiting on you, or to find, start, pause, move or send a note to a piece of work: it uses `diazo work`, which reaches this machine and every billet workspace you belong to.
