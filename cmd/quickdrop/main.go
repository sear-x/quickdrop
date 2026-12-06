// Command quickdrop launches the local Wi-Fi photo and note receiver server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sear-x/quickdrop/internal/netutil"
	"github.com/sear-x/quickdrop/internal/server"
	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/internal/token"
	"github.com/sear-x/quickdrop/web"
)

func main() {
	defaultDir, err := storage.DefaultDir()
	if err != nil {
		log.Fatalf("could not determine default drop folder: %v", err)
	}

	port := flag.Int("port", 8787, "TCP port to listen on")
	dir := flag.String("dir", defaultDir, "folder where received photos and notes are saved")
	hostOverride := flag.String("host", "", "optional LAN IP override for the printed phone URL")
	flag.Parse()

	if *port < 1 || *port > 65535 {
		log.Fatalf("invalid port %d: must be between 1 and 65535", *port)
	}

	store, err := storage.NewStore(*dir)
	if err != nil {
		log.Fatalf("could not prepare drop folder %q: %v", *dir, err)
	}

	sessionToken, err := token.Generate()
	if err != nil {
		log.Fatalf("could not generate session token: %v", err)
	}

	lanIP := *hostOverride
	if lanIP == "" {
		detected, err := netutil.DetectLANIP()
		if err != nil {
			log.Fatalf("could not detect LAN IP (connect to Wi-Fi or pass -host): %v", err)
		}
		lanIP = detected
	}

	listenAddr := fmt.Sprintf("0.0.0.0:%d", *port)
	ln, err := net.Listen("tcp4", listenAddr)
	if err != nil {
		log.Fatalf("could not listen on %s: %v", listenAddr, err)
	}

	handler := server.NewHandler(server.Config{
		Token:  sessionToken,
		Store:  store,
		Assets: web.Assets,
		OnItemReceived: func(item storage.SavedItem) {
			if item.Kind == storage.KindNote {
				fmt.Printf("[received note] %s (%d bytes): %s\n", item.Name, item.Size, item.Preview)
				return
			}
			fmt.Printf("[received file] %s (%d bytes)\n", item.Name, item.Size)
		},
	})

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	phoneURL := fmt.Sprintf("http://%s:%d/s/%s/", lanIP, *port, sessionToken)
	fmt.Println("QuickDrop (Milestone 1) running")
	fmt.Printf("Phone URL:   %s\n", phoneURL)
	fmt.Printf("Drop folder: %s\n", store.Dir())
	fmt.Println("Press Ctrl+C to stop.")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("server stopped with error: %v", err)
		}
	case <-ctx.Done():
		fmt.Println("\nShutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown warning: %v", err)
		}
	}
}
