package smtpd

import (
	"net"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"github.com/MailCreel/Mailcreel/internal/store"
)

func TestReceiveMail(t *testing.T) {
	st, err := store.Open("", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	got := make(chan store.Message, 1)
	srv := New("", &Backend{Store: st, OnNew: func(m store.Message) { got <- m }}, 1<<20, nil)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	defer srv.Close()

	msg := "From: Alice <alice@test.local>\r\nTo: bob@test.local\r\nSubject: =?UTF-8?Q?Caf=C3=A9?=\r\n\r\nBonjour\r\n"
	// AUTH accepté avec n'importe quels identifiants ; le destinataire Bcc n'est que dans l'enveloppe.
	auth := smtp.PlainAuth("", "u", "p", "127.0.0.1")
	if err := smtp.SendMail(l.Addr().String(), auth, "alice@test.local", []string{"bob@test.local", "bcc@test.local"}, []byte(msg)); err != nil {
		t.Fatal(err)
	}

	select {
	case m := <-got:
		if m.Subject != "Café" || m.From != "Alice <alice@test.local>" || m.Read {
			t.Errorf("message = %+v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("OnNew jamais appelé")
	}

	msgs, total, _ := st.List(store.Filter{}, 10, 0)
	if total != 1 || strings.Join(msgs[0].To, ",") != "bob@test.local,bcc@test.local" {
		t.Errorf("stocké = %+v", msgs)
	}
	if msgs[0].Snippet != "Bonjour" {
		t.Errorf("snippet = %q", msgs[0].Snippet)
	}
}

func TestOversizedMailRejected(t *testing.T) {
	st, _ := store.Open("", 0)
	defer st.Close()
	srv := New("", &Backend{Store: st}, 100, nil) // 100 octets max
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	go srv.Serve(l)
	defer srv.Close()

	big := "Subject: gros\r\n\r\n" + strings.Repeat("x", 5000) + "\r\n"
	if err := smtp.SendMail(l.Addr().String(), nil, "a@x", []string{"b@x"}, []byte(big)); err == nil {
		t.Error("un mail trop gros aurait dû être refusé")
	}
	if _, total, _ := st.List(store.Filter{}, 10, 0); total != 0 {
		t.Errorf("stocké malgré le refus : %d", total)
	}
}
