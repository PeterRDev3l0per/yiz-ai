package panel

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

const (
	// Host has its own name so that its cookie is never sent to other programs
	// listening on localhost. Browsers resolve *.localhost to this machine.
	Host        = "yiz-ai.localhost"
	defaultPort = 7717
	cookieName  = "yiz-ai-panel"
	lookEvery   = 2 * time.Second
	passLife    = time.Minute
)

func port() int {
	if value, err := strconv.Atoi(os.Getenv("YIZ_AI_PANEL_PORT")); err == nil && value > 0 && value < 65536 {
		return value
	}
	return defaultPort
}

func address() string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port())) }

// accessKey keeps other users of the machine out: only who can read the home
// folder can open the panel.
func accessKey(home string) (string, error) {
	path := filepath.Join(dir(home), "key")
	if raw, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(raw))) == 64 {
		return strings.TrimSpace(string(raw)), nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	key := secret()
	return key, writeFile(path, []byte(key+"\n"))
}

func secret() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // never fails: it stops the program instead
	return hex.EncodeToString(raw)
}

type server struct {
	version string
	key     string
	port    int
	quit    func()

	mu      sync.Mutex
	collect *collector
	last    []byte
	clients map[chan []byte]bool
	passes  map[string]time.Time
	wake    chan struct{}
}

func newServer(home, version, key string, port int, quit func()) *server {
	return &server{version: version, key: key, port: port, quit: quit, collect: newCollector(home, version), clients: map[chan []byte]bool{}, passes: map[string]time.Time{}, wake: make(chan struct{}, 1)}
}

// look takes a new snapshot and sends it to the open pages if it changed.
func (s *server) look() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.Marshal(s.collect.snapshot())
	if err != nil {
		return s.last
	}
	if string(data) != string(s.last) {
		s.last = data
		for client := range s.clients {
			select {
			case <-client: // a slow page only needs the newest one
			default:
			}
			client <- data
		}
	}
	return s.last
}

// watch works only while a page is open; with none the panel rests.
func (s *server) watch(ctx context.Context) {
	ticker := time.NewTicker(lookEvery)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		open := len(s.clients) > 0
		s.mu.Unlock()
		if open {
			select {
			case <-ticker.C:
				s.look()
			case <-ctx.Done():
				return
			}
			continue
		}
		select {
		case <-s.wake:
		case <-ctx.Done():
			return
		}
	}
}

func (s *server) handler() http.Handler {
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	private := http.NewServeMux()
	private.Handle("GET /", http.FileServerFS(assets))
	private.HandleFunc("GET /api/events", s.events)
	private.HandleFunc("GET /api/memory", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		data := s.collect.memory
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	})
	private.HandleFunc("POST /api/pass", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, s.newPass()) })
	private.HandleFunc("POST /api/open", func(w http.ResponseWriter, _ *http.Request) {
		if !browse(fmt.Sprintf("http://%s:%d/entrar?p=%s", Host, s.port, s.newPass())) {
			http.Error(w, "no se pudo abrir el navegador", http.StatusInternalServerError)
		}
	})
	private.HandleFunc("POST /api/quit", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		s.quit()
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		head.Set("X-Content-Type-Options", "nosniff")
		head.Set("Referrer-Policy", "no-referrer")
		head.Set("Cache-Control", "no-store")
		// A page from elsewhere can point its own domain at this machine.
		if number := strconv.Itoa(s.port); r.Host != net.JoinHostPort(Host, number) && r.Host != net.JoinHostPort("127.0.0.1", number) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/ping":
			fmt.Fprint(w, s.version)
			return
		case "/entrar":
			if !s.spend(r.URL.Query().Get("p")) {
				break
			}
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 400 * 24 * 3600})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		given := r.Header.Get("X-Yiz-Ai-Key")
		if cookie, err := r.Cookie(cookieName); err == nil && given == "" && r.Method == http.MethodGet {
			given = cookie.Value
		}
		if !s.matches(given) {
			head.Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `<!DOCTYPE html><html lang="es-MX"><meta charset="utf-8"><title>yiz-ai</title><body style="background:#000;color:#f2f7fc;font:18px/1.6 sans-serif;display:grid;place-items:center;height:90vh"><p>Abre el panel desde tu terminal con <b>yiz-ai panel</b>.</p>`)
			return
		}
		private.ServeHTTP(w, r)
	})
}

func (s *server) newPass() string {
	pass := secret()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.passes[pass] = time.Now().Add(passLife)
	return pass
}

// spend accepts a pass once. The address with the pass stays in the history of
// the browser and in the process list, so it must be worthless afterwards.
func (s *server) spend(pass string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.passes[pass]
	delete(s.passes, pass)
	return ok && time.Now().Before(until)
}

func (s *server) matches(given string) bool {
	return subtle.ConstantTimeCompare([]byte(given), []byte(s.key)) == 1
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	send := func(data []byte) bool {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return false
		}
		return out.Flush() == nil
	}
	client := make(chan []byte, 1)
	first := s.look()
	s.mu.Lock()
	s.clients[client] = true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	defer func() {
		s.mu.Lock()
		delete(s.clients, client)
		s.mu.Unlock()
	}()
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for ok := send(first); ok; {
		select {
		case data := <-client:
			ok = send(data)
		case <-beat.C:
			_, err := fmt.Fprint(w, ": sigo aquí\n\n")
			ok = err == nil && out.Flush() == nil
		case <-r.Context().Done():
			return
		}
	}
}

// Serve runs the panel until ctx ends or it is asked to quit.
func Serve(ctx context.Context, home, version string) error {
	key, err := accessKey(home)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address())
	if err != nil {
		return fmt.Errorf("el panel no pudo abrir su puerto: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := newServer(home, version, key, port(), cancel)
	go s.watch(ctx)
	web := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		<-ctx.Done()
		stop, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		_ = web.Shutdown(stop)
	}()
	if err := web.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Address is where a browser that already has its key finds the panel.
func Address() string { return fmt.Sprintf("http://%s:%d", Host, port()) }
