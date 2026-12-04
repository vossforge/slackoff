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

const conversationColumns = `name, engine, session, state, handover, answers, context, updated`

func scanConversation(row interface{ Scan(...any) error }) (Conversation, error) {
	var c Conversation
	var updated int64
	err := row.Scan(&c.Name, &c.Engine, &c.Session, &c.State, &c.Handover, &c.Answers, &c.Context, &updated)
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
	_, err := s.db.Exec(`INSERT INTO conversations (`+conversationColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET engine = excluded.engine, session = excluded.session, state = excluded.state,
		handover = excluded.handover, answers = excluded.answers, context = excluded.context, updated = excluded.updated`,
		c.Name, c.Engine, c.Session, c.State, c.Handover, c.Answers, c.Context, c.Updated.Unix())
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
