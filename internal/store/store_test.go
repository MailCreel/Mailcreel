package store

import (
	"errors"
	"testing"
)

func add(t *testing.T, s *Store, from string, to []string, subject, body string) Message {
	t.Helper()
	m, err := s.Add(Message{From: from, To: to, Subject: subject}, body, []byte("raw:"+subject))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func open(t *testing.T, max int) *Store {
	t.Helper()
	s, err := Open("", max)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestAddGetDelete(t *testing.T) {
	s := open(t, 0)
	m := add(t, s, "a@x", []string{"b@x"}, "Salut", "corps")
	if m.ID == 0 || m.Read {
		t.Fatalf("message = %+v", m)
	}
	got, raw, err := s.Get(m.ID)
	if err != nil || got.Subject != "Salut" || string(raw) != "raw:Salut" || len(got.To) != 1 {
		t.Fatalf("Get = %+v %q %v", got, raw, err)
	}
	if err := s.Delete(m.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Get(m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after delete: %v", err)
	}
	if err := s.Delete(m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Delete: %v", err)
	}
}

func TestListFiltersAndStats(t *testing.T) {
	s := open(t, 0)
	a := add(t, s, "x@x", []string{"jeanne@x"}, "Facture", "montant 42")
	add(t, s, "y@x", []string{"jeanne@x", "paul@x"}, "Bienvenue", "hello")
	add(t, s, "z@x", []string{"paul@x"}, "Reset", "mot de passe")

	list := func(f Filter) int {
		_, total, err := s.List(f, 100, 0)
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if n := list(Filter{}); n != 3 {
		t.Errorf("all = %d", n)
	}
	if n := list(Filter{Q: "facture"}); n != 1 { // LIKE : insensible à la casse pour l'ASCII
		t.Errorf("q subject = %d", n)
	}
	if n := list(Filter{Q: "mot de passe"}); n != 1 { // recherche dans le corps
		t.Errorf("q body = %d", n)
	}
	if n := list(Filter{To: "paul@x"}); n != 2 {
		t.Errorf("to paul = %d", n)
	}
	if n := list(Filter{To: "pau"}); n != 0 { // correspondance exacte, pas partielle
		t.Errorf("to partial = %d", n)
	}

	msgs, _, _ := s.List(Filter{}, 100, 0)
	if msgs[0].Subject != "Reset" {
		t.Errorf("order: first = %q, want most recent", msgs[0].Subject)
	}

	if err := s.SetRead(a.ID, true); err != nil {
		t.Fatal(err)
	}
	if n := list(Filter{Unread: true}); n != 2 {
		t.Errorf("unread = %d", n)
	}
	if err := s.SetRead(9999, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetRead unknown: %v", err)
	}

	st, err := s.Stats()
	if err != nil || st.Total != 3 || st.Unread != 2 {
		t.Fatalf("stats = %+v %v", st, err)
	}
	if len(st.Recipients) != 2 || st.Recipients[0].Count != 2 {
		t.Errorf("recipients = %+v", st.Recipients)
	}

	if err := s.MarkAllRead(); err != nil {
		t.Fatal(err)
	}
	if n := list(Filter{Unread: true}); n != 0 {
		t.Errorf("unread after read-all = %d", n)
	}
	if err := s.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	if n := list(Filter{}); n != 0 {
		t.Errorf("after DeleteAll = %d", n)
	}
}

func TestPrune(t *testing.T) {
	s := open(t, 3)
	for _, subj := range []string{"1", "2", "3", "4", "5"} {
		add(t, s, "a@x", []string{"b@x"}, subj, "")
	}
	msgs, total, _ := s.List(Filter{}, 100, 0)
	if total != 3 || msgs[0].Subject != "5" || msgs[2].Subject != "3" {
		t.Errorf("after prune: total=%d first=%q last=%q", total, msgs[0].Subject, msgs[2].Subject)
	}
}
