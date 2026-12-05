// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package repo

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A copy the app makes is one agents may push from, to their own branches
// only. Its pre-push hook is the wall: whoever pushes, nothing goes to the
// default branch (the one named at copying, the one origin names now, main
// or master), nothing is forced or deleted, and only branches are pushed.
// When an agent's run pushes, SLACKOFF_PUSH names the one branch it may
// push, and the hook refuses every other.

// PushVar names the one branch a run may push.
const PushVar = "SLACKOFF_PUSH"

const guardHook = `#!/bin/sh
# Written by SlackOff. From this copy nothing is pushed to the default
# branch, nothing is forced or deleted, and an agent pushes its own branch only.
protected=$(git config --get slackoff.protected)
now=$(git symbolic-ref --quiet --short refs/remotes/origin/HEAD 2>/dev/null)
now=${now#origin/}
while read -r lref lsha rref rsha; do
	b=${rref#refs/heads/}
	if [ "$b" = "$rref" ]; then
		echo "SlackOff: only branches are pushed from here, not $rref" >&2; exit 1
	fi
	if [ "$b" = "$protected" ] || [ "$b" = "$now" ] || [ "$b" = main ] || [ "$b" = master ]; then
		echo "SlackOff: $b is the default branch; push your own branch" >&2; exit 1
	fi
	if [ -n "$SLACKOFF_PUSH" ] && [ "$b" != "$SLACKOFF_PUSH" ]; then
		echo "SlackOff: this run pushes $SLACKOFF_PUSH only" >&2; exit 1
	fi
	case "$lsha" in *[!0]*) ;; *) echo "SlackOff: deleting a branch is not allowed" >&2; exit 1 ;; esac
	case "$rsha" in
	*[!0]*) git merge-base --is-ancestor "$rsha" "$lsha" 2>/dev/null || { echo "SlackOff: $b would be overwritten; force-pushing is not allowed" >&2; exit 1; } ;;
	esac
done
exit 0
`

// Guard makes dir a copy agents may push from: it writes the pre-push hook
// and names protected, the default branch, which is never pushed to.
func Guard(dir, protected string) error {
	if protected == "" || strings.ContainsAny(protected, " \n\"'$`\\") {
		return errors.New("the default branch is not known")
	}
	common, err := git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	hooks := filepath.Join(strings.TrimSpace(common), "hooks")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-push"), []byte(guardHook), 0o700); err != nil {
		return err
	}
	if _, err := git(dir, "config", "slackoff.protected", protected); err != nil {
		return err
	}
	_, err = git(dir, "config", "slackoff.copy", "true")
	return err
}

// IsCopy says whether dir is a copy the app made, which agents may push from.
func IsCopy(dir string) bool {
	out, err := git(dir, "config", "--get", "slackoff.copy")
	return err == nil && strings.TrimSpace(out) == "true"
}

// PushEnv is what a run that may push branch to the GitHub repository name
// gets in its environment: the token as a header for that repository only,
// never on a command line or in a file, and the branch for the hook.
func PushEnv(name, token, branch string) []string {
	env := []string{PushVar + "=" + branch}
	return append(env, tokenEnv(token, "https://github.com/"+name+".git", "https://github.com/"+name)...)
}

// tokenEnv hands git the token for the given addresses, in its environment.
func tokenEnv(token string, urls ...string) []string {
	if token == "" {
		return nil
	}
	header := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(urls))}
	for i, u := range urls {
		n := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+n+"=http."+u+".extraHeader", "GIT_CONFIG_VALUE_"+n+"="+header)
	}
	return env
}
