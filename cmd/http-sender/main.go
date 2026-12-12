package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/admin"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/commander"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/domains"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/extension"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/outbound"
	webassets "github.com/ezenki-hq/deploy-commander-request-extension/web"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:8080", time.Second)
		if err != nil {
			os.Exit(1)
		}
		_ = conn.Close()
		return
	}
	managerID := os.Getenv("MANAGER_ID")
	key := os.Getenv("COMMANDER_EXTENSION_SIGNING_KEY")
	api := os.Getenv("COMMANDER_API")
	password := os.Getenv("COMMANDER_PASSWORD")
	if managerID == "" || key == "" || api == "" || password == "" {
		log.Fatal("required manager connection configuration is missing")
	}
	db := commander.Client{BaseURL: api, Username: managerID, Password: password}
	store := domains.Store{DB: db}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := store.Init(ctx); err != nil {
		log.Fatal("initialize manager database")
	}
	sender, err := outbound.FromEnvironment()
	if err != nil {
		log.Fatal("invalid HTTP sender limits")
	}
	server := &http.Server{Addr: ":8080", Handler: newHandler(managerID, key, db, store, sender), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Fatal(server.ListenAndServe())
}

func newHandler(managerID, key string, db commander.Client, store domains.Store, sender outbound.Sender) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/commander/extensions/sender", extension.Handler{ManagerID: managerID, SigningKey: key, Domains: store, Sender: sender})
	mux.Handle("/admin/domains", admin.Handler{ManagerID: managerID, Inspector: inspector{client: db}, Domains: store})
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	assets := http.FileServer(http.FS(webassets.Files()))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/manager.html", http.StatusTemporaryRedirect)
			return
		}
		assets.ServeHTTP(w, r)
	})
	return mux
}

type inspector struct{ client commander.Client }

func (i inspector) Inspect(ctx context.Context, token string) (admin.Identity, error) {
	manager, subject, role, err := i.client.InspectToken(ctx, token)
	return admin.Identity{ManagerID: manager, UserID: subject, Role: role}, err
}
