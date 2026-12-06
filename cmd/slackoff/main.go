// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Command slackoff runs the dashboard: one program that serves the browser
// client and its API on this machine.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vossforge/slackoff/internal/app"
	"github.com/vossforge/slackoff/internal/apply"
	"github.com/vossforge/slackoff/internal/auth"
	"github.com/vossforge/slackoff/internal/backup"
	"github.com/vossforge/slackoff/internal/knowledge"
	"github.com/vossforge/slackoff/internal/live"
	"github.com/vossforge/slackoff/internal/media"
	"github.com/vossforge/slackoff/internal/mock"
	"github.com/vossforge/slackoff/internal/mode"
	"github.com/vossforge/slackoff/internal/push"
	"github.com/vossforge/slackoff/internal/runner"
	"github.com/vossforge/slackoff/internal/server"
	"github.com/vossforge/slackoff/internal/store"
	"github.com/vossforge/slackoff/internal/vault"
	"github.com/vossforge/slackoff/web"
)

func main() {
	err := run()
	if errors.Is(err, errRestart) {
		os.Exit(apply.RestartCode) // the launcher starts the newly applied program
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, strings.ToLower(app.Name)+":", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:7878", "address to listen on; this machine only")
	data := flag.String("data", "", "folder for the app's own files (default: a private folder in your user profile)")
	memory := flag.Bool("memory", false, "show the demo only, keep nothing and forget it on exit")
	keyFile := flag.Bool("key-file", false, "at the first start, keep the key that protects saved sign-ins in a file in the data folder instead of the system keychain")
	resetLogin := flag.Bool("reset-login", false, "forget the passphrase, sign every browser out, and exit")
	webDir := flag.String("web", "", "serve the browser client from this folder instead of the built-in copy (for development)")
	sourceDir := flag.String("source", "", "the folder with this app's own code; with it, your agent can change the app when you ask it to in Settings")
	reposDir := flag.String("repos", "", "the folder that holds your git repositories (or is one); with it, your agent can work on tasks there, each in its own folder and branch")
	inContainer := flag.Bool("in-container", false, "inside a container only: listen on the container's own addresses, so its port can be published; publish it to 127.0.0.1 of the host and nowhere else")
	voiceModel := flag.String("voice-model", "", "the speech model file for whisper.cpp; with it, voice messages are turned into text on this machine (default: a ggml-*.bin file in the folder models of the data folder)")
	backupDir := flag.String("backup-dir", "", "the folder for the app's own nightly backups, which hold no key and no sign-in (default: the folder backups in the data folder)")
	restore := flag.String("restore", "", "put back the backup in this folder (or of this name in the backup folder) into a new or emptied data folder, and exit")
	version := flag.Bool("version", false, "print the version and exit")
	supervise := flag.Bool("supervise", false, "start the app and keep it running; with -source, the owner can apply the agent's changes to the app's code from the app, and a change that does not start is taken back")
	apnsKey := flag.String("apns-key", os.Getenv("SLACKOFF_APNS_KEY"), "your own APNs key (.p8) from your Apple developer account; with it, iPhones are told at once when something new waits (also SLACKOFF_APNS_KEY)")
	apnsKeyID := flag.String("apns-key-id", os.Getenv("SLACKOFF_APNS_KEY_ID"), "the ID of that APNs key (also SLACKOFF_APNS_KEY_ID)")
	apnsTeam := flag.String("apns-team", os.Getenv("SLACKOFF_APNS_TEAM"), "your Apple team ID (also SLACKOFF_APNS_TEAM)")
	apnsTopic := flag.String("apns-topic", envOr("SLACKOFF_APNS_TOPIC", "com.vossforge.slackoff"), "the bundle ID your iPhone app is signed with (also SLACKOFF_APNS_TOPIC)")
	fcmFile := flag.String("fcm-credentials", os.Getenv("SLACKOFF_FCM_CREDENTIALS"), "the service account key (.json) of your own Firebase project; with it, Android phones are told at once when something new waits (also SLACKOFF_FCM_CREDENTIALS)")
	var hosts hostList
	flag.Var(&hosts, "allow-host", "one more name the app answers to besides 127.0.0.1 and localhost, as NAME or NAME:PORT, for a private proxy such as tailscale serve; repeat it for more names (also SLACKOFF_ALLOW_HOST, separated by commas)")
	flag.Parse()
	for _, h := range strings.Split(os.Getenv("SLACKOFF_ALLOW_HOST"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}

	if *version {
		fmt.Println(app.Name, app.Version)
		return nil
	}
	if *supervise {
		dir, err := dataDir(*data)
		if err != nil {
			return err
		}
		return launch(dir, *addr)
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		return fmt.Errorf("the address %q should look like 127.0.0.1:7878", *addr)
	}
	loopback := host == "localhost"
	if ip := net.ParseIP(host); ip != nil {
		loopback = ip.IsLoopback()
	}
	switch {
	case *inContainer && !insideContainer():
		return errors.New("-in-container is for a container; on a machine itself the app listens on this machine only")
	case !*inContainer && !loopback:
		return errors.New("this version listens on this machine only (127.0.0.1 or localhost); reach it from other devices through a private network or an authenticated proxy")
	}

	static := web.Static()
	switch {
	case *webDir != "":
		static = os.DirFS(*webDir)
	case *sourceDir != "" && !*memory:
		// A change the agent makes to the pages shows on the next reload.
		if abs, err := filepath.Abs(*sourceDir); err == nil {
			static = web.FromSource(abs)
		}
	}

	senders, err := pushSenders(*apnsKey, *apnsKeyID, *apnsTeam, *apnsTopic, *fcmFile)
	if err != nil {
		return err
	}

	var srv *server.Server
	var applier *apply.Applier
	restart := make(chan struct{})
	var restartOnce sync.Once
	devicesFile := ""
	if *memory {
		if *resetLogin || *restore != "" {
			return errors.New("-memory keeps nothing to reset or restore")
		}
		demo, err := mock.New(mock.Options{})
		if err != nil {
			return err
		}
		srv = server.New(demo, static)
	} else {
		dir, err := dataDir(*data)
		if err != nil {
			return err
		}
		backups := *backupDir
		if backups == "" {
			backups = filepath.Join(dir, "backups")
		}
		if abs, err := filepath.Abs(backups); err == nil {
			backups = abs
		}
		if *restore != "" {
			repos, err := folder(*reposDir, "-repos")
			if err != nil {
				return err
			}
			return restoreBackup(*restore, backups, backup.Place{DataDir: dir, ReposDir: repos, TasksDir: filepath.Join(dir, "tasks")})
		}
		st, err := store.Open(filepath.Join(dir, "slackoff.db"))
		if err != nil {
			return err
		}
		defer st.Close()
		login := auth.New(st)
		devicesFile = filepath.Join(dir, "devices.json")
		if *resetLogin {
			if err := login.Reset(); err != nil {
				return errors.New("the login could not be reset")
			}
			if err := push.Forget(devicesFile); err != nil {
				return errors.New("the phones for notifications could not be forgotten")
			}
			fmt.Println("The passphrase is forgotten and every browser and phone is signed out. Your connections are kept. Start the app and choose a new passphrase.")
			return nil
		}

		rings := []vault.Keyring{vault.FileRing{Path: filepath.Join(dir, "master.key")}}
		if sys := vault.SystemRing(); sys != nil && !*keyFile {
			rings = append([]vault.Keyring{sys}, rings...)
		} else if sys != nil {
			rings = append(rings, sys) // still found if an earlier start chose it
		}
		v, place, err := vault.Unlock(st, rings...)
		if err != nil {
			return keyTrouble(place, err)
		}

		demo, err := mock.New(mock.Options{Path: filepath.Join(dir, "demo-state.json")})
		if err != nil {
			return err
		}
		work, err := runner.Home(dir)
		if err != nil {
			return err
		}
		source, err := ownCode(*sourceDir)
		if err != nil {
			return err
		}
		shelf, err := knowledge.Open(filepath.Join(dir, "knowledge"), knowledge.DefaultLimits)
		if err != nil {
			return err
		}
		repos, err := folder(*reposDir, "-repos")
		if err != nil {
			return err
		}
		switch {
		case *inContainer && repos != "" && !mountedHere(repos):
			// The image has an empty /repos; without a folder of the host
			// mounted there, copies made in it would be lost with the
			// container, and the app says the folder is missing.
			repos = ""
		case repos == "" && !*inContainer:
			if named, ok, _ := st.Meta(live.MetaReposDir); ok {
				if fi, err := os.Stat(named); err == nil && fi.IsDir() {
					repos = named
				}
			}
		}
		speech := *voiceModel
		if found, _ := filepath.Glob(filepath.Join(dir, "models", "ggml-*.bin")); speech == "" && len(found) > 0 {
			speech = found[0]
		}
		real, err := live.New(live.Options{Store: st, Vault: v, KeyPlace: place, Container: *inContainer, DiskFree: func() int { return live.DiskFreeGB(dir) },
			WorkDir: work, SourceDir: source, ReposDir: repos, TasksDir: filepath.Join(dir, "tasks"), CopiesDir: filepath.Join(dir, "repos"), Knowledge: shelf,
			Media: media.New(filepath.Join(dir, "attachments"), media.LocalTools(speech))})
		if err != nil {
			return err
		}
		own := backup.Wrap(real, backup.New(backup.Options{Store: st, DataDir: dir, ReposDir: repos,
			TasksDir: filepath.Join(dir, "tasks"), Dir: backups}))
		go own.Nightly(make(chan struct{}))
		go real.Night(make(chan struct{})) // the overnight work, in the quiet hours
		sw, err := mode.New(demo, own, st)
		if err != nil {
			return err
		}
		srv = server.New(sw, static)
		srv.Protect(login, sw)
		srv.Knowledge(real, shelf.MaxUpload())
		srv.Attachments(real)
		if source != "" && os.Getenv(apply.SupervisedEnv) == "1" {
			applier = &apply.Applier{Source: source, Dir: filepath.Join(dir, "bin"), Cache: filepath.Join(dir, "cache", "go"),
				Restart: func() { restartOnce.Do(func() { close(restart) }) }}
			srv.Apply(applier)
			go applier.Watch(make(chan struct{}), 10*time.Second)
		}
	}
	devices, err := push.OpenDevices(devicesFile)
	if err != nil {
		return err
	}
	srv.Notify(devices, push.NewNotifier(devices, senders))
	if err := srv.AllowHosts(hosts); err != nil {
		return err
	}
	go srv.Watch(make(chan struct{}))

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("the address %s is already in use; stop the other program or choose another with -addr", *addr)
	}
	if *inContainer {
		// The address inside the container means nothing to a browser outside it.
		// compose.yaml passes the host port it publishes to, when it knows it.
		published := "7878"
		if p := os.Getenv("SLACKOFF_PORT"); p != "" {
			published = p
		}
		fmt.Printf("%s %s is running in a container.\nOpen the address its port is published at, for example http://127.0.0.1:%s.\n", app.Name, app.Version, published)
	} else {
		fmt.Printf("%s %s is running.\nOpen http://%s in your browser. Press Ctrl+C to stop.\n", app.Name, app.Version, ln.Addr())
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-restart
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if hs.Shutdown(ctx) != nil {
			hs.Close() // the event streams do not end by themselves
		}
	}()
	err = hs.Serve(ln)
	select {
	case <-restart:
		return errRestart
	default:
		return err
	}
}

// errRestart ends the program so that its launcher starts it again.
var errRestart = errors.New("restart")

// dataDir finds and makes the folder for the app's own files.
func dataDir(dir string) (string, error) {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", errors.New("no private folder was found for the app's files; name one with -data")
		}
		dir = filepath.Join(base, strings.ToLower(app.Name))
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs // agents and git are started in other folders: nothing may depend on this one
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("the data folder could not be created: %s", filepath.Base(dir))
	}
	return dir, nil
}

// launch runs the app as a child with the same arguments, less -supervise,
// and starts it again when it asks to; see package apply.
func launch(dir, addr string) error {
	self, err := os.Executable()
	if err != nil {
		return errors.New("the app could not find its own program")
	}
	var args []string
	for _, a := range os.Args[1:] {
		if a == "-supervise" || a == "--supervise" || a == "-supervise=true" || a == "--supervise=true" {
			continue
		}
		args = append(args, a)
	}
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	l := &apply.Launcher{Dir: filepath.Join(dir, "bin"), Image: self, Args: args, Health: apply.HealthAddress(addr),
		Signals: signals, Stdout: os.Stdout, Stderr: os.Stderr,
		Log: func(s string) { fmt.Fprintln(os.Stderr, strings.ToLower(app.Name)+": "+s) }}
	os.Exit(l.Run())
	return nil
}

// hostList is a flag that may be given more than once.
type hostList []string

func (l *hostList) String() string { return strings.Join(*l, ",") }

func (l *hostList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// insideContainer says whether the program runs in a container, by the
// marker files the container runtimes leave.
func insideContainer() bool {
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

// mountedHere says whether a folder is a mount point of its own, as Linux
// lists them in /proc/self/mountinfo. Where that cannot be read, it says
// yes: better no warning than a wrong one.
func mountedHere(dir string) bool {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return true
	}
	return mountPoint(string(data), dir)
}

// mountPoint says whether mountinfo lists dir as a mount point (the fifth
// field; a space in it is written \040).
func mountPoint(mountinfo, dir string) bool {
	dir = filepath.Clean(dir)
	for _, line := range strings.Split(mountinfo, "\n") {
		if f := strings.Fields(line); len(f) > 4 && strings.ReplaceAll(f[4], `\040`, " ") == dir {
			return true
		}
	}
	return false
}

// ownCode checks the folder named with -source: it must be a repository, so
// that every change the agent makes there is a commit the owner can read
// and undo.
func ownCode(dir string) (string, error) {
	abs, err := folder(dir, "-source")
	if err != nil || abs == "" {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(abs, ".git")); err != nil {
		return "", errors.New("the folder named with -source is not a git repository; the agent saves its changes as commits there, so it needs one")
	}
	return abs, nil
}

// restoreBackup puts a backup back and says what the owner does next.
func restoreBackup(name, backups string, to backup.Place) error {
	from := name
	if _, err := os.Stat(filepath.Join(from, "manifest.json")); err != nil && !strings.ContainsRune(name, filepath.Separator) {
		from = filepath.Join(backups, name)
	}
	notes, err := backup.Restore(from, to)
	if err != nil {
		return err
	}
	fmt.Println("The backup is back in", to.DataDir+".")
	for _, n := range notes {
		fmt.Println("-", n)
	}
	fmt.Println("It held no secrets: start the app, choose a passphrase, connect the code hosts again with new tokens, and sign the agent in again if it asks.")
	return nil
}

// folder returns the full path of a folder named with a flag, or nothing
// when none was named. A folder that is not there stops the start.
func folder(dir, flagName string) (string, error) {
	if dir == "" {
		return "", nil
	}
	abs, err := filepath.Abs(dir)
	if err == nil {
		var info os.FileInfo
		if info, err = os.Stat(abs); err == nil && !info.IsDir() {
			err = errors.New("not a folder")
		}
	}
	if err != nil {
		return "", fmt.Errorf("the folder named with %s could not be found", flagName)
	}
	return abs, nil
}

// keyTrouble explains a start that stopped because of the key. Nothing has
// been changed when it is shown.
func keyTrouble(place string, err error) error {
	switch {
	case errors.Is(err, vault.ErrWrongKey):
		return errors.New("the key that was found is not the one your saved sign-ins were protected with; nothing was changed. Put the original key back, or start with an empty data folder (-data)")
	case place == vault.PlaceKeychain:
		return errors.New("the key that protects your saved sign-ins is kept in the system keychain, which did not give it out (is the keychain unlocked?); nothing was changed")
	case place == vault.PlaceFile:
		return errors.New("the key that protects your saved sign-ins is kept in the file master.key in the data folder, which could not be read; nothing was changed")
	}
	return fmt.Errorf("no place was found to keep the key that protects saved sign-ins: %v", err)
}

// pushSenders builds what sends notifications through Apple and Google with
// the developer's own keys. Without them nothing is sent anywhere, and the
// phones ask the app by themselves every so often.
func pushSenders(apnsKey, apnsKeyID, apnsTeam, apnsTopic, fcmFile string) (map[string]push.Sender, error) {
	senders := map[string]push.Sender{}
	switch {
	case apnsKey != "":
		a, err := push.LoadAPNs(apnsKey, apnsKeyID, apnsTeam, apnsTopic)
		if err != nil {
			return nil, err
		}
		senders[push.IOS] = a
	case apnsKeyID != "" || apnsTeam != "":
		return nil, errors.New("-apns-key-id and -apns-team go with -apns-key, the .p8 file")
	}
	if fcmFile != "" {
		f, err := push.LoadFCM(fcmFile)
		if err != nil {
			return nil, err
		}
		senders[push.Android] = f
	}
	return senders, nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
