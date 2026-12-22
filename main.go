package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	host := flag.String("host", "127.0.0.1", "address to listen on")
	port := flag.Int("port", 8080, "port to listen on")
	accountID := flag.String("account-id", "", "OpenDota account ID (numeric SteamID64), required")
	flag.Parse()

	if *accountID == "" {
		log.Fatal("--account-id is required: pass your numeric SteamID64")
	}

	if _, err := strconv.ParseUint(*accountID, 10, 64); err != nil {
		log.Fatalf("invalid --account-id %q: expected a numeric SteamID64", *accountID)
	}

	srv := NewServer(*accountID)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go srv.Run(ctx)

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Mux(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("d2tracker listening on http://%s (account %s)", addr, *accountID)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
