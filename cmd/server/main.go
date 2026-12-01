// Package main ...
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/auth"
	"github.com/goplease-game/game-server/config"
	"github.com/goplease-game/game-server/report"
	"github.com/goplease-game/game-server/ws"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit,
		syscall.SIGTERM,
		syscall.SIGHUP,  // kill -SIGHUP
		syscall.SIGINT,  // kill -SIGINT or Ctrl+c
		syscall.SIGQUIT, // kill -SIGQUIT
	)

	reporter := report.NewReporter(cfg.ContentServer.URL, cfg.ContentServer.AuthToken)

	hub := ws.NewHub(newTicketVerifier(cfg.GameTicket.PublicKey))
	gs := ws.NewGameServer(hub, reporter)

	go hub.Run()
	go gs.Run()

	mux := http.NewServeMux()
	mux.HandleFunc("/play/", hub.ServeWS)
	mux.HandleFunc("/api/version/", func(w http.ResponseWriter, _ *http.Request) {
		err := json.NewEncoder(w).Encode(game.Version{
			Commit:    game.Commit,
			BuildDate: game.BuildDate,
		})
		if err != nil {
			fmt.Println(err)
		}
	})

	addr := net.JoinHostPort(cfg.Server.Host, cfg.Server.Port)
	server := &http.Server{
		Addr:         addr,
		Handler:      withCORS(mux),
		ReadTimeout:  cfg.Server.RWTimeout,
		WriteTimeout: cfg.Server.RWTimeout,
	}

	serverErrors := make(chan error, 1)

	go func() {
		log.Printf("[goplease] server running at %s", addr)
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("servererr", err)
			serverErrors <- err
		}
	}()

	select {
	case err := <-serverErrors:
		log.Fatalf("[goplease] server error: %v", err)

	case sig := <-quit:
		log.Printf("[goplease] %v signal received...", sig)

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		err := server.Shutdown(ctx)
		if err != nil {
			_ = server.Close()
		}

		// Give queued match reports a moment to reach the content server;
		// anything left is logged in full by the reporter.
		reportCtx, reportCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer reportCancel()
		reporter.Close(reportCtx)

		log.Println("[goplease] bye")
	}
}

// newTicketVerifier returns nil when no key is configured, so that everyone
// plays as a guest. A key that is set but broken stops the server: silently
// treating every signed-in player as a guest would be worse.
func newTicketVerifier(publicKey string) *auth.Verifier {
	if publicKey == "" {
		log.Printf("[goplease] game_ticket.public_key is not set, all players connect as guests")
		return nil
	}

	key, err := auth.ParsePublicKey(publicKey)
	if err != nil {
		log.Fatalf("[goplease] game_ticket.public_key: %v", err)
	}

	return auth.NewVerifier(key)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
