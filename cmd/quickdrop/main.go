// Command quickdrop launches the local Wi-Fi file, photo, and note receiver.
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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sear-x/quickdrop/internal/clipboard"
	"github.com/sear-x/quickdrop/internal/config"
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
	configPathFlag := flag.String("config", "", "path to JSON config file (defaults to per-user config directory)")
	portFlag := flag.Int("port", config.DefaultPort, "TCP port to listen on")
	dirFlag := flag.String("dir", "", "folder where received files and notes are saved")
	autoCopyFlag := flag.Bool("auto-copy", false, "automatically copy received files and notes to the clipboard")
	hostOverride := flag.String("host", "", "optional LAN IP override for the phone URL")
	flag.Parse()

	headless := *headlessFlag

	explicitFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
	})

	cfg := config.Default()
	var configPath string
	if explicitFlags["config"] {
		configPath = *configPathFlag
		loaded, err := config.Load(configPath, false)
		if err != nil {
			fatalStartup(headless, "Could not load config: %v", err)
		}
		cfg = loaded
	} else if defPath, err := config.DefaultPath(); err == nil {
		configPath = defPath
		_ = config.EnsureDefaultFile(configPath)
		loaded, loadErr := config.Load(configPath, true)
		if loadErr != nil {
			fatalStartup(headless, "Could not load config: %v", loadErr)
		}
		cfg = loaded
	}

	preferredPort := cfg.Port
	if explicitFlags["port"] {
		preferredPort = *portFlag
	}
	if preferredPort < 1 || preferredPort > 65535 {
		fatalStartup(headless, "Invalid port %d: must be between 1 and 65535.", preferredPort)
	}

	dropDir := cfg.SaveDir
	if explicitFlags["dir"] {
		dropDir = *dirFlag
	}
	if dropDir == "" {
		defaultDir, dirErr := storage.DefaultDir()
		if dirErr != nil {
			fatalStartup(headless, "Could not determine default drop folder: %v", dirErr)
		}
		dropDir = defaultDir
	}

	autoCopy := cfg.AutoCopy
	if explicitFlags["auto-copy"] {
		autoCopy = *autoCopyFlag
	}

	store, err := storage.NewStore(dropDir)
	if err != nil {
		fatalStartup(headless, "Could not prepare drop folder %q: %v", dropDir, err)
	}

	pairToken, err := config.EnsurePairToken(configPath, &cfg)
	if err != nil {
		fatalStartup(headless, "Could not prepare pair token: %v", err)
	}

	lanIP := strings.TrimSpace(*hostOverride)
	if explicitFlags["host"] || lanIP != "" {
		validated, hostErr := validateHostOverride(lanIP)
		if hostErr != nil {
			fatalStartup(headless, "Invalid -host value %q: %v", *hostOverride, hostErr)
		}
		lanIP = validated
	} else {
		detected, err := netutil.DetectLANIP()
		if err != nil {
			fatalStartup(headless, "Could not detect local Wi-Fi IP (connect to Wi-Fi or pass -host): %v", err)
		}
		lanIP = detected
	}

	lanLn, actualPort, fellBack, err := netutil.ListenWithFallback("0.0.0.0", preferredPort, netutil.DefaultPortFallbackAttempts)
	if err != nil {
		fatalStartup(headless, "Could not bind a local server port starting at %d: %v", preferredPort, err)
	}

	phoneURL := formatPhoneURL(lanIP, actualPort, pairToken)

	if headless {
		runHeadless(lanLn, store, pairToken, phoneURL, preferredPort, actualPort, fellBack, autoCopy)
		return
	}

	runDesktop(lanLn, store, configPath, lanIP, actualPort, pairToken, phoneURL, autoCopy)
}

func runHeadless(lanLn net.Listener, store *storage.Store, sessionToken, phoneURL string, preferredPort, actualPort int, fellBack, autoCopy bool) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	copier := clipboard.NewSystemCopier()
	var enqueueCopy func(storage.SavedItem)
	stopAutoCopy := func() {}
	if autoCopy {
		enqueueCopy, stopAutoCopy = startAutoCopyWorker(ctx, copier, true)
		defer stopAutoCopy()
	}

	handler := server.NewHandler(server.Config{
		Token:       sessionToken,
		Store:       store,
		Assets:      web.Assets,
		ShutdownCtx: ctx,
		OnItemReceived: func(item storage.SavedItem) {
			if item.Kind == storage.KindNote {
				fmt.Printf("[received note] %s (%d bytes): %s\n", item.Name, item.Size, item.Preview)
			} else {
				fmt.Printf("[received file] %s (%d bytes)\n", item.Name, item.Size)
			}
			if enqueueCopy != nil {
				enqueueCopy(item)
			}
		},
	})

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	fmt.Println("QuickDrop (headless) running")
	if fellBack {
		fmt.Printf("Port %d was busy; listening on port %d instead.\n", preferredPort, actualPort)
	}
	fmt.Printf("Phone URL:   %s\n", phoneURL)
	fmt.Printf("Drop folder: %s\n", store.Dir())
	if autoCopy {
		fmt.Println("Auto-copy:   enabled")
	}
	fmt.Println("Press Ctrl+C to stop.")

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
		stopAutoCopy()
	}
}

func runDesktop(lanLn net.Listener, store *storage.Store, configPath, lanIP string, actualPort int, pairToken, phoneURL string, autoCopy bool) {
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

	copier := clipboard.NewSystemCopier()
	var enqueueCopy func(storage.SavedItem)
	stopAutoCopy := func() {}
	if autoCopy {
		enqueueCopy, stopAutoCopy = startAutoCopyWorker(appCtx, copier, false)
		defer stopAutoCopy()
	}

	lanHandler := server.NewHandler(server.Config{
		Token:       pairToken,
		Store:       store,
		Assets:      web.Assets,
		ShutdownCtx: appCtx,
		OnItemReceived: func(item storage.SavedItem) {
			hub.Add(item)
			if enqueueCopy != nil {
				enqueueCopy(item)
			}
		},
	})

	var rotateMu sync.Mutex
	uiHandler := desktop.NewHandler(desktop.Config{
		UIToken:     uiToken,
		PhoneURL:    phoneURL,
		DropDir:     store.Dir(),
		QRSVG:       qrSVG,
		Assets:      web.Assets,
		Hub:         hub,
		Copier:      copier,
		Opener:      shell.NewSystemOpener(),
		AutoCopy:    autoCopy,
		ShutdownCtx: appCtx,
		OnResetQR: func() (desktop.PairInfo, error) {
			rotateMu.Lock()
			defer rotateMu.Unlock()

			newToken, err := token.Generate()
			if err != nil {
				return desktop.PairInfo{}, err
			}
			newPhoneURL := formatPhoneURL(lanIP, actualPort, newToken)
			newQRSVG, err := qr.GenerateSVG(newPhoneURL)
			if err != nil {
				return desktop.PairInfo{}, err
			}
			if configPath != "" {
				if err := config.SavePairToken(configPath, newToken); err != nil {
					return desktop.PairInfo{}, err
				}
			}
			if err := lanHandler.RotateToken(newToken); err != nil {
				return desktop.PairInfo{}, err
			}
			return desktop.PairInfo{
				PhoneURL: newPhoneURL,
				QRSVG:    newQRSVG,
			}, nil
		},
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
		IconID:    1,
	})

	// Immediately terminate active SSE streams and HTTP servers once the window closes.
	appCancel()
	hub.Close()
	shutdownServer(uiSrv, 1*time.Second)
	shutdownServer(lanSrv, 1*time.Second)
	stopAutoCopy()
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

func startAutoCopyWorker(ctx context.Context, copier clipboard.Copier, logErrors bool) (func(storage.SavedItem), func()) {
	ch := make(chan storage.SavedItem, 32)
	stopCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case item := <-ch:
				if _, err := desktop.CopyItem(item, copier); err != nil && logErrors && !errors.Is(err, clipboard.ErrUnsupportedImageFormat) {
					log.Printf("auto-copy skipped for %s: %v", item.Name, err)
				}
			}
		}
	}()

	var stopOnce sync.Once
	enqueue := func(item storage.SavedItem) {
		select {
		case <-ctx.Done():
			return
		case <-stopCh:
			return
		default:
		}
		select {
		case <-ctx.Done():
		case <-stopCh:
		case ch <- item:
		default:
		}
	}
	stop := func() {
		stopOnce.Do(func() {
			close(stopCh)
			wg.Wait()
		})
	}
	return enqueue, stop
}

func validateHostOverride(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") && len(host) >= 2 {
		host = host[1 : len(host)-1]
	}
	if host == "" {
		return "", errors.New("host cannot be empty")
	}
	if strings.Contains(host, "://") || strings.ContainsAny(host, " \t\r\n/?#@\\") {
		return "", errors.New("pass a bare IP address or hostname without scheme, path, or whitespace")
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), nil
	}
	if strings.Contains(host, ":") {
		return "", errors.New("host must not include a port (use -port instead)")
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.HasPrefix(host, "-") || strings.HasSuffix(host, "-") || strings.Contains(host, "..") {
		return "", errors.New("invalid hostname")
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '.' {
			return "", fmt.Errorf("unsupported character %q in hostname", c)
		}
	}
	return host, nil
}

func formatPhoneURL(host string, port int, pairToken string) string {
	return fmt.Sprintf("http://%s/s/%s/", net.JoinHostPort(host, strconv.Itoa(port)), pairToken)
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
