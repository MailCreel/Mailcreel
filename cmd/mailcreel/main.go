package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/MailCreel/Mailcreel/internal/relay"
	"github.com/MailCreel/Mailcreel/internal/smtpd"
	"github.com/MailCreel/Mailcreel/internal/store"
	"github.com/MailCreel/Mailcreel/internal/tlsutil"
	"github.com/MailCreel/Mailcreel/internal/web"
)

// version est injectée à la compilation : -ldflags "-X main.version=1.2.3".
var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return def
}

func main() {
	smtpAddr := flag.String("smtp", env("MAILCREEL_SMTP", ":1025"), "adresse d'écoute SMTP")
	httpAddr := flag.String("http", env("MAILCREEL_HTTP", ":8025"), "adresse d'écoute HTTP (UI + API)")
	dbPath := flag.String("db", env("MAILCREEL_DB", ""), "fichier SQLite (vide = en mémoire)")
	maxMsgs := flag.Int("max", envInt("MAILCREEL_MAX", 500), "nombre maximal de mails conservés (0 = illimité)")
	maxSize := flag.Int64("max-size", int64(envInt("MAILCREEL_MAX_SIZE", 25<<20)), "taille maximale d'un mail en octets")
	tlsCert := flag.String("tls-cert", env("MAILCREEL_TLS_CERT", ""), "certificat PEM pour STARTTLS (vide = auto-signé)")
	tlsKey := flag.String("tls-key", env("MAILCREEL_TLS_KEY", ""), "clé privée PEM pour STARTTLS")
	noTLS := flag.Bool("no-tls", env("MAILCREEL_NO_TLS", "") != "", "désactive STARTTLS")
	rl := &relay.Config{}
	flag.StringVar(&rl.Addr, "relay", env("MAILCREEL_RELAY", ""), "relais SMTP host:port pour « release » (vide = désactivé)")
	flag.StringVar(&rl.User, "relay-user", env("MAILCREEL_RELAY_USER", ""), "identifiant du relais")
	flag.StringVar(&rl.Pass, "relay-pass", env("MAILCREEL_RELAY_PASS", ""), "mot de passe du relais (préférez la variable MAILCREEL_RELAY_PASS)")
	flag.StringVar(&rl.From, "relay-from", env("MAILCREEL_RELAY_FROM", ""), "force l'expéditeur d'enveloppe vers le relais")
	flag.BoolVar(&rl.Insecure, "relay-insecure", env("MAILCREEL_RELAY_INSECURE", "") != "", "accepte un certificat invalide côté relais")
	showVersion := flag.Bool("version", false, "affiche la version et quitte")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	var tlsCfg *tls.Config
	if !*noTLS {
		var err error
		if tlsCfg, err = tlsutil.Load(*tlsCert, *tlsKey); err != nil {
			log.Fatalf("tls: %v", err)
		}
	}

	st, err := store.Open(*dbPath, *maxMsgs)
	if err != nil {
		log.Fatalf("base: %v", err)
	}
	defer st.Close()

	ui := web.New(st)
	ui.Relay = rl
	ui.SMTPAddr = *smtpAddr
	ui.Version = version
	log.Printf("MailCreel %s", version)
	mx := smtpd.New(*smtpAddr, &smtpd.Backend{
		Store: st,
		OnNew: func(store.Message) { ui.Publish("new") },
	}, *maxSize, tlsCfg)
	if rl.Enabled() {
		log.Printf("release activée via %s", rl.Addr)
	}

	httpSrv := &http.Server{Addr: *httpAddr, Handler: ui.Handler(), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		log.Printf("SMTP sur %s", *smtpAddr)
		if err := mx.ListenAndServe(); err != nil {
			log.Fatalf("smtp: %v", err)
		}
	}()
	go func() {
		log.Printf("UI sur http://localhost%s", *httpAddr)
		if err := httpSrv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = mx.Close()
	_ = httpSrv.Shutdown(ctx)
}
