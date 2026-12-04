# Checking work on a screen

- Run what you built and look at it before you call it done: a browser for a web page, a simulator or an emulator for a mobile app.
- Install what a check needs (browsers, emulators, recorders) only inside your own workspace image. Never install anything on the owner's machine itself.
- Record a short video or screenshots of the check and name the files in your answer. In the app's own image, `record-screen FILE COMMAND` runs a command on a virtual display and records it; a browser test can also record its own video.
- In that image, system packages are installed with `sudo apt-get install` and last until the image is rebuilt; what you install under your home folder stays.
- Use a viewport of 1280 by 800 unless the task says otherwise.
- Open only local addresses and the sandboxes the owner allowed. Never a production system.
- If a sign-in page appears, type nothing, delete the recording and stop with "sign-in needed".
