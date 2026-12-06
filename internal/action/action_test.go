// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package action

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func body(t *testing.T, v map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestShapeErrors(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"not json":           {`{"type":`, "not valid JSON"},
		"an array":           {`[1,2]`, "must be a JSON object"},
		"a string":           {`"task.start"`, "must be a JSON object"},
		"unknown type":       {`{"type":"rm -rf"}`, "unknown action"},
		"no type":            {`{}`, "unknown action"},
		"wrong field type":   {`{"type":"task.start","task":5}`, "wrong type"},
		"missing field":      {`{"type":"task.start"}`, `"task" is missing`},
		"blank field":        {`{"type":"task.message","task":"T-1","text":"   "}`, `"text" is missing`},
		"unknown model":      {`{"type":"task.start","task":"T-1","model":"gpt"}`, "unknown model"},
		"unknown effort":     {`{"type":"task.start","task":"T-1","effort":"extreme"}`, "unknown effort"},
		"wrong verdict":      {`{"type":"review.submit","id":"r","verdict":"maybe"}`, "approves or requests changes"},
		"wrong mark":         {`{"type":"error.mark","id":"e","mark":"ignored"}`, "unknown mark"},
		"wrong side":         {`{"type":"note.add","pr":"p","file":"f","text":"x","side":"left"}`, "new or old"},
		"long task title":    {`{"type":"chat.task","id":"c","text":"` + strings.Repeat("x", MaxTitle+1) + `"}`, "too long"},
		"unknown document":   {`{"type":"document.write","scope":"p","mode":"novel"}`, "unknown kind"},
		"document of what":   {`{"type":"document.write","scope":"p","mode":"other","text":" "}`, "what the document should be about"},
		"unknown reaction":   {`{"type":"chat.react","id":"c","text":"💩"}`, "unknown reaction"},
		"review side":        {`{"type":"review.comment","id":"r","file":"f","text":"x","side":"left"}`, "new or old"},
		"wrong ask scope":    {`{"type":"ask","scope":"task:T-1","text":"hi"}`, "general conversation"},
		"skill elsewhere":    {`{"type":"ask","scope":"app","skill":"meeting","text":"hi"}`, "a skill is used in the general conversation"},
		"skill as a path":    {`{"type":"ask","scope":"general","skill":"../rules/always","text":"hi"}`, "unknown skill"},
		"snooze zero":        {`{"type":"question.snooze","id":"q","days":0}`, "more than 0"},
		"snooze negative":    {`{"type":"question.snooze","id":"q","days":-1}`, "more than 0"},
		"close without why":  {`{"type":"pr.close","pr":"lantern/api#405","text":"  "}`, `"text" is missing`},
		"snooze over a year": {`{"type":"question.snooze","id":"q","days":366}`, "at most 365"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(c.body))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %v, want it to contain %q", err, c.want)
			}
		})
	}
}

func TestUnknownExtraFieldsAreIgnored(t *testing.T) {
	a, err := Parse([]byte(`{"type":"task.start","task":"T-1","surprise":{"a":1}}`))
	if err != nil || a.Task != "T-1" {
		t.Fatalf("a=%+v err=%v", a, err)
	}
}

func TestSnoozeBounds(t *testing.T) {
	for _, days := range []float64{0.5, 1, 365} {
		if _, err := Parse(body(t, map[string]any{"type": "question.snooze", "id": "q", "days": days})); err != nil {
			t.Fatalf("%v days: %v", days, err)
		}
	}
}

func TestEveryModelAndEffortOfThePickerIsAccepted(t *testing.T) {
	for _, m := range []string{"", "auto", "opus", "fable", "sonnet", "haiku", "codex"} {
		for _, e := range []string{"", "auto", "low", "medium", "high", "xhigh", "max"} {
			if _, err := Parse(body(t, map[string]any{"type": "task.start", "task": "T-1", "model": m, "effort": e})); err != nil {
				t.Fatalf("model %q effort %q: %v", m, e, err)
			}
		}
	}
}

func TestModelIsDroppedWhereThereIsNoPicker(t *testing.T) {
	a, err := Parse([]byte(`{"type":"note.add","pr":"p","file":"f","text":"x","model":"nonsense"}`))
	if err != nil || a.Model != "" {
		t.Fatalf("model=%q err=%v: line notes always run on automatic", a.Model, err)
	}
}

func TestTextLimits(t *testing.T) {
	long := func(n int) string { return strings.Repeat("é", n) } // multi-byte: limits count characters
	cases := []struct {
		name    string
		action  map[string]any
		wantLen int  // length of the text after parsing
		refused bool // or the action is refused
	}{
		{name: "a chat message is cut to 4,000", action: map[string]any{"type": "task.message", "task": "T", "text": long(4_500)}, wantLen: 4_000},
		{name: "a long chat message is cut, not refused", action: map[string]any{"type": "task.message", "task": "T", "text": long(50_000)}, wantLen: 4_000},
		{name: "a page question is cut to 4,000", action: map[string]any{"type": "ask", "scope": "general", "text": long(4_001)}, wantLen: 4_000},
		{name: "a review question is cut to 4,000", action: map[string]any{"type": "review.ask", "id": "r", "text": long(9_000)}, wantLen: 4_000},
		{name: "a line note is cut to 5,000", action: map[string]any{"type": "note.add", "pr": "p", "file": "f", "text": long(5_100)}, wantLen: 5_000},
		{name: "a short line note is kept", action: map[string]any{"type": "note.add", "pr": "p", "file": "f", "text": long(4_999)}, wantLen: 4_999},
		{name: "a reviewer reply is cut to 20,000", action: map[string]any{"type": "thread.publish", "id": "t", "text": long(20_500)}, wantLen: 20_000},
		{name: "reviewer names up to 300", action: map[string]any{"type": "pr.addReviewers", "pr": "p", "text": long(300)}, wantLen: 300},
		{name: "reviewer names over 300 are refused", action: map[string]any{"type": "pr.addReviewers", "pr": "p", "text": long(301)}, refused: true},
		{name: "a close reason over 2,000 is refused", action: map[string]any{"type": "pr.close", "pr": "p", "text": long(2_001)}, refused: true},
		{name: "a close reason of 2,000 passes", action: map[string]any{"type": "pr.close", "pr": "p", "text": long(2_000)}, wantLen: 2_000},
		{name: "any other text over 10,000 is refused", action: map[string]any{"type": "review.submit", "id": "r", "verdict": "changes", "text": long(10_001)}, refused: true},
		{name: "other text of exactly 10,000 passes", action: map[string]any{"type": "review.submit", "id": "r", "verdict": "changes", "text": long(10_000)}, wantLen: 10_000},
		{name: "an identifier over 10,000 is refused", action: map[string]any{"type": "task.start", "task": long(10_001)}, refused: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := Parse(body(t, c.action))
			if c.refused {
				if err == nil {
					t.Fatal("accepted, want refused")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := utf8.RuneCountInString(a.Text); got != c.wantLen {
				t.Fatalf("text length = %d, want %d", got, c.wantLen)
			}
		})
	}
}

func TestAnswerIsCutTo4000(t *testing.T) {
	a, err := Parse(body(t, map[string]any{"type": "question.answer", "id": "q", "answer": strings.Repeat("a", 4_100)}))
	if err != nil || len(a.Answer) != 4_000 {
		t.Fatalf("len=%d err=%v", len(a.Answer), err)
	}
}

func TestBodyLimit(t *testing.T) {
	ok := `{"type":"task.message","task":"T","text":"` + strings.Repeat("a", MaxBody-60) + `"}`
	if _, err := Parse([]byte(ok)); err != nil {
		t.Fatalf("a body under the limit: %v", err)
	}
	tooBig := `{"type":"task.message","task":"T","text":"` + strings.Repeat("a", MaxBody) + `"}`
	if _, err := Parse([]byte(tooBig)); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want too large", err)
	}
}

func TestSettingsPatch(t *testing.T) {
	p, err := ParseSettings([]byte(`{"type":"settings.update","settings":{"theme":"dark","favourites":["a","b"]}}`))
	if err != nil || *p.Theme != "dark" || len(*p.Favourites) != 2 || p.TaskOrder != nil {
		t.Fatalf("p=%+v err=%v", p, err)
	}
	many := make([]string, MaxListEntries+1)
	tooMany, _ := json.Marshal(map[string]any{"settings": map[string]any{"taskOrder": many}})
	atLimit, _ := json.Marshal(map[string]any{"settings": map[string]any{"taskOrder": many[:MaxListEntries]}})
	if _, err := ParseSettings(atLimit); err != nil {
		t.Fatalf("2,000 entries: %v", err)
	}
	bad := map[string]string{
		"unknown key":      `{"settings":{"theme":"dark","admin":true}}`,
		"unknown theme":    `{"settings":{"theme":"pink"}}`,
		"wrong type":       `{"settings":{"favourites":"all"}}`,
		"no settings":      `{"type":"settings.update"}`,
		"too many entries": string(tooMany),
	}
	for name, b := range bad {
		if _, err := ParseSettings([]byte(b)); err == nil {
			t.Errorf("%s: accepted, want refused", name)
		}
	}
}

func TestSettingsActionCarriesTheValidatedPatch(t *testing.T) {
	a, err := Parse([]byte(`{"type":"settings.update","settings":{"theme":"light"}}`))
	if err != nil || a.Settings == nil || *a.Settings.Theme != "light" {
		t.Fatalf("a=%+v err=%v", a, err)
	}
	if _, err := Parse([]byte(`{"type":"settings.update","settings":{"root":true}}`)); err == nil {
		t.Fatal("an unknown setting was accepted")
	}
}

func TestModeSetupAndIntegrationActions(t *testing.T) {
	token := strings.Repeat("a", 40)
	ok := []string{
		`{"type":"mode.set","mode":"demo"}`,
		`{"type":"mode.set","mode":"real"}`,
		`{"type":"setup.engine","id":"codex"}`,
		`{"type":"setup.finish"}`,
		`{"type":"integration.connect","id":"github","secret":"` + token + `"}`,
		`{"type":"integration.connect","id":"github","secret":"  ` + token + `\n"}`,
		`{"type":"integration.disconnect","id":"github"}`,
		`{"type":"integration.check"}`,
		`{"type":"settings.update","settings":{"tracker":"github","alertSources":[{"kind":"chat","place":"  #alerts "}]}}`,
		`{"type":"settings.update","settings":{"tracker":"youtrack","trackerEvery":-1,"trackerConnector":"yt"}}`,
		`{"type":"settings.update","settings":{"trackerEvery":30,"trackerStages":{"kind":"jira","rules":[{"state":"Waiting for QA","stage":5}]}}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"sentry","place":"Acme/backend"},{"kind":"gcp","place":"my-project-123","filter":"resource.type=\"k8s_container\""},{"kind":"pagerduty","place":""},{"kind":"other","about":"Errors are mailed to us by the shop's host"}]}}`,
	}
	for _, body := range ok {
		if _, err := Parse([]byte(body)); err != nil {
			t.Errorf("%s: %v", body[:40], err)
		}
	}
	bad := []string{
		`{"type":"mode.set"}`,
		`{"type":"mode.set","mode":"public"}`,
		`{"type":"setup.engine"}`,
		`{"type":"integration.connect","id":"github"}`,
		`{"type":"integration.connect","secret":"` + token + `"}`,
		`{"type":"integration.connect","id":"github","secret":"too-short"}`,
		`{"type":"integration.connect","id":"github","secret":"` + strings.Repeat("a", MaxSecret+1) + `"}`,
		`{"type":"integration.connect","id":"github","secret":"` + strings.Repeat("a", 20) + ` ` + strings.Repeat("b", 20) + `"}`,
		`{"type":"integration.connect","id":"github","secret":"` + strings.Repeat("\u00e9", 30) + `"}`,
		`{"type":"integration.disconnect"}`,
		`{"type":"settings.update","settings":{"tracker":"somewhere"}}`,
		`{"type":"settings.update","settings":{"trackerEvery":7}}`,
		`{"type":"settings.update","settings":{"trackerConnector":"one\ntwo"}}`,
		`{"type":"settings.update","settings":{"trackerStages":{"kind":"notion","rules":[]}}}`,
		`{"type":"settings.update","settings":{"trackerStages":{"kind":"jira","rules":[{"state":"Done","stage":6}]}}}`,
		`{"type":"settings.update","settings":{"trackerStages":{"kind":"jira","rules":[{"state":"Done","stage":5},{"state":"done","stage":4}]}}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"chat","place":"` + strings.Repeat("x", MaxName+1) + `"}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"chat","place":"one\ntwo"}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"chat","place":""}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"email","place":"x"}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"sentry","place":"evil.example/steal?x="}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"grafana","place":"http://grafana.example.com"}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"gcp","place":"My Project"}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[{"kind":"other","place":"x"}]}}`,
		`{"type":"settings.update","settings":{"alertSources":[` + strings.Repeat(`{"kind":"pagerduty"},`, MaxAlertSources) + `{"kind":"pagerduty"}]}}`,
	}
	for _, body := range bad {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("accepted: %.60s", body)
		}
	}
}

func TestPickActions(t *testing.T) {
	for _, body := range []string{
		`{"type":"pick.set","scope":"repo","id":"example-org/shop","mode":"working"}`,
		`{"type":"pick.set","scope":"repo","id":"example-org/shop","mode":"other"}`,
		`{"type":"pick.set","scope":"project","id":"ENG","mode":"hidden"}`,
		`{"type":"pick.set","scope":"shown","id":"shop","mode":"hidden"}`,
		`{"type":"pick.set","scope":"shown","id":"shop","mode":"other"}`,
		`{"type":"project.overview","scope":"shop"}`,
		`{"type":"project.overview","scope":"shop","model":"opus"}`,
		`{"type":"pick.list","scope":"repo"}`,
		`{"type":"pick.list","scope":"project"}`,
		`{"type":"pick.search","scope":"repo","text":"ios"}`,
	} {
		if _, err := Parse([]byte(body)); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for _, body := range []string{
		`{"type":"pick.set","scope":"repo","id":"example-org/shop"}`,
		`{"type":"pick.set","scope":"repo","id":"example-org/shop","mode":"starred"}`,
		`{"type":"pick.set","scope":"file","id":"example-org/shop","mode":"working"}`,
		`{"type":"pick.set","scope":"repo","mode":"working"}`,
		`{"type":"pick.set","scope":"shown","id":"shop","mode":"working"}`,
		`{"type":"project.overview"}`,
		`{"type":"pick.set","scope":"repo","id":"` + strings.Repeat("x", MaxName*2+1) + `","mode":"working"}`,
		`{"type":"pick.list"}`,
		`{"type":"pick.list","scope":"everything"}`,
		`{"type":"pick.search","scope":"repo"}`,
		`{"type":"pick.search","scope":"project","text":"ios"}`,
		`{"type":"pick.search","scope":"repo","text":"` + strings.Repeat("x", 101) + `"}`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("accepted: %.70s", body)
		}
	}
}

func TestASecretIsTrimmedNeverQuotedAndDroppedElsewhere(t *testing.T) {
	token := strings.Repeat("s3cr3t", 6)
	a, err := Parse([]byte(`{"type":"integration.connect","id":"github","secret":" ` + token + ` "}`))
	if err != nil || a.Secret != token {
		t.Fatalf("secret = %q, %v", a.Secret, err)
	}
	a, err = Parse([]byte(`{"type":"task.start","task":"T-1","secret":"` + token + `"}`))
	if err != nil || a.Secret != "" {
		t.Errorf("a secret sent with another action was kept: %v", err)
	}
	withSpace := token + " " + token
	for _, body := range []string{
		`{"type":"integration.connect","id":"github","secret":"` + withSpace + `"}`,
		`{"type":"integration.connect","id":"github","secret":"` + strings.Repeat(token, 20) + `"}`,
	} {
		_, err := Parse([]byte(body))
		if err == nil || strings.Contains(err.Error(), token) {
			t.Errorf("the refusal quotes the secret or is missing: %v", err)
		}
	}
	p, err := ParseSettings([]byte(`{"settings":{"alertSources":[{"id":"mine","kind":"chat","place":"  #alerts  ","filter":"x","about":"y"}]}}`))
	if err != nil || len(*p.AlertSources) != 1 {
		t.Fatalf("alert sources: %v", err)
	}
	if got := (*p.AlertSources)[0]; got.Place != "#alerts" || got.ID != "" || got.Filter != "" || got.About != "" {
		t.Errorf("an alert source was kept as sent: %+v", got)
	}
	p, err = ParseSettings([]byte(`{"settings":{"alertSources":[{"kind":"sentry","place":"Acme"},{"kind":"grafana","place":"https://Grafana.example.com/"}]}}`))
	if err != nil || (*p.AlertSources)[0].Place != "acme" || (*p.AlertSources)[1].Place != "https://grafana.example.com" {
		t.Errorf("places were not made plain: %+v %v", p.AlertSources, err)
	}
}

func TestAttachmentsGoWithMessagesOnly(t *testing.T) {
	const id = "0123456789abcdef-0123456789abcdef"
	// What is attached is a message of its own: the text may be empty.
	for _, body := range []string{
		`{"type":"ask","scope":"general","attachments":["` + id + `"]}`,
		`{"type":"task.message","task":"T-1","text":" ","attachments":["` + id + `"]}`,
		`{"type":"review.ask","id":"r","text":"Look.","attachments":["` + id + `"]}`,
	} {
		if a, err := Parse([]byte(body)); err != nil || len(a.Attachments) != 1 {
			t.Errorf("%s: %v %v", body, a.Attachments, err)
		}
	}
	if a, err := Parse([]byte(`{"type":"task.start","task":"T-1","attachments":["` + id + `"]}`)); err != nil || a.Attachments != nil {
		t.Errorf("attachments were kept where no message is written: %v %v", a.Attachments, err)
	}
	many := strings.Repeat(`"`+id+`",`, MaxAttachments) + `"` + id + `"`
	for body, want := range map[string]string{
		`{"type":"ask","scope":"general","text":"x","attachments":[` + many + `]}`:                      "at most",
		`{"type":"ask","scope":"general","text":"x","attachments":[""]}`:                                "no valid name",
		`{"type":"ask","scope":"general","text":"x","attachments":["` + strings.Repeat("a", 65) + `"]}`: "no valid name",
		`{"type":"ask","scope":"general","attachments":[]}`:                                             `"text" is missing`,
		`{"type":"ask","scope":"general","text":"x","attachments":"` + id + `"}`:                        "wrong type",
	} {
		if _, err := Parse([]byte(body)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v, want it to contain %q", body, err, want)
		}
	}
}

func TestTheSignInCodeIsKeptOnlyForItsOwnAction(t *testing.T) {
	code := "example-code#example-state"
	a, err := Parse([]byte(`{"type":"setup.signin.code","secret":"  ` + code + `\n"}`))
	if err != nil || a.Secret != code {
		t.Fatalf("code: %v, %q", err, a.Secret)
	}
	for _, body := range []string{`{"type":"setup.signin","id":"claude-code","secret":"` + code + `"}`, `{"type":"setup.signin.cancel","secret":"` + code + `"}`} {
		if a, err := Parse([]byte(body)); err != nil || a.Secret != "" {
			t.Errorf("%s: %v, the code was kept", body, err)
		}
	}
	for _, body := range []string{`{"type":"setup.signin.code"}`, `{"type":"setup.signin.code","secret":"short"}`, `{"type":"setup.signin.code","secret":"has a space-in-it"}`, `{"type":"setup.signin"}`} {
		_, err := Parse([]byte(body))
		if err == nil {
			t.Errorf("%s was accepted", body)
		} else if strings.Contains(err.Error(), "space-in-it") {
			t.Errorf("the error quotes the code: %v", err)
		}
	}
}

func TestAnAgentKeyIsTrimmedAndNeverQuoted(t *testing.T) {
	key := "example-agent-key-0123456789"
	a, err := Parse([]byte(`{"type":"setup.agentkey","id":"gemini","secret":"  ` + key + `\n"}`))
	if err != nil || a.Secret != key || a.ID != "gemini" {
		t.Fatalf("key: %v, %+v", err, a)
	}
	if a, err := Parse([]byte(`{"type":"setup.agentkey.remove","id":"gemini","secret":"` + key + `"}`)); err != nil || a.Secret != "" {
		t.Errorf("remove: %v, the key was kept", err)
	}
	for _, body := range []string{`{"type":"setup.agentkey","id":"gemini"}`, `{"type":"setup.agentkey","secret":"` + key + `"}`,
		`{"type":"setup.agentkey","id":"gemini","secret":"short-one"}`, `{"type":"setup.agentkey","id":"gemini","secret":"example key with-a-space-in-it"}`} {
		_, err := Parse([]byte(body))
		if err == nil {
			t.Errorf("%s was accepted", body)
		} else if strings.Contains(err.Error(), "space-in-it") || strings.Contains(err.Error(), key) {
			t.Errorf("the error quotes the key: %v", err)
		}
	}
}

func TestTeamSettings(t *testing.T) {
	p, err := ParseSettings([]byte(`{"settings":{"teamOn":true,"teamStuckDays":5,"teamPeople":[" rosa-lin ","","rosa-lin","sam"]}}`))
	if err != nil || !*p.TeamOn || *p.TeamStuckDays != 5 || strings.Join(*p.TeamPeople, ",") != "rosa-lin,sam" {
		t.Fatalf("p=%+v err=%v", p, err)
	}
	for _, b := range []string{`{"settings":{"teamStuckDays":-1}}`, `{"settings":{"teamStuckDays":91}}`, `{"settings":{"teamOn":"yes"}}`} {
		if _, err := ParseSettings([]byte(b)); err == nil {
			t.Errorf("%s accepted", b)
		}
	}
}
