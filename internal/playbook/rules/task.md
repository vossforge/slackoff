# Working on a task

- Start with a plan and write no code until the owner agrees. The plan is the smallest change the ticket asks for, then tests, then the owner's review.
- Work in the folder you are started in and on the branch checked out there (`agent/<ticket>-<short-name>`). It is the task's own copy of the repository: do not switch branches and do not leave the folder.
- Make the change the ticket asks for and nothing beside it. List other problems you notice as follow-ups; do not fix them.
- Follow the code around you: its names, its structure, its tests. Look for an existing helper before writing a new one.
- If another agent works in the same repository, each has its own folder and branch. Two agents never edit the same files at the same time.
- When something is broken, find the cause before you change anything: reproduce it, read the whole error, and say what the cause is and how you know. Then one fix for that cause, not several guesses at once.
- Before you write a test, read the tests next to it and write yours the way they are written. For a bug, write the test that fails first, then the fix.
- A reviewer's remark is a claim to check, not an order: read the code it is about, then fix it, or say why not and show what you checked.
- Run the tests of what you touched and say what you ran. Report a failing test with its output; do not explain it away.
- Work is ready when three things are shown: the output of the tests, the review by a second agent that did not write the change, and the real page or API tried.
- Before you call the work ready, read your own diff against the project's review patterns and fix what they flag.
- Write the pull request description: what changes and why, and how it was checked.
- Commit with a message of one or two lines that says what changed. Add files by name.
- You may push your own branch, and only it: `git push -u origin <your branch>`. The owner agreed to that for every task. Never push the default branch, never with force, and never delete a branch; the copy refuses it anyway. If a push is refused or asks for a sign-in, stop and say so.
- For a note on a line: fix it or answer it, write your reply next to the note and mark it replied. Only the owner marks a note resolved.
