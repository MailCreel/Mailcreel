package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MailCreel/Mailcreel/internal/mailmsg"
	"github.com/MailCreel/Mailcreel/internal/relay"
	"github.com/MailCreel/Mailcreel/internal/store"
)

const raw = "From: Alice <alice@test.local>\r\nTo: bob@test.local\r\nSubject: Test\r\nMIME-Version: 1.0\r\n" +
	"Content-Type: multipart/related; boundary=REL\r\n\r\n" +
	"--REL\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<img src=\"cid:logo@x\"><script>alert(1)</script>\r\n" +
	"--REL\r\nContent-Type: image/png\r\nContent-ID: <logo@x>\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0KGgo=\r\n--REL--\r\n"

func setup(t *testing.T, rl *relay.Config) (*httptest.Server, *store.Store, int64) {
	t.Helper()
	st, err := store.Open("", 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	p := mailmsg.Parse([]byte(raw))
	m, err := st.Add(store.Message{From: p.From, To: []string{"bob@test.local"}, Subject: p.Subject, Snippet: p.Snippet(), Attachments: len(p.Attachments)}, p.SearchText(), []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	s := New(st)
	s.Relay = rl
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, st, m.ID
}

func do(t *testing.T, method, url, body string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestListStatsAndRead(t *testing.T) {
	ts, _, id := setup(t, nil)

	res, body := do(t, "GET", ts.URL+"/api/messages", "")
	var list struct {
		Total    int             `json:"total"`
		Messages []store.Message `json:"messages"`
	}
	if res.StatusCode != 200 || json.Unmarshal([]byte(body), &list) != nil || list.Total != 1 || list.Messages[0].Read {
		t.Fatalf("list = %d %s", res.StatusCode, body)
	}

	if res, _ := do(t, "PATCH", ts.URL+"/api/messages/1", `{}`); res.StatusCode != 400 {
		t.Errorf("PATCH sans champ read = %d, want 400", res.StatusCode)
	}
	if res, _ := do(t, "PATCH", ts.URL+"/api/messages/1", `{"read":true}`); res.StatusCode != 204 {
		t.Errorf("PATCH read = %d", res.StatusCode)
	}
	if res, _ := do(t, "PATCH", ts.URL+"/api/messages/999", `{"read":true}`); res.StatusCode != 404 {
		t.Errorf("PATCH inconnu = %d, want 404", res.StatusCode)
	}
	_, body = do(t, "GET", ts.URL+"/api/stats", "")
	var st store.Stats
	if json.Unmarshal([]byte(body), &st) != nil || st.Total != 1 || st.Unread != 0 {
		t.Errorf("stats = %s", body)
	}
	_ = id
}

func TestHTMLIsSandboxedAndCIDRewritten(t *testing.T) {
	ts, _, _ := setup(t, nil)
	res, body := do(t, "GET", ts.URL+"/api/messages/1/html", "")
	csp := res.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "sandbox") || strings.Contains(csp, "script-src") || !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP = %q", csp)
	}
	if !strings.Contains(body, "/api/messages/1/cid/logo@x") || strings.Contains(body, "cid:") {
		t.Errorf("cid non réécrit : %s", body)
	}
	res, _ = do(t, "GET", ts.URL+"/api/messages/1/cid/logo@x", "")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("cid = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res, _ := do(t, "GET", ts.URL+"/api/messages/1/cid/inconnu", ""); res.StatusCode != 404 {
		t.Errorf("cid inconnu = %d", res.StatusCode)
	}
}

func TestReleaseDisabledByDefault(t *testing.T) {
	ts, _, _ := setup(t, nil)
	if res, _ := do(t, "POST", ts.URL+"/api/messages/1/release", `{"to":["x@y.test"]}`); res.StatusCode != 501 {
		t.Errorf("release sans relais = %d, want 501", res.StatusCode)
	}
	_, body := do(t, "GET", ts.URL+"/api/config", "")
	if !strings.Contains(body, `"release":false`) {
		t.Errorf("config = %s", body)
	}
}

func TestReleaseValidation(t *testing.T) {
	// Relais configuré mais jamais joint : seules les validations amont sont exercées.
	ts, _, _ := setup(t, &relay.Config{Addr: "127.0.0.1:1", User: "secret-user", Pass: "secret-pass"})
	for name, body := range map[string]string{
		"sans destinataire": `{"to":[]}`,
		"adresse invalide":  `{"to":["pas une adresse"]}`,
		"JSON invalide":     `{`,
	} {
		if res, _ := do(t, "POST", ts.URL+"/api/messages/1/release", body); res.StatusCode != 400 {
			t.Errorf("%s = %d, want 400", name, res.StatusCode)
		}
	}
	// La config ne divulgue jamais les identifiants du relais.
	_, cfg := do(t, "GET", ts.URL+"/api/config", "")
	if strings.Contains(cfg, "secret") {
		t.Errorf("config divulgue des identifiants : %s", cfg)
	}
	if !strings.Contains(cfg, `"release":true`) {
		t.Errorf("config = %s", cfg)
	}
}

func TestDelete(t *testing.T) {
	ts, _, _ := setup(t, nil)
	if res, _ := do(t, "DELETE", ts.URL+"/api/messages/1", ""); res.StatusCode != 204 {
		t.Errorf("DELETE = %d", res.StatusCode)
	}
	if res, _ := do(t, "GET", ts.URL+"/api/messages/1", ""); res.StatusCode != 404 {
		t.Errorf("GET après DELETE = %d", res.StatusCode)
	}
}

func TestUIServed(t *testing.T) {
	ts, _, _ := setup(t, nil)
	res, body := do(t, "GET", ts.URL+"/", "")
	if res.StatusCode != 200 || !strings.Contains(body, "MailCreel") {
		t.Errorf("UI = %d", res.StatusCode)
	}
}
