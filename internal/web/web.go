// Package web expose l'API HTTP, le flux temps réel (SSE) et l'UI embarquée.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"log"
	"net/mail"

	"github.com/MailCreel/Mailcreel/internal/mailmsg"
	"github.com/MailCreel/Mailcreel/internal/relay"
	"github.com/MailCreel/Mailcreel/internal/store"
)

//go:embed ui
var uiFS embed.FS

type Server struct {
	Store *store.Store
	Relay *relay.Config // nil/vide = release désactivée
	// SMTPAddr est l'adresse d'écoute SMTP, affichée dans l'UI.
	SMTPAddr string
	// Version est affichée dans l'UI.
	Version string

	mu   sync.Mutex
	subs map[chan string]struct{}
}

func New(st *store.Store) *Server {
	return &Server{Store: st, subs: map[chan string]struct{}{}}
}

// Publish notifie tous les navigateurs connectés (type : new | delete | clear).
func (s *Server) Publish(kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- kind:
		default: // client lent : on saute
		}
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/messages", s.list)
	mux.HandleFunc("DELETE /api/messages", s.clear)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("POST /api/messages/read-all", s.readAll)
	mux.HandleFunc("PATCH /api/messages/{id}", s.setRead)
	mux.HandleFunc("GET /api/messages/{id}", s.get)
	mux.HandleFunc("DELETE /api/messages/{id}", s.del)
	mux.HandleFunc("GET /api/messages/{id}/raw", s.raw)
	mux.HandleFunc("GET /api/messages/{id}/html", s.html)
	mux.HandleFunc("GET /api/messages/{id}/attachments/{n}", s.attachment)
	mux.HandleFunc("GET /api/messages/{id}/cid/{cid}", s.cid)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("POST /api/messages/{id}/release", s.release)

	sub, _ := fs.Sub(uiFS, "ui")
	mux.Handle("GET /", http.FileServerFS(sub))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

func id(r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n, err == nil
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("start"))
	f := store.Filter{Q: strings.TrimSpace(q.Get("q")), Unread: q.Get("unread") == "1", To: q.Get("to")}
	msgs, total, err := s.Store.List(f, limit, offset)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"total": total, "messages": msgs})
}

func (s *Server) stats(w http.ResponseWriter, _ *http.Request) {
	st, err := s.Store.Stats()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, st)
}

// setRead marque un mail lu ou non lu : {"read": true|false}.
func (s *Server) setRead(w http.ResponseWriter, r *http.Request) {
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var body struct {
		Read *bool `json:"read"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil || body.Read == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `attendu : {"read": true|false}`})
		return
	}
	if err := s.Store.SetRead(mid, *body.Read); err != nil {
		s.fail(w, err)
		return
	}
	s.Publish("update")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) readAll(w http.ResponseWriter, _ *http.Request) {
	if err := s.Store.MarkAllRead(); err != nil {
		s.fail(w, err)
		return
	}
	s.Publish("update")
	w.WriteHeader(http.StatusNoContent)
}

type attInfo struct {
	Index       int    `json:"index"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	ContentID   string `json:"contentId,omitempty"`
	Size        int    `json:"size"`
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	m, raw, err := s.Store.Get(mid)
	if err != nil {
		s.fail(w, err)
		return
	}
	p := mailmsg.Parse(raw)

	atts := make([]attInfo, len(p.Attachments))
	for i, a := range p.Attachments {
		atts[i] = attInfo{i, a.Filename, a.ContentType, a.ContentID, len(a.Data)}
	}
	writeJSON(w, 200, map[string]any{
		"id": m.ID, "created": m.Created, "size": m.Size, "read": m.Read,
		"from": m.From, "to": m.To, "cc": p.Cc, "subject": m.Subject,
		"date": p.Date, "messageId": p.MessageID,
		"text": p.Text, "hasHtml": p.HTML != "",
		"headers": p.Headers, "attachments": atts,
	})
}

func (s *Server) del(w http.ResponseWriter, r *http.Request) {
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.Store.Delete(mid); err != nil {
		s.fail(w, err)
		return
	}
	s.Publish("delete")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) clear(w http.ResponseWriter, _ *http.Request) {
	if err := s.Store.DeleteAll(); err != nil {
		s.fail(w, err)
		return
	}
	s.Publish("clear")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) raw(w http.ResponseWriter, r *http.Request) {
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, raw, err := s.Store.Get(mid)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.URL.Query().Get("download") != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="message-%d.eml"`, mid))
	}
	_, _ = w.Write(raw)
}

// html sert le corps HTML pour l'iframe : scripts bloqués, images cid: réécrites.
func (s *Server) html(w http.ResponseWriter, r *http.Request) {
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, raw, err := s.Store.Get(mid)
	if err != nil {
		s.fail(w, err)
		return
	}
	p := mailmsg.Parse(raw)
	body := p.HTML
	for _, a := range p.Attachments {
		if a.ContentID != "" {
			body = strings.ReplaceAll(body, "cid:"+a.ContentID,
				fmt.Sprintf("/api/messages/%d/cid/%s", mid, url.PathEscape(a.ContentID)))
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; img-src * data:; style-src 'unsafe-inline' *; font-src *; sandbox allow-popups allow-popups-to-escape-sandbox")
	fmt.Fprint(w, `<base target="_blank">`, body)
}

func (s *Server) parsed(w http.ResponseWriter, r *http.Request) (*mailmsg.Parsed, bool) {
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	_, raw, err := s.Store.Get(mid)
	if err != nil {
		s.fail(w, err)
		return nil, false
	}
	return mailmsg.Parse(raw), true
}

func (s *Server) attachment(w http.ResponseWriter, r *http.Request) {
	p, ok := s.parsed(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n >= len(p.Attachments) {
		http.NotFound(w, r)
		return
	}
	a := p.Attachments[n]
	name := a.Filename
	if name == "" {
		name = "attachment-" + strconv.Itoa(n)
	}
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(a.Data)
}

func (s *Server) cid(w http.ResponseWriter, r *http.Request) {
	p, ok := s.parsed(w, r)
	if !ok {
		return
	}
	want := r.PathValue("cid")
	for _, a := range p.Attachments {
		if a.ContentID == want {
			w.Header().Set("Content-Type", a.ContentType)
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(a.Data)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	cfg := map[string]any{"release": s.Relay.Enabled(), "smtp": s.SMTPAddr, "version": s.Version}
	if s.Relay.Enabled() {
		cfg["relay"] = s.Relay.Addr // jamais les identifiants
	}
	writeJSON(w, 200, cfg)
}

// release envoie réellement le mail vers les destinataires indiqués, via le relais configuré.
// Les destinataires d'origine sont ignorés : seuls ceux saisis explicitement sont utilisés.
func (s *Server) release(w http.ResponseWriter, r *http.Request) {
	if !s.Relay.Enabled() {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "release désactivée : aucun relais SMTP configuré"})
		return
	}
	mid, ok := id(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var body struct {
		To []string `json:"to"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON invalide"})
		return
	}
	if len(body.To) == 0 || len(body.To) > 50 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "1 à 50 destinataires requis"})
		return
	}
	to := make([]string, 0, len(body.To))
	for _, t := range body.To {
		a, err := mail.ParseAddress(strings.TrimSpace(t))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "adresse invalide : " + t})
			return
		}
		to = append(to, a.Address)
	}

	m, raw, err := s.Store.Get(mid)
	if err != nil {
		s.fail(w, err)
		return
	}
	from := s.Relay.User
	if a, err := mail.ParseAddress(m.From); err == nil {
		from = a.Address
	}
	if err := s.Relay.Send(from, to, raw); err != nil {
		log.Printf("release #%d → %v : %v", mid, to, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("release #%d → %v via %s", mid, to, s.Relay.Addr)
	writeJSON(w, 200, map[string]any{"released": to})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")

	ch := make(chan string, 16)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()

	fmt.Fprint(w, ": ok\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case kind := <-ch:
			fmt.Fprintf(w, "data: {\"type\":%q}\n\n", kind)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}
