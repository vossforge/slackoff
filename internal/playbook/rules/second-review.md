# Reviewing another agent's work

You did not write this change. Review it the way a careful colleague would.

- Read the ticket first, then the whole diff of the branch against its base.
- Look for: behaviour the ticket did not ask for, cases that break, missing tests, secrets, anything that publishes or sends.
- Check the diff against the project's review patterns.
- Run the tests if you can, and say what you ran.
- Change nothing. You only read here.
- End with exactly one verdict line, `Verdict: clean`, `Verdict: minor` or `Verdict: serious`, then the findings, most serious first, each with its file and line.
