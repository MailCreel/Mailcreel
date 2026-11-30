// Package smtpd est un serveur SMTP « trou noir » : il accepte tout et ne relaie rien.
package smtpd

import (
	"crypto/tls"
	"io"
	"log"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/MailCreel/Mailcreel/internal/mailmsg"
	"github.com/MailCreel/Mailcreel/internal/store"
)

type Backend struct {
	Store *store.Store
	// OnNew est appelé après l'enregistrement de chaque mail.
	OnNew func(store.Message)
}

// New crée le serveur. Si tlsCfg n'est pas nil, STARTTLS est proposé aux clients.
func New(addr string, b *Backend, maxBytes int64, tlsCfg *tls.Config) *smtp.Server {
	s := smtp.NewServer(b)
	s.TLSConfig = tlsCfg
	s.Addr = addr
	s.Domain = "mailcreel.local"
	s.MaxMessageBytes = maxBytes
	s.MaxRecipients = 1000
	s.AllowInsecureAuth = true // outil de dev : on accepte AUTH sans TLS
	s.ReadTimeout = 60 * time.Second
	s.WriteTimeout = 60 * time.Second
	return s
}

func (b *Backend) NewSession(_ *smtp.Conn) (smtp.Session, error) {
	return &session{b: b}, nil
}

type session struct {
	b    *Backend
	from string
	to   []string
}

// AUTH accepté avec n'importe quels identifiants (certains clients l'exigent).
func (s *session) AuthMechanisms() []string { return []string{sasl.Plain, sasl.Login} }

func (s *session) Auth(mech string) (sasl.Server, error) {
	if mech == sasl.Login {
		return sasl.NewLoginServer(func(_, _ string) error { return nil }), nil
	}
	return sasl.NewPlainServer(func(_, _, _ string) error { return nil }), nil
}

func (s *session) Mail(from string, _ *smtp.MailOptions) error {
	s.from = from
	return nil
}

func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	raw, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p := mailmsg.Parse(raw)

	from := p.From
	if from == "" {
		from = s.from
	}
	subject := p.Subject
	if subject == "" {
		subject = "(sans objet)"
	}

	m, err := s.b.Store.Add(store.Message{
		Created:     time.Now(),
		From:        from,
		To:          s.to, // enveloppe : inclut les Bcc
		Subject:     subject,
		Snippet:     p.Snippet(),
		Attachments: len(p.Attachments),
	}, p.SearchText(), raw)
	if err != nil {
		log.Printf("store: %v", err)
		return &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 0}, Message: "storage error"}
	}
	log.Printf("mail #%d de %s → %v : %q", m.ID, from, s.to, subject)
	if s.b.OnNew != nil {
		s.b.OnNew(m)
	}
	return nil
}

func (s *session) Reset() {
	s.from = ""
	s.to = nil
}

func (s *session) Logout() error { return nil }
