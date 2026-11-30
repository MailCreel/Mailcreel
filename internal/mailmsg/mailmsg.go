// Package mailmsg parse un mail brut (RFC 5322 / MIME) en structure simple.
package mailmsg

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"time"

	_ "github.com/emersion/go-message/charset" // enregistre les charsets (iso-8859-1, windows-1252, ...)
	"github.com/emersion/go-message/mail"
)

type Header struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Attachment struct {
	Filename    string
	ContentType string
	ContentID   string
	Data        []byte
}

type Parsed struct {
	Subject     string
	From        string
	To          []string
	Cc          []string
	Date        time.Time
	MessageID   string
	Text        string
	HTML        string
	Headers     []Header
	Attachments []Attachment
}

func addrs(h *mail.Header, key string) []string {
	list, err := h.AddressList(key)
	if err != nil || len(list) == 0 {
		if raw := strings.TrimSpace(h.Get(key)); raw != "" {
			return []string{raw}
		}
		return nil
	}
	out := make([]string, 0, len(list))
	for _, a := range list {
		if a.Name != "" {
			out = append(out, a.Name+" <"+a.Address+">")
		} else {
			out = append(out, a.Address)
		}
	}
	return out
}

// Parse ne renvoie jamais nil : un mail illisible donne une structure partielle.
func Parse(raw []byte) *Parsed {
	p := &Parsed{}
	mr, _ := mail.CreateReader(bytes.NewReader(raw))
	if mr == nil {
		return p
	}
	defer mr.Close()

	h := &mr.Header
	p.Subject, _ = h.Subject()
	p.Date, _ = h.Date()
	p.MessageID = strings.Trim(h.Get("Message-Id"), "<> ")
	if f := addrs(h, "From"); len(f) > 0 {
		p.From = f[0]
	}
	p.To = addrs(h, "To")
	p.Cc = addrs(h, "Cc")

	fields := h.Fields()
	for fields.Next() {
		v, _ := fields.Text()
		p.Headers = append(p.Headers, Header{Key: fields.Key(), Value: v})
	}

	for {
		part, _ := mr.NextPart()
		if part == nil {
			break
		}
		body, _ := io.ReadAll(part.Body)

		switch ph := part.Header.(type) {
		case *mail.InlineHeader:
			ct, ctParams, _ := ph.ContentType()
			_, dispParams, _ := ph.ContentDisposition()
			name := dispParams["filename"]
			if name == "" {
				name = ctParams["name"]
			}
			cid := strings.Trim(ph.Get("Content-Id"), "<> ")

			switch {
			case ct == "text/plain" && name == "" && cid == "":
				p.Text = join(p.Text, string(body))
			case ct == "text/html" && name == "" && cid == "":
				p.HTML = join(p.HTML, string(body))
			default:
				p.Attachments = append(p.Attachments, Attachment{
					Filename: name, ContentType: ct, ContentID: cid, Data: body,
				})
			}
		case *mail.AttachmentHeader:
			ct, _, _ := ph.ContentType()
			name, _ := ph.Filename()
			cid := strings.Trim(ph.Get("Content-Id"), "<> ")
			p.Attachments = append(p.Attachments, Attachment{
				Filename: name, ContentType: ct, ContentID: cid, Data: body,
			})
		}
	}
	return p
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "\n" + b
}

var (
	reTags  = regexp.MustCompile(`(?s)<(script|style)[^>]*>.*?</(script|style)>|<[^>]+>`)
	reSpace = regexp.MustCompile(`\s+`)
)

// Snippet renvoie un court aperçu texte du corps.
func (p *Parsed) Snippet() string {
	s := p.Text
	if strings.TrimSpace(s) == "" {
		s = reTags.ReplaceAllString(p.HTML, " ")
	}
	s = strings.TrimSpace(reSpace.ReplaceAllString(s, " "))
	r := []rune(s)
	if len(r) > 140 {
		r = r[:140]
	}
	return string(r)
}

// SearchText renvoie le texte indexé pour la recherche (borné).
func (p *Parsed) SearchText() string {
	s := p.Text
	if strings.TrimSpace(s) == "" {
		s = reTags.ReplaceAllString(p.HTML, " ")
	}
	s = reSpace.ReplaceAllString(s, " ")
	if len(s) > 64*1024 {
		s = s[:64*1024]
	}
	return s
}
