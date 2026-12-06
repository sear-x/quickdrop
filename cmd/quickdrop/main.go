// Command quickdrop launches the local Wi-Fi photo and note receiver.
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
	"sync"
	"syscall"
	"time"

	"github.com/sear-x/quickdrop/internal/clipboard"
	"github.com/sear-x/quickdrop/internal/desktop"
	"github.com/sear-x/quickdrop/internal/netutil"
	"github.com/sear-x/quickdrop/internal/qr"
	"github.com/sear-x/quickdrop/internal/server"
	"github.com/sear-x/quickdrop/internal/shell"
	"github.com/sear-x/quickdrop/internal/storage"
	"github.com/sear-x/quickdrop/internal/token"
	"github.com/sear-x/quickdrop/internal/window"
	"github.com/sear-x/quickdrop/web"
)

func main() {
	headlessFlag := flag.Bool("headless", false, "run HTTP server in terminal mode without opening the desktop window")
	port := flag.Int("port", 8787, "TCP port to listen on")
	defaultDir, dirErr := storage.DefaultDir()
	dir := flag.String("dir", defaultDir, "folder where received photos and notes are saved")
	hostOverride := flag.String("host", "", "optional LAN IP override for the phone URL")
	flag.Parse()

	headless := *headlessFlag

	if dirErr != nil && *dir == "" {
		fatalStartup(headless, "Could not determine default drop folder: %v", dirErr)
	}
	if *port < 1 || *port > 65535 {
		fatalStartup(headless, "Invalid port %d: must be between 1 and 65535.", *port)
	}

	store, err := storage.NewStore(*dir)
	if err != nil {
		fatalStartup(headless, "Could not prepare drop folder %q: %v", *dir, err)
	}

	sessionToken, err := token.Generate()
	if err != nil {
		fatalStartup(headless, "Could not generate session token: %v", err)
	}

	lanIP := *hostOverride
	if lanIP == "" {
		detected, err := netutil.DetectLANIP()
		if err != nil {
			fatalStartup(headless, "Could not detect local Wi-Fi IP (connect to Wi-Fi or pass -host): %v", err)
		}
		lanIP = detected
	}

	listenAddr := fmt.Sprintf("0.0.0.0:%d", *port)
	lanLn, err := net.Listen("tcp4", listenAddr)
	if err != nil {
		fatalStartup(headless, "Could not listen on %s: %v", listenAddr, err)
	}

	phoneURL := fmt.Sprintf("http://%s:%d/s/%s/", lanIP, *port, sessionToken)

	if headless {
		runHeadless(lanLn, store, sessionToken, phoneURL)
		return
	}

	runDesktop(lanLn, store, sessionToken, phoneURL)
}

func runHeadless(lanLn net.Listener, store *storage.Store, sessionToken, phoneURL string) {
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

	fmt.Println("QuickDrop (headless) running")
	fmt.Printf("Phone URL:   %s\n", phoneURL)
	fmt.Printf("Drop folder: %s\n", store.Dir())
	fmt.Println("Press Ctrl+C to stop.")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(lanLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
		shutdownServer(srv, 5*time.Second)
	}
}

func runDesktop(lanLn net.Listener, store *storage.Store, sessionToken, phoneURL string) {
	uiToken, err := token.Generate()
	if err != nil {
		_ = lanLn.Close()
		fatalStartup(false, "Could not generate UI session token: %v", err)
	}

	qrSVG, err := qr.GenerateSVG(phoneURL)
	if err != nil {
		_ = lanLn.Close()
		fatalStartup(false, "Could not generate QR code: %v", err)
	}

	uiLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		_ = lanLn.Close()
		fatalStartup(false, "Could not start local desktop UI listener: %v", err)
	}

	appCtx, appCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer appCancel()

	hub := desktop.NewHub()
	defer hub.Close()

	lanHandler := server.NewHandler(server.Config{
		Token:          sessionToken,
		Store:          store,
		Assets:         web.Assets,
		OnItemReceived: hub.Add,
	})

	uiHandler := desktop.NewHandler(desktop.Config{
		UIToken:     uiToken,
		PhoneURL:    phoneURL,
		DropDir:     store.Dir(),
		QRSVG:       qrSVG,
		Assets:      web.Assets,
		Hub:         hub,
		Copier:      clipboard.NewSystemCopier(),
		Opener:      shell.NewSystemOpener(),
		ShutdownCtx: appCtx,
	})

	lanSrv := &http.Server{
		Handler:           lanHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	uiSrv := &http.Server{
		Handler:           uiHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	var srvErrMu sync.Mutex
	var srvErr error
	recordErr := func(err error) {
		srvErrMu.Lock()
		if srvErr == nil {
			srvErr = err
		}
		srvErrMu.Unlock()
		appCancel()
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := lanSrv.Serve(lanLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			recordErr(fmt.Errorf("LAN server error: %w", err))
		}
	}()
	go func() {
		defer wg.Done()
		if err := uiSrv.Serve(uiLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			recordErr(fmt.Errorf("UI server error: %w", err))
		}
	}()

	uiURL := fmt.Sprintf("http://%s/ui/%s/", uiLn.Addr().String(), uiToken)
	winErr := window.Run(appCtx, window.Options{
		Title:     "QuickDrop",
		URL:       uiURL,
		Width:     680,
		Height:    400,
		MinWidth:  600,
		MinHeight: 360,
	})

	// Immediately terminate active SSE streams and HTTP servers once the window closes.
	appCancel()
	hub.Close()
	shutdownServer(uiSrv, 1*time.Second)
	shutdownServer(lanSrv, 1*time.Second)
	wg.Wait()

	srvErrMu.Lock()
	bgErr := srvErr
	srvErrMu.Unlock()

	if winErr != nil {
		fatalStartup(false, "Desktop window error: %v", winErr)
	}
	if bgErr != nil {
		fatalStartup(false, "%v", bgErr)
	}
}

func shutdownServer(srv *http.Server, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
}

func fatalStartup(headless bool, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !headless {
		window.ShowError("QuickDrop", msg)
	}
	log.Fatal(msg)
}
