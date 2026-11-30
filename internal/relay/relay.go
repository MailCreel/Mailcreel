// Package relay renvoie (« release ») un mail capturé vers un vrai serveur SMTP.
package relay

import (
	"bytes"
	"crypto/tls"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

type Config struct {
	Addr     string // host:port ; vide = release désactivée
	User     string
	Pass     string
	From     string // force l'expéditeur d'enveloppe (souvent requis par le relais)
	Insecure bool   // n'exige pas de certificat valide (relais de dev à certificat auto-signé)
}

func (c *Config) Enabled() bool { return c != nil && c.Addr != "" }

const timeout = 30 * time.Second

// Send transmet raw tel quel (en-têtes inclus) à la liste de destinataires.
func (c *Config) Send(from string, to []string, raw []byte) error {
	if !c.Enabled() {
		return errors.New("release désactivée : aucun relais SMTP configuré")
	}
	if c.From != "" {
		from = c.From
	}
	host, port, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return err
	}
	tlsCfg := &tls.Config{ServerName: host, InsecureSkipVerify: c.Insecure}

	cl, err := c.dial(host, port, tlsCfg)
	if err != nil {
		return err
	}
	defer cl.Close()

	if c.User != "" {
		if err := cl.Auth(sasl.NewPlainClient("", c.User, c.Pass)); err != nil {
			return err
		}
	}
	if err := cl.SendMail(from, to, bytes.NewReader(raw)); err != nil {
		return err
	}
	return cl.Quit()
}

func (c *Config) dial(host, port string, tlsCfg *tls.Config) (*smtp.Client, error) {
	connect := func() (net.Conn, error) {
		if port == "465" { // TLS implicite
			return tls.DialWithDialer(&net.Dialer{Timeout: timeout}, "tcp", c.Addr, tlsCfg)
		}
		return net.DialTimeout("tcp", c.Addr, timeout)
	}
	conn, err := connect()
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if port == "465" {
		return smtp.NewClient(conn), nil
	}

	cl, err := smtp.NewClientStartTLS(conn, tlsCfg)
	if err == nil {
		return cl, nil
	}
	// Repli en clair seulement si le relais ne propose pas STARTTLS ;
	// un échec de handshake/certificat ne doit jamais dégrader la connexion.
	if !strings.Contains(err.Error(), "STARTTLS") {
		return nil, err
	}
	conn, err = connect()
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	return smtp.NewClient(conn), nil
}
