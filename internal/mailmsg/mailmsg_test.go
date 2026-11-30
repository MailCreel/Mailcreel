package mailmsg

import (
	"strings"
	"testing"
)

const sample = "From: =?UTF-8?Q?Jos=C3=A9?= <jose@test.local>\r\n" +
	"To: Bob <bob@test.local>\r\n" +
	"Cc: carol@test.local\r\n" +
	"Subject: =?UTF-8?Q?Caf=C3=A9_=E2=98=95?=\r\n" +
	"Message-ID: <abc@test.local>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=MIX\r\n\r\n" +
	"--MIX\r\nContent-Type: multipart/related; boundary=REL\r\n\r\n" +
	"--REL\r\nContent-Type: multipart/alternative; boundary=ALT\r\n\r\n" +
	"--ALT\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nbonjour\r\n" +
	"--ALT\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>salut</p>\r\n--ALT--\r\n" +
	"--REL\r\nContent-Type: image/png\r\nContent-ID: <logo@x>\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0KGgo=\r\n--REL--\r\n" +
	"--MIX\r\nContent-Type: text/plain; name=\"n.txt\"\r\nContent-Disposition: attachment; filename=\"n.txt\"\r\n\r\npj\r\n--MIX--\r\n"

func TestParseMultipart(t *testing.T) {
	p := Parse([]byte(sample))

	if p.Subject != "Café ☕" {
		t.Errorf("subject = %q", p.Subject)
	}
	if p.From != "José <jose@test.local>" {
		t.Errorf("from = %q", p.From)
	}
	if len(p.To) != 1 || p.To[0] != "Bob <bob@test.local>" {
		t.Errorf("to = %v", p.To)
	}
	if len(p.Cc) != 1 || p.Cc[0] != "carol@test.local" {
		t.Errorf("cc = %v", p.Cc)
	}
	if p.MessageID != "abc@test.local" {
		t.Errorf("message-id = %q", p.MessageID)
	}
	if got := strings.TrimSpace(p.Text); got != "bonjour" {
		t.Errorf("text = %q", got)
	}
	if got := strings.TrimSpace(p.HTML); got != "<p>salut</p>" {
		t.Errorf("html = %q", got)
	}
	if len(p.Attachments) != 2 {
		t.Fatalf("attachments = %d, want 2", len(p.Attachments))
	}
	if a := p.Attachments[0]; a.ContentID != "logo@x" || a.ContentType != "image/png" {
		t.Errorf("inline image = %+v", a)
	}
	if a := p.Attachments[1]; a.Filename != "n.txt" || strings.TrimSpace(string(a.Data)) != "pj" {
		t.Errorf("attachment = %+v", a)
	}
	if len(p.Headers) == 0 {
		t.Error("headers empty")
	}
}

func TestParseNeverNil(t *testing.T) {
	for _, in := range []string{"", "pas un mail", "\x00\x01\x02", "Subject: x\r\n"} {
		if Parse([]byte(in)) == nil {
			t.Errorf("Parse(%q) = nil", in)
		}
	}
}

func TestSnippet(t *testing.T) {
	p := &Parsed{HTML: "<style>p{color:red}</style><h1>Titre</h1>  <p>Corps   du mail</p>"}
	if got := p.Snippet(); got != "Titre Corps du mail" {
		t.Errorf("snippet from html = %q", got)
	}
	long := &Parsed{Text: strings.Repeat("é", 500)}
	if n := len([]rune(long.Snippet())); n != 140 {
		t.Errorf("snippet length = %d, want 140", n)
	}
}
