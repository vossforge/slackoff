// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// MaxTurns is how many turns of one conversation are kept.
const MaxTurns = 30

// Conversation is what is needed to continue one conversation with an agent.
type Conversation struct {
	Name     string
	Engine   string // the agent that holds Session
	Session  string // the agent's own conversation; empty: the next request starts a new one
	State    string
	Handover string // a note for the next new session about what was said before
	Answers  int    // answers given in Session
	Context  int    // how full Session is, in tokens
	Window   int    // how much Session can hold, in tokens; 0: not known
	Updated  time.Time
}

// Turn is one thing said in a conversation.
type Turn struct {
	Role   string
	Text   string
	Steps  []string
	Tokens int
	Time   time.Time
	Files  string // what was attached, as the app wrote it down
}

const conversationColumns = `name, engine, session, state, handover, answers, context, window, updated`

func scanConversation(row interface{ Scan(...any) error }) (Conversation, error) {
	var c Conversation
	var updated int64
	err := row.Scan(&c.Name, &c.Engine, &c.Session, &c.State, &c.Handover, &c.Answers, &c.Context, &c.Window, &updated)
	c.Updated = time.Unix(updated, 0).UTC()
	return c, err
}

// Conversation returns one conversation and whether it exists.
func (s *Store) Conversation(name string) (Conversation, bool, error) {
	c, err := scanConversation(s.db.QueryRow(`SELECT `+conversationColumns+` FROM conversations WHERE name = ?`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, false, nil
	}
	return c, err == nil, err
}

// Conversations returns every conversation, by name.
func (s *Store) Conversations() ([]Conversation, error) {
	rows, err := s.db.Query(`SELECT ` + conversationColumns + ` FROM conversations ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Conversation
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveConversation saves a conversation, replacing an earlier record. Its
// turns are not touched.
func (s *Store) SaveConversation(c Conversation) error {
	_, err := s.db.Exec(`INSERT INTO conversations (`+conversationColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET engine = excluded.engine, session = excluded.session, state = excluded.state,
		handover = excluded.handover, answers = excluded.answers, context = excluded.context, window = excluded.window, updated = excluded.updated`,
		c.Name, c.Engine, c.Session, c.State, c.Handover, c.Answers, c.Context, c.Window, c.Updated.Unix())
	return err
}

// MaxNews is how much of what happened in a conversation is kept for its
// agent; of more, the oldest is dropped.
const MaxNews = 20_000

// AddNews notes something that happened in a conversation while its agent
// was not asked. It has its own column and its own statements, so saving
// the conversation from elsewhere at the same time never loses it.
func (s *Store) AddNews(name, text string) error {
	_, err := s.db.Exec(`UPDATE conversations SET news = substr(news || ?, -?) WHERE name = ?`, text, MaxNews, name)
	return err
}

// News returns what is waiting to be told to a conversation's agent.
func (s *Store) News(name string) (string, error) {
	var news string
	err := s.db.QueryRow(`SELECT news FROM conversations WHERE name = ?`, name).Scan(&news)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return news, err
}

// DropNews forgets the news that were told, and keeps what arrived since.
func (s *Store) DropNews(name, told string) error {
	_, err := s.db.Exec(`UPDATE conversations SET news = substr(news, length(?) + 1) WHERE name = ? AND substr(news, 1, length(?)) = ?`, told, name, told, told)
	return err
}

// DropConversation forgets a conversation with everything said in it.
func (s *Store) DropConversation(name string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM turns WHERE conversation = ?`, name); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM conversations WHERE name = ?`, name); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AddTurn adds a turn to a conversation and drops the turns beyond the
// last MaxTurns.
func (s *Store) AddTurn(conversation string, t Turn) error {
	steps := t.Steps
	if steps == nil {
		steps = []string{}
	}
	list, err := json.Marshal(steps)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO turns (conversation, role, text, steps, tokens, time, files) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		conversation, t.Role, t.Text, string(list), t.Tokens, t.Time.Unix(), t.Files); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM turns WHERE conversation = ? AND id NOT IN
		(SELECT id FROM turns WHERE conversation = ? ORDER BY id DESC LIMIT ?)`, conversation, conversation, MaxTurns); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Turns returns the turns of a conversation, oldest first.
func (s *Store) Turns(conversation string) ([]Turn, error) {
	rows, err := s.db.Query(`SELECT role, text, steps, tokens, time, files FROM turns WHERE conversation = ? ORDER BY id`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Turn{}
	for rows.Next() {
		var t Turn
		var steps string
		var at int64
		if err := rows.Scan(&t.Role, &t.Text, &steps, &t.Tokens, &at, &t.Files); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(steps), &t.Steps)
		t.Time = time.Unix(at, 0).UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}

// Event is something the app wrote into a conversation by itself: what the
// owner did there with a button, or why a request got no answer.
type Event struct {
	Conversation string
	Text         string
	Time         time.Time
}

// MaxEvents bounds what Events returns.
const MaxEvents = 200

// Events returns what the app noted in any conversation since a moment,
// oldest first. A conversation started anew has lost its events.
func (s *Store) Events(since time.Time) ([]Event, error) {
	rows, err := s.db.Query(`SELECT conversation, text, time FROM
		(SELECT id, conversation, text, time FROM turns WHERE role = 'event' AND time >= ? ORDER BY id DESC LIMIT ?) ORDER BY id`, since.Unix(), MaxEvents)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var at int64
		if err := rows.Scan(&e.Conversation, &e.Text, &at); err != nil {
			return nil, err
		}
		e.Time = time.Unix(at, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- what the agents cost ---

// AddSpent adds tokens to what an engine has cost on a day (2006-01-02).
// It is kept apart from the turns, so starting a new chat does not make
// the day look cheaper than it was.
func (s *Store) AddSpent(day, engine string, tokens int) error {
	if tokens <= 0 {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO spent (day, engine, tokens) VALUES (?, ?, ?)
		ON CONFLICT (day, engine) DO UPDATE SET tokens = tokens + excluded.tokens`, day, engine, tokens)
	return err
}

// Spent returns the tokens all engines cost on a day.
func (s *Store) Spent(day string) (int, error) {
	var n sql.NullInt64
	err := s.db.QueryRow(`SELECT SUM(tokens) FROM spent WHERE day = ?`, day).Scan(&n)
	return int(n.Int64), err
}

// SpentBetween returns the tokens all engines cost from the day first to
// the day last, both counted.
func (s *Store) SpentBetween(first, last string) (int, error) {
	var n sql.NullInt64
	err := s.db.QueryRow(`SELECT SUM(tokens) FROM spent WHERE day >= ? AND day <= ?`, first, last).Scan(&n)
	return int(n.Int64), err
}

// ModelSpent is what one model of an engine cost over some days.
type ModelSpent struct {
	Engine, Model        string
	Input, Output, Cache int
	TodayIn, TodayOut    int
	TodayCache           int
}

// AddModelSpent adds what a model cost on a day (2006-01-02).
func (s *Store) AddModelSpent(day, engine, model string, input, output, cache int) error {
	if input <= 0 && output <= 0 && cache <= 0 {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO spent_models (day, engine, model, input, output, cache) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (day, engine, model) DO UPDATE SET input = input + excluded.input,
		output = output + excluded.output, cache = cache + excluded.cache`, day, engine, model, max(input, 0), max(output, 0), max(cache, 0))
	return err
}

// ModelsSpent returns what each model cost from the day first to the day
// today, both counted, and on today alone. The most used comes first.
func (s *Store) ModelsSpent(first, today string) ([]ModelSpent, error) {
	rows, err := s.db.Query(`SELECT engine, model, SUM(input), SUM(output), SUM(cache),
		SUM(CASE WHEN day = ? THEN input ELSE 0 END), SUM(CASE WHEN day = ? THEN output ELSE 0 END), SUM(CASE WHEN day = ? THEN cache ELSE 0 END)
		FROM spent_models WHERE day >= ? AND day <= ? GROUP BY engine, model
		ORDER BY SUM(input) + SUM(output) DESC, engine, model`, today, today, today, first, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModelSpent
	for rows.Next() {
		var m ModelSpent
		if err := rows.Scan(&m.Engine, &m.Model, &m.Input, &m.Output, &m.Cache, &m.TodayIn, &m.TodayOut, &m.TodayCache); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Limit is how full one window of an engine's plan was when it last said.
type Limit struct {
	Engine  string
	Minutes int
	Scope   string
	Used    float64
	Resets  time.Time
	Seen    time.Time
}

// SetLimits keeps what an engine last said about its plan's windows. A
// window it no longer names is kept as it was: one answer may name only
// the window that is closest to full.
func (s *Store) SetLimits(engine string, limits []Limit, seen time.Time) error {
	for _, l := range limits {
		var resets int64
		if !l.Resets.IsZero() {
			resets = l.Resets.Unix()
		}
		if _, err := s.db.Exec(`INSERT INTO limits (engine, minutes, scope, used, resets, seen) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (engine, minutes, scope) DO UPDATE SET used = excluded.used, resets = excluded.resets, seen = excluded.seen`,
			engine, l.Minutes, l.Scope, l.Used, resets, seen.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// Limits returns every window an engine said something about.
func (s *Store) Limits() ([]Limit, error) {
	rows, err := s.db.Query(`SELECT engine, minutes, scope, used, resets, seen FROM limits ORDER BY engine, minutes, scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Limit
	for rows.Next() {
		var l Limit
		var resets, seen int64
		if err := rows.Scan(&l.Engine, &l.Minutes, &l.Scope, &l.Used, &resets, &seen); err != nil {
			return nil, err
		}
		if resets > 0 {
			l.Resets = time.Unix(resets, 0).UTC()
		}
		l.Seen = time.Unix(seen, 0).UTC()
		out = append(out, l)
	}
	return out, rows.Err()
}
