package panel

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testKey = "llave"

func testServer(t *testing.T) (*server, *httptest.Server, *bool) {
	t.Helper()
	quit := false
	s := newServer(t.TempDir(), "9.9", testKey, 7717, func() { quit = true })
	s.collect.graph = func() ([]byte, error) { return []byte(`{"memories":[],"links":[]}`), nil }
	web := httptest.NewServer(s.handler())
	t.Cleanup(web.Close)
	return s, web, &quit
}

func call(t *testing.T, web *httptest.Server, method, path string, change func(*http.Request)) *http.Response {
	t.Helper()
	r, err := http.NewRequest(method, web.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = Host + ":7717"
	if change != nil {
		change(r)
	}
	response, err := http.DefaultTransport.RoundTrip(r) // redirects are part of the test
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func withKey(r *http.Request)    { r.Header.Set("X-Yiz-Ai-Key", testKey) }
func withCookie(r *http.Request) { r.AddCookie(&http.Cookie{Name: cookieName, Value: testKey}) }

func TestOnlyTheOwnerGetsIn(t *testing.T) {
	_, web, quit := testServer(t)
	for name, c := range map[string]struct {
		method, path string
		change       func(*http.Request)
		want         int
	}{
		"nobody sees the page":          {"GET", "/", nil, 403},
		"nobody sees the data":          {"GET", "/api/events", nil, 403},
		"nor the memories":              {"GET", "/api/memory", nil, 403},
		"a wrong key":                   {"GET", "/", func(r *http.Request) { r.Header.Set("X-Yiz-Ai-Key", "otra") }, 403},
		"a foreign domain":              {"GET", "/", func(r *http.Request) { withCookie(r); r.Host = "malo.example:7717" }, 403},
		"a foreign domain cannot ping":  {"GET", "/api/ping", func(r *http.Request) { r.Host = "malo.example:7717" }, 403},
		"the cookie opens the page":     {"GET", "/", withCookie, 200},
		"the cookie cannot give orders": {"POST", "/api/quit", withCookie, 403},
		"a made-up pass":                {"GET", "/entrar?p=x", nil, 403},
		"an empty pass":                 {"GET", "/entrar", nil, 403},
	} {
		if got := call(t, web, c.method, c.path, c.change); got.StatusCode != c.want {
			t.Errorf("%s: %d, want %d", name, got.StatusCode, c.want)
		}
	}
	if *quit {
		t.Fatal("a page turned the panel off")
	}
	if got := call(t, web, "POST", "/api/quit", withKey); got.StatusCode != 204 || !*quit {
		t.Fatalf("quit = %d", got.StatusCode)
	}
}

func TestPassWorksOnce(t *testing.T) {
	s, web, _ := testServer(t)
	get := func() string {
		body, _ := io.ReadAll(call(t, web, "POST", "/api/pass", withKey).Body)
		return string(body)
	}
	pass := get()
	first := call(t, web, "GET", "/entrar?p="+pass, nil)
	if first.StatusCode != 303 || len(first.Cookies()) != 1 || !first.Cookies()[0].HttpOnly || first.Cookies()[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("first = %d %v", first.StatusCode, first.Cookies())
	}
	if again := call(t, web, "GET", "/entrar?p="+pass, nil); again.StatusCode != 403 {
		t.Fatalf("the same pass worked twice: %d", again.StatusCode)
	}
	late := get()
	s.passes[late] = time.Now().Add(-time.Second)
	if got := call(t, web, "GET", "/entrar?p="+late, nil); got.StatusCode != 403 {
		t.Fatalf("an old pass worked: %d", got.StatusCode)
	}
}

func TestPageLoadsNothingFromOutside(t *testing.T) {
	_, web, _ := testServer(t)
	response := call(t, web, "GET", "/", withCookie)
	if policy := response.Header.Get("Content-Security-Policy"); !strings.HasPrefix(policy, "default-src 'none'") || strings.Contains(policy, "http") {
		t.Fatalf("policy = %q", policy)
	}
	for _, name := range []string{"index.html", "style.css", "fonts.css", "app.js", "scene.js"} {
		raw, err := webFiles.ReadFile("web/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "https://") {
			t.Errorf("%s names an address outside this machine", name)
		}
	}
}

func TestEventsSendWhatChanged(t *testing.T) {
	s, web, _ := testServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	response := call(t, web, "GET", "/api/events", func(r *http.Request) { withCookie(r); *r = *r.WithContext(ctx) })
	lines := bufio.NewScanner(response.Body)
	next := func() string {
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return data
			}
		}
		return ""
	}
	if first := next(); !strings.Contains(first, `"sessions":[]`) {
		t.Fatalf("first = %q", first)
	}
	put(t, filepath.Join(s.collect.home, ".claude/sessions/1.json"), `{"pid":1,"sessionId":"nueva","cwd":"/x","status":"idle"}`)
	s.collect.alive = func(int) bool { return true }
	s.look()
	if second := next(); !strings.Contains(second, `"nueva"`) {
		t.Fatalf("second = %q", second)
	}
}

func fakeMachine(t *testing.T, systemd bool) (home string, orders, started *[]string) {
	t.Helper()
	home, orders, started = t.TempDir(), &[]string{}, &[]string{}
	t.Setenv("YIZ_AI_PANEL_PORT", "1") // nothing answers there
	oldCtl, oldHas, oldSpawn := systemctl, hasSystemd, spawn
	t.Cleanup(func() { systemctl, hasSystemd, spawn = oldCtl, oldHas, oldSpawn })
	systemctl = func(args ...string) error { *orders = append(*orders, strings.Join(args, " ")); return nil }
	hasSystemd = func() bool { return systemd }
	spawn = func(program, _ string) error { *started = append(*started, program); return nil }
	return home, orders, started
}

func TestPanelStartsAtLoginAndLeavesNoTrace(t *testing.T) {
	home, orders, started := fakeMachine(t, true)
	if err := Enable(home, "/opt/mi app/yiz-ai", "1"); err != nil {
		t.Fatal(err)
	}
	unit, err := os.ReadFile(unitPath(home))
	if err != nil || !strings.Contains(string(unit), `ExecStart="/opt/mi app/yiz-ai" panel serve`) {
		t.Fatalf("unit = %q, %v", unit, err)
	}
	if got := strings.Join(*orders, ";"); got != "daemon-reload;enable "+unitName+";restart "+unitName || len(*started) != 0 {
		t.Fatalf("orders = %s, started = %v", got, *started)
	}
	if err := Remove(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(unitPath(home)); err == nil || Enabled(home) {
		t.Fatal("the service stayed")
	}
	if _, err := os.Stat(dir(home)); err == nil {
		t.Fatal("the folder stayed")
	}
}

func TestInstallerRespectsAPanelTurnedOff(t *testing.T) {
	home, _, started := fakeMachine(t, false)
	if err := EnableByDefault(home, "/bin/yiz-ai", "1"); err != nil || len(*started) != 1 {
		t.Fatalf("started = %v, %v", *started, err)
	}
	if err := Disable(home); err != nil {
		t.Fatal(err)
	}
	if err := EnableByDefault(home, "/bin/yiz-ai", "1"); err != nil || len(*started) != 1 || Enabled(home) {
		t.Fatalf("the installer turned it on again: %v, %v", *started, err)
	}
	if err := Enable(home, "/bin/yiz-ai", "1"); err != nil || len(*started) != 2 {
		t.Fatalf("the owner could not turn it on: %v, %v", *started, err)
	}
}

func TestSessionsReviveThePanel(t *testing.T) {
	home, _, started := fakeMachine(t, false)
	Check(home, "1", time.Now())
	if len(*started) != 0 {
		t.Fatal("a session started a panel nobody turned on")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	put(t, onPath(home), self+"\n")
	now := time.Now()
	Check(home, "1", now)
	Check(home, "1", now.Add(5*time.Second))
	if len(*started) != 1 {
		t.Fatalf("started %d times", len(*started))
	}
	Check(home, "1", now.Add(time.Minute))
	if len(*started) != 2 {
		t.Fatal("a dead panel was not revived")
	}
	put(t, onPath(home), "/otra/copia/yiz-ai\n")
	Check(home, "1", now.Add(5*time.Minute))
	if len(*started) != 2 {
		t.Fatal("another copy of yiz-ai touched the panel")
	}
}

// The owner's second trial on Windows: the command said that the panel was
// open, but the browser had ended with the command.
func TestThePanelOpensItsOwnPage(t *testing.T) {
	s := newServer(t.TempDir(), "1", "clave", 7717, func() {})
	old := browse
	t.Cleanup(func() { browse = old })
	var opened string
	works := true
	browse = func(url string) bool { opened = url; return works }
	order := func(key string) int {
		request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7717/api/open", nil)
		request.Header.Set("X-Yiz-Ai-Key", key)
		answer := httptest.NewRecorder()
		s.handler().ServeHTTP(answer, request)
		return answer.Code
	}
	if code := order("otra"); code != http.StatusForbidden || opened != "" {
		t.Fatalf("without the key: %d, opened %q", code, opened)
	}
	if code := order("clave"); code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	pass, ok := strings.CutPrefix(opened, "http://yiz-ai.localhost:7717/entrar?p=")
	if !ok || !s.spend(pass) {
		t.Fatalf("opened %q, which does not enter", opened)
	}
	if works = false; order("clave") != http.StatusInternalServerError {
		t.Fatal("a browser that did not open was reported as open")
	}
}
