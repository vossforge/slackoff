// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// MaxSteps is how many steps of one task are kept.
const MaxSteps = 40

// Task is one piece of work an agent does in a repository.
type Task struct {
	Key     string // T-1, T-2, …: given by the database
	Repo    string
	Title   string
	Text    string // what the owner asked for
	Phase   string
	Created time.Time
	Updated time.Time
	TaskState
}

// TaskState is what a task has gathered on its way.
type TaskState struct {
	Branch string `json:"branch,omitempty"`
	Base   string `json:"base,omitempty"`   // the branch it started from and merges into
	Author string `json:"author,omitempty"` // the agent that writes the code

	Plan        string `json:"plan,omitempty"`
	Description string `json:"description,omitempty"` // of the pull request
	Described   string `json:"described,omitempty"`   // the commit it was written for

	Tests  string   `json:"tests,omitempty"` // passed, failed, or empty when the agent did not say
	Checks []string `json:"checks,omitempty"`

	// The second review: its verdict holds for one commit only.
	Verdict       string `json:"verdict,omitempty"`
	VerdictCommit string `json:"verdictCommit,omitempty"`
	VerdictText   string `json:"verdictText,omitempty"`
	VerdictBy     string `json:"verdictBy,omitempty"`

	Problem  string     `json:"problem,omitempty"`
	Notes    []string   `json:"notes,omitempty"`    // the owner's notes that went with the last request
	Approved string     `json:"approved,omitempty"` // the commit the owner approved
	Steps    []TaskStep `json:"steps,omitempty"`
	// When it was started, when building began, when it was first ready
	// for the owner, when it was published.
	Dates    [4]*time.Time `json:"dates"`
	Answered *time.Time    `json:"answered,omitempty"` // the agent's latest answer
	// Closed is when the owner closed the task; ClosedAs says whether its
	// changes were merged by then.
	Closed   *time.Time `json:"closed,omitempty"`
	ClosedAs string     `json:"closedAs,omitempty"`
	Asks     bool       `json:"asks,omitempty"` // … which ends with a question
	// Night: the owner asked for the plan to be written overnight, in the
	// quiet hours, instead of now.
	Night bool `json:"night,omitempty"`
	// ConflictAsked is when the owner last asked the assistant to resolve
	// the merge conflicts of the task's pull request.
	ConflictAsked *time.Time `json:"conflictAsked,omitempty"`
	// ConflictTip is the commit the pull request stood on then: another
	// one since says the assistant pushed.
	ConflictTip string `json:"conflictTip,omitempty"`
}

// TaskStep is one thing done for a task.
type TaskStep struct {
	Text  string    `json:"text"`
	State string    `json:"state"` // working, done, failed
	Time  time.Time `json:"time"`
}

const taskColumns = `key, repo, title, text, phase, state, created, updated`

func scanTask(row interface{ Scan(...any) error }) (Task, error) {
	var t Task
	var state string
	var created, updated int64
	if err := row.Scan(&t.Key, &t.Repo, &t.Title, &t.Text, &t.Phase, &state, &created, &updated); err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(state), &t.TaskState)
	t.Created, t.Updated = time.Unix(created, 0).UTC(), time.Unix(updated, 0).UTC()
	return t, nil
}

// AddTask saves a new task and gives it its key.
func (s *Store) AddTask(t Task) (Task, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return t, err
	}
	var last sql.NullInt64
	if err := tx.QueryRow(`SELECT MAX(number) FROM tasks`).Scan(&last); err != nil {
		tx.Rollback()
		return t, err
	}
	number := last.Int64 + 1
	t.Key = "T-" + strconv.FormatInt(number, 10)
	state, err := json.Marshal(t.TaskState)
	if err != nil {
		tx.Rollback()
		return t, err
	}
	if _, err := tx.Exec(`INSERT INTO tasks (number, `+taskColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		number, t.Key, t.Repo, t.Title, t.Text, t.Phase, string(state), t.Created.Unix(), t.Updated.Unix()); err != nil {
		tx.Rollback()
		return t, err
	}
	return t, tx.Commit()
}

// Task returns one task and whether it exists.
func (s *Store) Task(key string) (Task, bool, error) {
	t, err := scanTask(s.db.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE key = ?`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, false, nil
	}
	return t, err == nil, err
}

// Tasks returns every task, oldest first.
func (s *Store) Tasks() ([]Task, error) {
	rows, err := s.db.Query(`SELECT ` + taskColumns + ` FROM tasks ORDER BY number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveTask saves what changed in a task; its key and repository stay. Only
// the last MaxSteps steps are kept.
func (s *Store) SaveTask(t Task) error {
	if n := len(t.Steps); n > MaxSteps {
		t.Steps = t.Steps[n-MaxSteps:]
	}
	state, err := json.Marshal(t.TaskState)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE tasks SET title = ?, text = ?, phase = ?, state = ?, updated = ? WHERE key = ?`,
		t.Title, t.Text, t.Phase, string(state), t.Updated.Unix(), t.Key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("this task no longer exists")
	}
	return nil
}

// --- the dialogues under the lines of a task's changes ---

// Note is one dialogue under a line.
type Note struct {
	ID       string // n1, n2, …: given by the database
	Task     string
	File     string
	Line     int
	Side     string
	Status   string
	Messages []NoteMessage
	Created  time.Time
}

// NoteMessage is one thing said under a line.
type NoteMessage struct {
	From string    `json:"from"`
	Text string    `json:"text"`
	Time time.Time `json:"time"`
}

const noteColumns = `number, task, file, line, side, status, messages, created`

func scanNote(row interface{ Scan(...any) error }) (Note, error) {
	var n Note
	var number, created int64
	var messages string
	if err := row.Scan(&number, &n.Task, &n.File, &n.Line, &n.Side, &n.Status, &messages, &created); err != nil {
		return n, err
	}
	n.ID = "n" + strconv.FormatInt(number, 10)
	_ = json.Unmarshal([]byte(messages), &n.Messages)
	n.Created = time.Unix(created, 0).UTC()
	return n, nil
}

func noteNumber(id string) int64 {
	if len(id) < 2 || id[0] != 'n' {
		return 0
	}
	n, _ := strconv.ParseInt(id[1:], 10, 64)
	return n
}

// AddNote saves a new dialogue and gives it its id.
func (s *Store) AddNote(n Note) (Note, error) {
	messages, err := json.Marshal(n.Messages)
	if err != nil {
		return n, err
	}
	res, err := s.db.Exec(`INSERT INTO notes (task, file, line, side, status, messages, created) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		n.Task, n.File, n.Line, n.Side, n.Status, string(messages), n.Created.Unix())
	if err != nil {
		return n, err
	}
	number, err := res.LastInsertId()
	n.ID = "n" + strconv.FormatInt(number, 10)
	return n, err
}

// Note returns one dialogue and whether it exists.
func (s *Store) Note(id string) (Note, bool, error) {
	n, err := scanNote(s.db.QueryRow(`SELECT `+noteColumns+` FROM notes WHERE number = ?`, noteNumber(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, false, nil
	}
	return n, err == nil, err
}

// Notes returns the dialogues of one task, or of every task when the key is
// empty, oldest first.
func (s *Store) Notes(task string) ([]Note, error) {
	rows, err := s.db.Query(`SELECT `+noteColumns+` FROM notes WHERE task = ? OR ? = '' ORDER BY number`, task, task)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SaveNote saves the status and the messages of a dialogue.
func (s *Store) SaveNote(n Note) error {
	messages, err := json.Marshal(n.Messages)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE notes SET status = ?, messages = ? WHERE number = ?`, n.Status, string(messages), noteNumber(n.ID))
	return err
}
