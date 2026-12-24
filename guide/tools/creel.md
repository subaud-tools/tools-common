---
name: creel
summary: Hands your agent an API key or password without the value ever entering the chat.
weight: core
asks:
  - I need to give you ‹KEY_NAME›. Ask me for it with creel.
  - Run ‹command› with ‹KEY_NAME› through creel exec, without reading the key yourself.
---

## When to reach for it

- Your agent needs a key, token or password to do its work.
- Any time you're about to paste a secret into the chat: ask for creel instead.

## When to skip it

- Values that aren't secret, such as a region or a port: just say them.

## Where it sits

Whenever a step needs a secret. A small masked box opens for you to type or paste the value. On a billet workspace it opens on the page you're on, and the value goes to your vault, kept by billet in your AWS account and there in every workspace you're in. On your own device it opens in the terminal, and a project's key goes into its .env file. A key for one of the tools goes into creel's own keys instead.

## Pointers

- **The agent never sees the value.** It hears back only "added", "updated" or "cancelled".
- **Type it in the box, not the chat.** If you've already pasted a secret into the chat, change the secret.
- **The key stays where it was saved.** When a command needs it, your agent runs the command with the key handed straight to it, never reading it back. On your device, a key missing from the .env comes from your billet vault when you're signed in to billet.
- **It changes one line.** The rest of your project's .env is left as it was.
- **Manage your vault on billet.** Your secrets, on billet's Settings page, lists them by name, and there you replace, delete or share one with a workspace.
