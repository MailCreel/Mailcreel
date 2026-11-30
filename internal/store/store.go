// Package store persiste les mails capturés dans SQLite (pur Go, sans CGO).
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("message not found")

type Message struct {
	ID          int64     `json:"id"`
	Created     time.Time `json:"created"`
	From        string    `json:"from"`
	To          []string  `json:"to"`
	Subject     string    `json:"subject"`
	Size        int       `json:"size"`
	Snippet     string    `json:"snippet"`
	Attachments int       `json:"attachments"`
	Read        bool      `json:"read"`
}

// Filter restreint la liste : texte libre, non lus seulement, destinataire exact.
type Filter struct {
	Q      string
	Unread bool
	To     string
}

type Recipient struct {
	Addr  string `json:"addr"`
	Count int    `json:"count"`
}

type Stats struct {
	Total      int         `json:"total"`
	Unread     int         `json:"unread"`
	Recipients []Recipient `json:"recipients"`
}

type Store struct {
	db  *sql.DB
	max int
}

// Open ouvre la base. path vide = en mémoire. max = nombre maximal de mails gardés (0 = illimité).
func Open(path string, max int) (*Store, error) {
	dsn := ":memory:"
	if path != "" {
		dsn = "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // une seule connexion : simple et sûr pour SQLite
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS messages (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		created     INTEGER NOT NULL,
		from_addr   TEXT NOT NULL,
		to_addrs    TEXT NOT NULL,
		subject     TEXT NOT NULL,
		size        INTEGER NOT NULL,
		snippet     TEXT NOT NULL,
		attachments INTEGER NOT NULL,
		body        TEXT NOT NULL,
		raw         BLOB NOT NULL,
		is_read     INTEGER NOT NULL DEFAULT 0
	)`)
	if err != nil {
		return nil, err
	}
	// Bases créées avant l'ajout de is_read : l'erreur « colonne en double » est normale.
	_, _ = db.Exec(`ALTER TABLE messages ADD COLUMN is_read INTEGER NOT NULL DEFAULT 0`)
	return &Store{db: db, max: max}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Add enregistre un mail (non lu) et renvoie ses métadonnées.
func (s *Store) Add(m Message, body string, raw []byte) (Message, error) {
	to, _ := json.Marshal(m.To)
	if m.Created.IsZero() {
		m.Created = time.Now()
	}
	res, err := s.db.Exec(
		`INSERT INTO messages (created, from_addr, to_addrs, subject, size, snippet, attachments, body, raw)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		m.Created.UnixMilli(), m.From, string(to), m.Subject, len(raw), m.Snippet, m.Attachments, body, raw,
	)
	if err != nil {
		return m, err
	}
	m.ID, _ = res.LastInsertId()
	m.Size = len(raw)
	m.Read = false

	if s.max > 0 {
		_, _ = s.db.Exec(`DELETE FROM messages WHERE id <= (SELECT id FROM messages ORDER BY id DESC LIMIT 1 OFFSET ?)`, s.max)
	}
	return m, nil
}

const cols = `id, created, from_addr, to_addrs, subject, size, snippet, attachments, is_read`

func scan(sc interface{ Scan(...any) error }, extra ...any) (Message, error) {
	var m Message
	var created int64
	var to string
	var read int
	dest := append([]any{&m.ID, &created, &m.From, &to, &m.Subject, &m.Size, &m.Snippet, &m.Attachments, &read}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return m, err
	}
	m.Created = time.UnixMilli(created)
	m.Read = read != 0
	_ = json.Unmarshal([]byte(to), &m.To)
	return m, nil
}

func (f Filter) where() (string, []any) {
	w, args := "1=1", []any{}
	if f.Q != "" {
		like := "%" + f.Q + "%"
		w += ` AND (subject LIKE ? OR from_addr LIKE ? OR to_addrs LIKE ? OR body LIKE ?)`
		args = append(args, like, like, like, like)
	}
	if f.Unread {
		w += ` AND is_read = 0`
	}
	if f.To != "" {
		w += ` AND EXISTS (SELECT 1 FROM json_each(messages.to_addrs) WHERE value = ?)`
		args = append(args, f.To)
	}
	return w, args
}

// List renvoie les mails les plus récents d'abord.
func (s *Store) List(f Filter, limit, offset int) ([]Message, int, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	where, args := f.where()

	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(`SELECT `+cols+` FROM messages WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []Message{}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// Stats renvoie les compteurs globaux et les destinataires (enveloppe) les plus fréquents.
func (s *Store) Stats() (Stats, error) {
	st := Stats{Recipients: []Recipient{}}
	if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN is_read = 0 THEN 1 ELSE 0 END), 0) FROM messages`).
		Scan(&st.Total, &st.Unread); err != nil {
		return st, err
	}
	rows, err := s.db.Query(`SELECT j.value, COUNT(*) AS n FROM messages m, json_each(m.to_addrs) j
		GROUP BY j.value ORDER BY n DESC, j.value LIMIT 50`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Recipient
		if err := rows.Scan(&r.Addr, &r.Count); err != nil {
			return st, err
		}
		st.Recipients = append(st.Recipients, r)
	}
	return st, rows.Err()
}

func (s *Store) Get(id int64) (Message, []byte, error) {
	var raw []byte
	m, err := scan(s.db.QueryRow(`SELECT `+cols+`, raw FROM messages WHERE id = ?`, id), &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return m, nil, ErrNotFound
	}
	return m, raw, err
}

func (s *Store) SetRead(id int64, read bool) error {
	v := 0
	if read {
		v = 1
	}
	res, err := s.db.Exec(`UPDATE messages SET is_read = ? WHERE id = ?`, v, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkAllRead() error {
	_, err := s.db.Exec(`UPDATE messages SET is_read = 1 WHERE is_read = 0`)
	return err
}

func (s *Store) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM messages WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteAll() error {
	_, err := s.db.Exec(`DELETE FROM messages`)
	return err
}
