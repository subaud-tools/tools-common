---
name: diazo
summary: The planning page: your agent lays out the choices in a change, you decide on the page, and nothing is built until you approve a plan. It also investigates, designs, checks and researches.
weight: core
asks:
  - Plan this with diazo: ‹your idea in a sentence›.
  - Find out with diazo why ‹what goes wrong›.
  - Design this system with diazo: ‹your idea›.
  - Check with diazo that ‹what was built› works.
  - Research with diazo ‹your question›.
  - Plan this in diazo in a new session, and carry on with what you're doing here.
  - Create work in diazo for ‹your idea›, and don't start it yet.
  - Pick up the diazo plan we started on ‹topic› and keep going.
  - What's waiting on me in diazo?
---

## When to reach for it

- **A change you want built.** Build answers *what should we build?* It goes from what the agent understood, through decisions, to a spec and plans you approve.
- **Something broken you can't explain.** Investigate answers *why does this happen?* The agent collects facts and tests one hypothesis at a time. Once the cause is confirmed, the fix goes to new work or is planned in this work.
- **An idea for a system of several parts.** Design answers *what could this be?* You talk it through on the page while the agent tracks the topics, the settled lines and a diagram of the system so far. When a part is ready, it becomes work of its own.
- **Something built that you want checked.** Verify answers *does it work?* The agent walks a list of actions, running every one it can and asking you to answer the rest, each with two answers that say what you saw; if anything failed, you choose whether to fix it, and the failed actions are run again after the fix.
- **A question you want answered with sources.** Research answers *what do we know?* The agent shows what each finding rests on, how sure it is and what is still open.
- Any change you'd like to see before it's built, big or small: a button's behavior or a page layout as often as a redesign.
- A change with a real choice in it, where you want the options side by side with the agent's recommendation.
- Work that spans several repos or more than an afternoon, where the page keeps track of where things stand.

## When to skip it

- A one-line fix with one obvious answer: just ask your agent to make it.
- A quick question, where you don't need the sources kept: just ask your agent.

## Where it sits

First. A change usually starts here: you plan on diazo's page, polish any writing in galley, the agent's workers build the plan, and the release reaches you through kempt. diazo also shows the tasks as they are done, so you can come back to the same page to see where things stand. When something is broken, Investigate comes first and hands its fix on; once something is built, Verify checks that it works.

## Pointers

- **Pick the kind, or let the agent.** New work's Kind starts at Auto. You can change it while the work is in its Opening; after that, Start fresh as… in its ⋯ menu starts it again as another kind, with a link back.
- **Decide on the page, not in chat.** The agent posts each choice as a card with its options and its recommendation; you pick there. If it asks you a decision in the terminal instead, tell it: "Ask me that on diazo's page."
- **Build goes in order.** First the agent says back what it understood, then the decisions, then a spec (what will change and why), then one or more plans of tasks. Each needs your approval before the next.
- **You can put off tasks.** Before you approve a plan, write a note on any task you don't want yet, such as "leave out task 3 for now". The agent puts it in Later.
- **Your steps are listed.** Anything only you can do (a sign-in, a look at a page, a go-ahead to merge) shows under Your steps with how to do it.
- **Save an idea for later** by telling your agent: "Create work in diazo for ‹your idea›, and don't start it yet." It waits on the front page as not started, with a Start now button.
- **Research can end in a feature map,** a guide to what an app does and how to check it. When you've read the findings, press Approve, and the work is finished. If the question was about an app in a repo, you can then choose Write feature map, or Skip.
- **The record is diazo's.** diazo keeps every card, answer, spec and plan in its own database. When the work has a private home repo, diazo publishes the record to that repo's `docs/diazo-plans` branch itself, so neither you nor the agent commits it.
- **Share it.** The Record switch shows the whole record read only, and Share in the bar hands it on as one file, record.html, to someone who doesn't have diazo.
- **On billet.** When your device follows a billet workspace, diazo's front page lists the workspace's work beside your own, and New work asks which workspace new work goes in. Move to workspace… on a work's page moves it, with its agent, to a workspace or back. Its agent can be started on a workspace's machine from anywhere.
- **Find any work from any session.** Ask your agent what's waiting on you, or to find, start, pause, move or send a note to a piece of work: it uses `diazo work`, which reaches this device and every billet workspace you belong to.
