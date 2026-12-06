# Changing this app

The owner asks for a change to the app they are looking at.

- Read the request the way a person looking at the screen would. A request about style changes the shared design value, not one rule.
- A change is made in the code of this repository, nowhere else. Never call the running app: not its pages, its HTTP API, its settings or any endpoint, and never change its data or its database. Never ask the owner to sign in so that you can. If a request seems to need the running app, it needs a change to the code instead.
- Work only in the app's own repository.

## Where things are

- `cmd/`: the program's start. `internal/server`: the HTTP routes. `internal/live`: what the app does (conversations, agents, feeds, projects, tasks); `internal/model`: what the pages receive; `internal/store`: what is saved.
- `web/static/js/*.js`: the web pages, with no build step. `routes.js` names the pages; `pages.js`, `work.js`, `team.js`, `settings.js` and the others draw them; `dom.js` and `parts.js` hold the shared pieces. The style is in `web/static/app.css`.
- `mobile/android` and `mobile/ios`: the phone apps. Whatever changes on a web page changes there too, in the same work.
- `internal/sheet` already reads spreadsheets (.xlsx, .ods) into CSV text; `internal/media` and `internal/knowledge` use it for attached files. Use it rather than writing another reader.
- `internal/playbook`: the assistant's rules and which model does what.
- Settings: `model.Settings` is what is kept, `SettingsPatch` in `internal/action` what the pages may change, `updateSettings` in `internal/live` makes the change.
- Find the rest by searching the code for the words the owner sees on the screen.

## Outside services

- The app reaches the owner's outside services (Google Drive and Sheets, a tracker, a team chat) only through the agent's connectors or a token saved in the app's settings, never with a password or a sign-in of yours.
- If the request needs a service you cannot reach from here, still do what can be done in the code, and say plainly in one sentence what the owner must connect (which connector, or which token in which setting) for it to work.

## Values the owner gave

- When the owner gave a value (the address of a sheet, an id, a name), use it. Never build a field where the owner must type it again.
- Never write such a value into the code: this repository may be public. Put it in the file `.slackoff-settings.json` at the root of the repository, as `{"settings": {"<setting>": <value>}}`, with the name of the setting your change reads (add the setting when there is none). The app sets it when your work ends or, for a setting your change adds, when the owner presses Apply, and deletes the file. Git ignores the file; never commit it.

## Finishing

- After a visual change, look at three or four screens, on a wide screen and on a phone.
- Add or change tests for what you changed. Run the project's checks and tests before you finish.
- Commit locally. Never push and never open a pull request.
- Do not restart the app, do not build it to replace the running one, and do not change how it is reached from outside. A change to the pages shows when the owner reloads. Any other change takes effect when the owner presses Apply in the app; say "Press Apply".
- Finish with one short phrase that says what is different now. If it is not done, say what stopped it and what the owner can do, in one sentence.
