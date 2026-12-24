# Sessions talk

**Goal:** Have one session send another a message and get its answer, with no copying between terminals.

**Offered when:** you have two sessions running.

## Walkthrough

1. **See who's there**

   Every session that can use muster joins it when it starts, under its session's name.

   ```
   Who else is on the bus, and what is each session working on?
   ```

   **Claude runs:** `list_agents`, which lists the sessions and whether each is busy.

2. **Send a note**

   A message goes to a session by name. If that session is idle, the message starts it working. If it's busy, it reads the message when it finishes.

   ```
   Ask the ‹other session› session what it's working on, and tell me when it answers.
   ```

   **Claude runs:** `send_message` to that session.

3. **Read the answer**

   The answer comes back on the same thread. If the other session is busy, give it a minute.

   ```
   Has it answered? Read me the thread.
   ```

   **Claude runs:** `get_inbox`, then `get_thread` to read the answer.

   From here on, when two sessions need to agree on something, ask one to tell the other, rather than carrying it yourself.
