---
name: billet
summary: Project workspaces in your own AWS account: a machine per project with your repos, the suite and your agent, opened from a browser or your phone.
weight: light
beta: true
asks:
  - Set up billet in my AWS account.
  - Update billet.
  - Move this work to my billet workspace.
---

## When to reach for it

- You want to work on a project away from your laptop: from another computer, or from your phone.
- Work in diazo should keep running on a machine that stays up when your laptop sleeps.
- Other people should work in the same project: each gets their own home on its workspace, with their own GitHub login.

## When to skip it

- All your work happens on one device: the suite there is enough.
- You don't have an AWS account you can deploy into, or a domain for the start page.

## Where it sits

Under everything else. billet gives a project its machine; cast, diazo, galley and the rest run on it as they do on your device. Work in diazo moves from your laptop to a workspace and back with Move to workspace… on its page, and its agent can be started on the workspace's machine from anywhere.

## Pointers

- **One deploy, then the start page.** Your agent deploys billet into the AWS account you're signed in to and opens its start page, where you make each workspace.
- **Sign in with a passkey,** in any browser or on your phone.
- **Repos once, when you make it.** New workspace takes the name, the size, the repos with a ★ on the home repo diazo publishes to, and which of your AWS sign-ins it gets, if any.
- **Sign-ins while it's made.** Its setup page asks for subaud.tools, GitHub, a code per AWS portal you chose and your model accounts (Claude or OpenAI); the AWS and model sign-ins can wait.
- **A workspace opens on its launcher,** a box per tool: diazo, cast and galley at first, with kempt's page and the others under Add to this workspace. Your repos are cloned and the suite is kept current by kempt.
- **Your settings live on Settings,** at the foot of the start page's left column: your passkeys, your defaults (model accounts and dotfiles), your AWS, your secrets and your workspaces. A workspace's Workspace settings changes what it gets for that workspace alone. Your agent, model and Yolo mode are set on kempt's page.
- **A machine costs only while it runs; its disks cost until you delete it.** Stop a workspace from the start page when you're done with it.
- **Each person on a workspace needs their own suite,** as on any shared machine.
