#!/bin/sh
# Copyright (c) 2026 Adrian Voss
# SPDX-License-Identifier: MIT
#
# Starts the container from compose.yaml and checks it end to end: the app
# answers on 127.0.0.1 of this machine only, the agents start, the tools for
# looking at work and hearing voice messages are there, and what is in /data
# survives a stop and a start, and a backup lands on this machine. Signs
# nothing in and reads no secret.
#
#   sh scripts/containercheck.sh          (make container-check)
#
# SLACKOFF_PORT picks the host port (default 7879, so an app already running
# on 7878 is left alone). KEEP=1 leaves the container running afterwards.
set -eu

port=${SLACKOFF_PORT:-7879}
export SLACKOFF_PORT=$port
failed=0
ok() { echo "ok    $*"; }
bad() { echo "FAIL  $*"; failed=1; }
inside() { docker compose exec -T slackoff sh -c "$1" >/dev/null 2>&1; }

wait_up() {
  tries=0
  until curl -fs -o /dev/null "http://127.0.0.1:$port/"; do
    tries=$((tries + 1))
    if [ "$tries" -gt 60 ]; then
      docker compose logs --tail 30 slackoff >&2
      return 1
    fi
    sleep 1
  done
}

# The backup folder is made here first, private; otherwise Docker makes it.
mkdir -p -m 700 "${SLACKOFF_BACKUP_DIR:-./backups}"
docker compose up -d
wait_up && ok "the app answers on http://127.0.0.1:$port" || bad "the app does not answer on 127.0.0.1:$port"

published=$(docker compose port slackoff 7878)
case $published in
  127.0.0.1:*) ok "the port is published on 127.0.0.1 only ($published)" ;;
  *) bad "the port is published on $published, not 127.0.0.1" ;;
esac
code=$(curl -s -o /dev/null -w '%{http_code}' -H 'Host: slackoff.example.com' "http://127.0.0.1:$port/")
[ "$code" = 403 ] && ok "a request for another host name is turned away" || bad "a request for another host name got $code"

for cmd in "claude --version" "codex --version" "git --version" "ffmpeg -version" \
  "whisper-cli --help" "test -s /opt/voice/ggml-voice.bin" "command -v record-screen"; do
  inside "$cmd" && ok "$cmd" || bad "$cmd"
done

inside 'cd /tmp && rm -rf commitcheck && git init -q commitcheck && cd commitcheck && echo a > a && git add a \
  && git commit -qm check && cd /tmp && rm -rf commitcheck' \
  && ok "an agent can commit" || bad "an agent cannot commit (no git identity?)"

# The browsers start, headless, and open the app from inside the container.
for browser in chromium firefox; do
  script="const p=require(process.env.NPM_ROOT+'/playwright');(async()=>{const b=await p.$browser.launch();const pg=await b.newPage();await pg.goto('http://127.0.0.1:7878/');console.log(await pg.title());await b.close()})().catch(e=>{console.error(e);process.exit(1)})"
  inside "NPM_ROOT=\$(npm root -g) node -e \"$script\"" && ok "$browser opens the app" || bad "$browser does not open the app"
done

# A short recording of a virtual display, and speech to text on a sound.
inside 'cd /tmp && record-screen check.mp4 sleep 2 && test -s check.mp4 && rm check.mp4' \
  && ok "record-screen makes a video" || bad "record-screen makes no video"
inside 'cd /tmp && ffmpeg -loglevel error -y -f lavfi -i sine=frequency=440:duration=2 -ar 16000 -ac 1 tone.wav \
  && whisper-cli -m /opt/voice/ggml-voice.bin -f tone.wav -nt && rm tone.wav' \
  && ok "whisper-cli reads a sound with the model" || bad "whisper-cli cannot read a sound"

# /data and /agent are volumes: a mark left there is still there after down and up.
mark="check-$(date +%s)"
inside "echo $mark > /data/.containercheck && echo $mark > /agent/.containercheck"
docker compose down
docker compose up -d
wait_up || bad "the app does not answer after a restart"
inside "grep -qx $mark /data/.containercheck && grep -qx $mark /agent/.containercheck" \
  && ok "/data and /agent survive down and up" || bad "/data or /agent was lost on down and up"
inside "test -s /data/slackoff.db" && ok "the database is in /data" || bad "no database in /data"
inside "rm -f /data/.containercheck /agent/.containercheck"

# The nightly backup goes to a folder of this machine, private, with no key.
backups=${SLACKOFF_BACKUP_DIR:-./backups}
if [ "$(date -u +%H)" -ge 3 ]; then # before 3 o'clock no backup is due yet
  tries=0
  until ls "$backups" 2>/dev/null | grep -q '^slackoff-' || [ "$tries" -gt 30 ]; do
    tries=$((tries + 1))
    sleep 1
  done
  newest=$(ls "$backups" 2>/dev/null | grep '^slackoff-' | tail -n 1)
  if [ -n "$newest" ] && [ -s "$backups/$newest/slackoff.db" ] && ! [ -e "$backups/$newest/files/master.key" ]; then
    ok "a backup without a key is in $backups/$newest"
  else
    bad "no backup was written to $backups"
  fi
fi
inside "test -w /backup && test \"\$(stat -c %a /backup)\" = 700" \
  && ok "the app can write to /backup, and only it" || bad "/backup cannot be written or is not private"

if [ "${KEEP:-}" != 1 ]; then
  docker compose down
fi
if [ "$failed" = 0 ]; then
  echo "The container passes. Sign the agents in yourself: docker compose exec -it slackoff claude"
fi
exit "$failed"
