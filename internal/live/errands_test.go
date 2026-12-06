// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vossforge/slackoff/internal/action"
	"github.com/vossforge/slackoff/internal/model"
	"github.com/vossforge/slackoff/internal/runner"
)

type reply = func(context.Context, runner.Request, func(string)) (runner.Result, error)

// held is an answer that comes only when it is let go, or is stopped.
func held(answer, session string) (reply, chan struct{}, func()) {
	started, release := make(chan struct{}), make(chan struct{})
	return func(ctx context.Context, _ runner.Request, step func(string)) (runner.Result, error) {
		step("Counting")
		close(started)
		select {
		case <-release:
			return runner.Result{Answer: answer, Session: session, Tokens: 10}, nil
		case <-ctx.Done():
			return runner.Result{Session: session}, context.Canceled
		}
	}, started, func() { close(release) }
}

const handsOver = "I am counting them.\n\n## In the background\nCount the tests\nCount the test functions in every package and report one number per package."

// until waits for something that happens in the background.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

func spoken(c model.Conversation) string {
	var b strings.Builder
	for _, turn := range c.Turns {
		b.WriteString(turn.Role + ": " + turn.Text + "\n")
	}
	return b.String()
}

func TestLongWorkGoesToTheBackgroundAndTheChatStaysFree(t *testing.T) {
	f, agent := talking(t)
	counting, started, release := held("Twelve in shop, three in tax.", "w-1")
	agent.answers = append(agent.answers, says(runner.Result{Answer: handsOver, Session: "s-1"}, nil), counting)
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "How many tests do we have?"}); err != nil {
		t.Fatal(err)
	}
	<-started

	// The chat is free while the work runs: it says what was started and is not "working".
	c, _ := f.Conversation("general")
	if c.State != model.ConvDone || len(c.Turns) != 2 || c.Turns[1].Text != "I am counting them." {
		t.Fatalf("while the work runs: %+v", c)
	}
	if len(c.Background) != 1 || c.Background[0].About != "Count the tests" || c.Background[0].Text != "Counting" || c.Background[0].ID != "general#bg1" {
		t.Errorf("the work in the background: %+v", c.Background)
	}
	if got := f.Facts().Assistant.Agents; len(got) != 1 || got[0].About != "Count the tests" || got[0].Place == nil || got[0].Place.Kind != "assistant" {
		t.Errorf("working now: %+v", got)
	}
	work := agent.requests()[1]
	if work.Session != "" || work.Access != runner.ReadOnly || !strings.HasPrefix(work.Prompt, "Count the tests\nCount the test functions") || !strings.Contains(work.Rules, "You work in the background") {
		t.Errorf("the background agent was asked with %+v", work)
	}

	// The owner goes on talking and is answered at once, in the same conversation of the agent.
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "And what is for lunch?"}); err != nil {
		t.Fatal(err)
	}
	until(t, "the second answer", func() bool { c, _ := f.Conversation("general"); return len(c.Turns) == 4 })
	if next := agent.requests()[2]; next.Session != "s-1" || next.Prompt != "And what is for lunch?" {
		t.Errorf("the next message: %+v", next)
	}

	// The result arrives as a message of its own, and the talking agent is told once.
	release()
	c = settled(t, f, "general")
	if len(c.Turns) != 6 || c.Turns[4].Role != "event" || c.Turns[4].Text != "Finished in the background: Count the tests" || c.Turns[5].Role != "assistant" || c.Turns[5].Text != "Twelve in shop, three in tax." || len(c.Background) != 0 {
		t.Fatalf("after the work:\n%s", spoken(c))
	}
	ask(t, f, action.Action{Text: "Thanks."})
	if told := agent.requests()[3].Prompt; !strings.HasPrefix(told, "Since your last answer") || !strings.Contains(told, "“Count the tests” finished") || !strings.Contains(told, "Twelve in shop") || !strings.HasSuffix(told, "Thanks.") {
		t.Errorf("the talking agent was told: %q", told)
	}
	ask(t, f, action.Action{Text: "Bye."})
	if again := agent.requests()[4].Prompt; again != "Bye." {
		t.Errorf("the same news twice: %q", again)
	}
}

func TestMessagesWrittenWhileAnAnswerComesAreAnsweredTogether(t *testing.T) {
	f, agent := talking(t)
	first, started, release := held("Soup.", "s-1")
	agent.answers = append(agent.answers, first)
	for i, text := range []string{"What is for lunch?", "And for dinner?", "And who cooks?"} {
		if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: text}); err != nil {
			t.Fatalf("message %d: %v", i+1, err)
		}
		if i == 0 {
			<-started
		}
	}
	release()
	c := settled(t, f, "general")
	if got := spoken(c); got != "owner: What is for lunch?\nowner: And for dinner?\nowner: And who cooks?\nassistant: Soup.\nassistant: Done.\n" {
		t.Errorf("the chat:\n%s", got)
	}
	if asked := agent.requests(); len(asked) != 2 || asked[1].Prompt != "And for dinner?\n\nAnd who cooks?" || asked[1].Session != "s-1" {
		t.Errorf("the requests: %+v", asked)
	}
}

func TestAnAnswerThatTakesLongGoesOnInTheBackground(t *testing.T) {
	f, agent := talking(t)
	f.o.Patience = 20 * time.Millisecond
	slow, started, release := held("Soup, it took a while to find the menu.", "s-1")
	agent.answers = append(agent.answers, slow, says(runner.Result{Answer: "Fish.", Session: "s-2"}, nil))
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "What is for lunch?"}); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "And for dinner?"}); err != nil {
		t.Fatal(err)
	}

	// The new message is answered although the first answer is still being written.
	until(t, "the answer to the second message", func() bool {
		c, _ := f.Conversation("general")
		return strings.HasSuffix(spoken(c), "assistant: Fish.\n")
	})
	c, _ := f.Conversation("general")
	if got := spoken(c); got != "owner: What is for lunch?\nowner: And for dinner?\nevent: This takes longer, so it goes on in the background: What is for lunch?\nassistant: Fish.\n" {
		t.Fatalf("the chat:\n%s", got)
	}
	if len(c.Background) != 1 || c.Background[0].About != "What is for lunch?" || c.State != model.ConvDone {
		t.Errorf("the first answer is not shown as work in the background: %+v", c)
	}
	// It starts a conversation of its own, from a summary and the note about what runs.
	if next := agent.requests()[1]; next.Session != "" || !strings.Contains(next.Prompt, "was still being written when the owner wrote again") || !strings.Contains(next.Prompt, "Owner: What is for lunch?") || !strings.HasSuffix(next.Prompt, "And for dinner?") {
		t.Errorf("the new conversation was asked with %+v", next)
	}

	release()
	c = settled(t, f, "general")
	if got := spoken(c); !strings.HasSuffix(got, "event: Finished in the background: What is for lunch?\nassistant: Soup, it took a while to find the menu.\n") {
		t.Errorf("the first answer did not arrive:\n%s", got)
	}
	ask(t, f, action.Action{Text: "Thanks."})
	if last := agent.requests()[2]; last.Session != "s-2" || !strings.Contains(last.Prompt, "Soup, it took a while") {
		t.Errorf("the conversation after it: %+v", last)
	}
}

func TestWorkInTheBackgroundIsStoppedByItsOwnButton(t *testing.T) {
	f, agent := talking(t)
	counting, started, _ := held("never", "w-1")
	agent.answers = append(agent.answers, says(runner.Result{Answer: handsOver, Session: "s-1"}, nil), counting)
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "How many tests do we have?"}); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := f.do(t, action.Action{Type: "assistant.stop", ID: "general#bg1"}); err != nil {
		t.Fatal(err)
	}
	c := settled(t, f, "general")
	if got := spoken(c); !strings.HasSuffix(got, "event: Stopped in the background: Count the tests\n") || len(c.Background) != 0 {
		t.Errorf("after stopping it:\n%s", got)
	}
	ask(t, f, action.Action{Text: "Never mind."})
	if told := agent.requests()[2].Prompt; !strings.Contains(told, "was stopped before it finished") {
		t.Errorf("the talking agent was not told: %q", told)
	}
}

func TestANewChatWantsNoResultsOfTheOldOne(t *testing.T) {
	f, agent := talking(t)
	counting, started, release := held("Twelve.", "w-1")
	agent.answers = append(agent.answers, says(runner.Result{Answer: handsOver, Session: "s-1"}, nil), counting)
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "How many tests do we have?"}); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := f.do(t, action.Action{Type: "conversation.new", Scope: "general"}); err != nil {
		t.Fatal(err)
	}
	release()
	c := settled(t, f, "general")
	if len(c.Turns) != 0 || len(c.Background) != 0 {
		t.Errorf("the new chat got something of the old one: %+v", c)
	}
	ask(t, f, action.Action{Text: "Hello."})
	if fresh := agent.requests()[2]; fresh.Prompt != "Hello." || fresh.Session != "" {
		t.Errorf("the new chat was asked with %+v", fresh)
	}
}

func TestOnlyOneBackgroundAgentChangesAFolderAtATime(t *testing.T) {
	f, agent := talking(t)
	f.o.SourceDir = t.TempDir()
	rounder, started, release := held("Rounder now.", "w-1")
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "Started.\n\n## In the background\nRounder buttons\nGive every button a radius of 8px.", Session: "s-1"}, nil), rounder,
		says(runner.Result{Answer: "Started that too.\n\n## In the background\nA darker header\nMake the header one step darker.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "Darker now.", Session: "w-2"}, nil))
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: "Make the buttons rounder."}); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: "And the header darker."}); err != nil {
		t.Fatal(err)
	}
	until(t, "the second piece of work is handed over", func() bool { c, _ := f.Conversation("app"); return len(c.Background) == 2 })
	c, _ := f.Conversation("app")
	if c.Background[1].About != "A darker header" || c.Background[1].Text != "Waits for a free agent" || len(agent.requests()) != 3 {
		t.Fatalf("two agents would change the same folder: %+v, %d requests", c.Background, len(agent.requests()))
	}
	release()
	c = settled(t, f, "app")
	if got := spoken(c); !strings.HasSuffix(got, "event: Finished in the background: Rounder buttons\nassistant: Rounder now.\nevent: Finished in the background: A darker header\nassistant: Darker now.\n") {
		t.Errorf("the chat:\n%s", got)
	}
	if last := agent.requests()[3]; last.Access != runner.Write || !strings.HasPrefix(last.Prompt, "A darker header") {
		t.Errorf("the second change: %+v", last)
	}
}

func TestWorkInterruptedByARestartStartsAgainOnce(t *testing.T) {
	f, agent := talking(t)
	counting, started, _ := held("never", "w-1")
	recounting, restarted, _ := held("never", "w-2")
	agent.answers = append(agent.answers, says(runner.Result{Answer: handsOver, Session: "s-1"}, nil), counting, recounting)
	if err := f.do(t, action.Action{Type: "ask", Scope: "general", Text: "How many tests do we have?"}); err != nil {
		t.Fatal(err)
	}
	<-started
	// The app starts anew on the same data (pressing Apply does that); the agent of before is gone.
	again, err := New(f.o)
	if err != nil {
		t.Fatal(err)
	}
	<-restarted
	c, _ := again.Conversation("general")
	if got := spoken(c); !strings.HasSuffix(got, "event: The app was restarted while the assistant worked in the background on “Count the tests”. It starts again.\n") ||
		len(c.Background) != 1 || c.Background[0].About != "Count the tests" || c.Background[0].ID == "general#bg1" {
		t.Errorf("after the restart:\n%s\n%+v", got, c.Background)
	}
	resumed := agent.requests()[2]
	if !strings.HasPrefix(resumed.Prompt, "Count the tests\nCount the test functions") || !strings.Contains(resumed.Prompt, "started again now") ||
		!strings.Contains(resumed.Rules, "You work in the background") || resumed.Session != "" {
		t.Errorf("started again with %+v", resumed)
	}

	// Under way at a second restart too, it is said to be lost and not started a third time.
	third, err := New(f.o)
	if err != nil {
		t.Fatal(err)
	}
	c, _ = third.Conversation("general")
	if got := spoken(c); !strings.HasSuffix(got, "event: The app was restarted while the assistant worked in the background on “Count the tests”. Ask for it again.\n") || len(c.Background) != 0 {
		t.Errorf("after the second restart:\n%s", got)
	}
	if fourth, _ := New(f.o); fourth != nil {
		if c2, _ := fourth.Conversation("general"); len(c2.Turns) != len(c.Turns) {
			t.Error("the loss was said twice")
		}
	}
	if n := len(agent.requests()); n != 3 {
		t.Errorf("%d requests: the work was started more than twice", n)
	}
	_, _ = again.Do(action.Action{Type: "assistant.stop"})
	f.do(t, action.Action{Type: "assistant.stop"})
}

func TestWorkThatWentOnByItselfIsLostInARestart(t *testing.T) {
	f, _ := talking(t)
	f.noteErrand("general#bg4", "general", "The earlier answer")
	again, err := New(f.o)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := again.Conversation("general")
	if got := spoken(c); !strings.HasSuffix(got, "event: The app was restarted while the assistant worked in the background on “The earlier answer”. Ask for it again.\n") {
		t.Errorf("after the restart:\n%s", got)
	}
}

func TestWhatTheTalkingAgentHandsOver(t *testing.T) {
	for _, c := range []struct{ answer, shown, title, brief string }{
		{"Soup.", "Soup.", "", ""},
		{handsOver, "I am counting them.", "Count the tests", "Count the tests\nCount the test functions in every package and report one number per package."},
		{"## In the background:\n**Find the slow query.**\n\n## Where\nIn the logs.", "Started in the background: Find the slow query.", "Find the slow query", "**Find the slow query.**\n\n## Where\nIn the logs."},
		{"I would start it.\n\n## In the background\n", "I would start it.\n\n## In the background\n", "", ""},
	} {
		shown, title, brief, ok := handedOver(c.answer)
		if shown != c.shown || title != c.title || brief != c.brief || ok != (c.brief != "") {
			t.Errorf("handedOver(%q) = %q, %q, %q, %v", c.answer, shown, title, brief, ok)
		}
	}
}

func TestAChangeToTheAppGoesToTheStrongestModelWithTheConversation(t *testing.T) {
	f, agent := talking(t)
	f.o.SourceDir = t.TempDir()
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "Started.\n\n## In the background\nSheets in Finance\nRead the linked sheet in the Finance tab.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "The Finance tab reads the sheet now. Press Apply.", Session: "w-1"}, nil))
	asked := "Добавь во вкладку Финансы чтение гугл-таблицы по ссылке, колонки дата и сумма"
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: asked}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, "app")
	talk, work := agent.requests()[0], agent.requests()[1]
	if talk.Model != "sonnet" {
		t.Errorf("the talking agent should answer fast: %q", talk.Model)
	}
	if work.Model != "fable" || work.Effort != "high" || work.Access != runner.Write {
		t.Errorf("the change was made with %q at %q", work.Model, work.Effort)
	}
	if !strings.HasPrefix(work.Prompt, "Sheets in Finance") || !strings.Contains(work.Prompt, "## The conversation this work came from") || !strings.Contains(work.Prompt, "Owner: "+asked) {
		t.Errorf("the background agent did not see the conversation:\n%s", work.Prompt)
	}

	// The owner's own model is kept.
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "Started.\n\n## In the background\nA darker header\nMake the header darker.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "Darker.", Session: "w-2"}, nil))
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: "Make the header darker.", Model: "sonnet"}); err != nil {
		t.Fatal(err)
	}
	settled(t, f, "app")
	if got := agent.requests()[3]; got.Model != "sonnet" {
		t.Errorf("the owner's model became %q", got.Model)
	}
}

func TestAskingAgainAfterANonResultGetsAStrongerModel(t *testing.T) {
	f, agent := talking(t)
	f.o.SourceDir = t.TempDir()
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "Sign-in needed: the app's settings endpoint only accepts the change from a signed-in owner.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "Looking again.", Session: "s-1"}, nil))
	for _, text := range []string{"Добавь парсинг гугл таблиц во вкладку Финансы", "Ну так сделай это"} {
		if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: text}); err != nil {
			t.Fatal(err)
		}
		settled(t, f, "app")
	}
	if got := models(agent.requests()); len(got) != 2 || got[0] != "sonnet" || got[1] != "fable" {
		t.Errorf("asked again after a non-result with %q", got)
	}
}

func TestWhatTheOwnerGaveIsFoundWordForWord(t *testing.T) {
	got := givenFacts([]string{
		"Таблица тут: https://docs.google.com/spreadsheets/d/1AbC_x-9/edit#gid=0, вкладка «OE review».",
		"See SO-142 and the sheet https://docs.google.com/spreadsheets/d/1AbC_x-9/edit#gid=0 again.",
		`Call the button "Update from sheet". "This is a long sentence in quotes that is not a name of anything at all, really."`,
	})
	want := []string{"https://docs.google.com/spreadsheets/d/1AbC_x-9/edit#gid=0", "“OE review”", "SO-142", "“Update from sheet”"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("found %q, want %q", got, want)
	}
	if givenFacts([]string{"Make the buttons rounder."}) != nil {
		t.Error("facts in a request without any")
	}
}

func TestTheBuilderGetsWhatTheOwnerGaveEarlier(t *testing.T) {
	f, agent := talking(t)
	f.o.SourceDir = t.TempDir()
	sheet := "https://docs.google.com/spreadsheets/d/1AbC_x-9/edit"
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "I see the sheet.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "Started.\n\n## In the background\nSheet in OE review\nPull the sheet into the OE review tab.", Session: "s-1"}, nil),
		says(runner.Result{Answer: "Done. Press Apply.", Session: "w-1"}, nil))
	for _, text := range []string{"Вот таблица для вкладки «OE review»: " + sheet, "Подтягивай её автоматически"} {
		if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: text}); err != nil {
			t.Fatal(err)
		}
		settled(t, f, "app")
	}
	work := agent.requests()[2]
	if !strings.Contains(work.Prompt, "## What the owner gave in the conversation") || !strings.Contains(work.Prompt, "- "+sheet+"\n") || !strings.Contains(work.Prompt, "“OE review”") {
		t.Errorf("the builder was not given the sheet:\n%s", work.Prompt)
	}
}

func TestAValueTheOwnerGaveIsSetFromTheFileAChangeLeaves(t *testing.T) {
	f, agent := talking(t)
	f.o.SourceDir = t.TempDir()
	file := filepath.Join(f.o.SourceDir, SourceSettings)
	// The change leaves a value for a setting the running app knows: it is set when the change ends.
	agent.answers = append(agent.answers,
		says(runner.Result{Answer: "Started.\n\n## In the background\nDark\nUse the dark theme.", Session: "s-1"}, nil),
		func(context.Context, runner.Request, func(string)) (runner.Result, error) {
			return runner.Result{Answer: "Done.", Session: "w-1"}, os.WriteFile(file, []byte(`{"settings":{"theme":"dark"}}`), 0o600)
		})
	if err := f.do(t, action.Action{Type: "ask", Scope: "app", Text: "Сделай тёмную тему, ты знаешь какую"}); err != nil {
		t.Fatal(err)
	}
	c := settled(t, f, "app")
	until(t, "the setting is made", func() bool { return f.settings().Theme == "dark" })
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("the file is kept after its values were set")
	}
	c, _ = f.Conversation("app")
	if got := spoken(c); !strings.Contains(got, "event: Set from the conversation: theme.\n") {
		t.Errorf("the chat:\n%s", got)
	}

	// A setting the change adds is not known before Apply: the file waits for the next start.
	os.WriteFile(file, []byte(`{"settings":{"oeSheet":"https://docs.google.com/spreadsheets/d/1"}}`), 0o600)
	f.settingsFromSource(false)
	if _, err := os.Stat(file); err != nil {
		t.Error("a value for a setting of the change was dropped before Apply")
	}
	// At the start the app does not know it either: the file is dropped and that is said, once.
	again, err := New(f.o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("a file that cannot be used is read at every start")
	}
	c, _ = again.Conversation("app")
	if got := spoken(c); !strings.Contains(got, "event: The settings the change left were not used: unknown setting: \"oeSheet\".\n") {
		t.Errorf("the chat:\n%s", got)
	}
}
