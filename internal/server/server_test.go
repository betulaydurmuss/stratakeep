package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// start returns a panel of a store with 100 keys in a table and one key in
// the log.
func start(t *testing.T, opt Options) *Server {
	t.Helper()
	sys := vfs.NewMem()
	db, err := stratakeep.OpenOn(sys, "d", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for i := range 100 {
		if err := db.Put(fmt.Appendf(nil, "key%02d", i), []byte("value")); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Flush(); err != nil {
		t.Fatal(err)
	}
	_ = db.Put([]byte("log\xff"), nil)
	opt.DB, opt.FS, opt.Dir, opt.Title = db, sys, "d", "test"
	return New(opt)
}

// send sends a request; an empty body makes it a GET.
func send(t *testing.T, s http.Handler, path, body string, change func(*http.Request)) (int, string) {
	t.Helper()
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	r := httptest.NewRequest(method, "http://127.0.0.1:8778"+path, strings.NewReader(body))
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func answers(t *testing.T, s http.Handler, path, body string, code int, want ...string) {
	t.Helper()
	got, text := send(t, s, path, body, nil)
	if got != code {
		t.Errorf("%s %s: %d %.300s", path, body, got, text)
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s %s: no %s in %.900s", path, body, w, text)
		}
	}
}

func TestRead(t *testing.T) {
	s := start(t, Options{Version: "v1"})
	answers(t, s, "/api/meta", "", 200, `"version":"v1"`, `"title":"test"`, `"write":false`, `"random"`)
	answers(t, s, "/api/events", "", 200, `"kind":"flush"`)
	answers(t, s, "/api/events?after=1", "", 200, "[]")
	answers(t, s, "/api/explain?key=key07", "", 200, `"found":true`, `"result":"value"`, `"level":-1`)
	answers(t, s, "/api/explain?key64=bG9n/w==", "", 200, `"found":true`)
	answers(t, s, "/api/explain?key64=!", "", 422)
	answers(t, s, "/healthz", "", 200, "ok")
	answers(t, s, "/", "", 200, "stratakeep")
}

func TestKeys(t *testing.T) {
	s := start(t, Options{})
	page := func(q string) (first, last string, n int, more bool) {
		t.Helper()
		var x struct {
			Keys []pair
			More bool
		}
		code, text := send(t, s, "/api/keys?"+q, "", nil)
		if err := json.Unmarshal([]byte(text), &x); err != nil || code != 200 {
			t.Fatal(code, err)
		}
		if n = len(x.Keys); n == 0 {
			return "", "", 0, x.More
		}
		return string(x.Keys[0].Key), string(x.Keys[n-1].Key), n, x.More
	}
	for q, want := range map[string]string{
		"": "key00 key29 30 true", "prefix=key9": "key90 key99 10 false", "prefix=key&at=key29": "key30 key59 30 true",
		"prefix=key&at=key40&back=1": "key10 key39 30 true", "at=key05&back=1": "key00 key04 5 false", "at=key98": "key99 log\xff 2 false", "prefix=x": "  0 false",
	} {
		first, last, n, more := page(q)
		if got := fmt.Sprint(first, " ", last, " ", n, " ", more); got != want {
			t.Errorf("%s: %q, want %q", q, got, want)
		}
	}
}

func TestWrite(t *testing.T) {
	s := start(t, Options{})
	answers(t, s, "/api/write", `{"key":"YQ=="}`, 403, "without -write")
	answers(t, s, "/api/compact", `{}`, 403)
	s = start(t, Options{Write: true})
	answers(t, s, "/api/write", `{"key":"YQ==","value":"Yg=="}`, 200)
	answers(t, s, "/api/explain?key=a", "", 200, `"value":"Yg=="`)
	answers(t, s, "/api/write", `{"key":"YQ==","delete":true}`, 200)
	answers(t, s, "/api/explain?key=a", "", 200, `"found":false`, "deleted")
	answers(t, s, "/api/compact", `{}`, 200)
	answers(t, s, "/api/write", `{`, 400, "cannot be read")
	answers(t, s, "/api/write", `{"key":"`+strings.Repeat("a", maxBody)+`"}`, 413)
}

func TestFiles(t *testing.T) {
	s := start(t, Options{})
	num := s.opt.DB.Stats().Levels[0].Runs[0].Files[0].Num
	answers(t, s, fmt.Sprint("/api/table?num=", num), "", 200, `"entries":100`, `"blocks":[`, `"key":"a2V5MDA="`)
	answers(t, s, "/api/table?num=999", "", 404, "no such file")
	answers(t, s, "/api/table?num=x", "", 400)
	answers(t, s, "/api/log", "", 200, `"writes":1`, "MANIFEST-", `"edits":[`)
}

func TestLab(t *testing.T) {
	s := start(t, Options{})
	for _, load := range []string{"random", "read"} {
		answers(t, s, "/api/load", `{"workload":"`+load+`","ops":3000,"keys":3000,"value_bytes":50}`, 200, `"strategy":"leveled"`, `"strategy":"tiered"`, `"p99_ns"`)
	}
	answers(t, s, "/api/load", `{"workload":"random","ops":3000000,"keys":3000}`, 422, "at most")
	answers(t, s, "/api/load", `{"workload":"x","ops":1,"keys":1}`, 422, "want one of")
	answers(t, s, "/api/crash", `{"writes":20,"strategy":"tiered"}`, 200, `"points":[`, `"acked"`)
	answers(t, s, "/api/crash", `{"writes":5000}`, 422)
	s.busy.Lock()
	answers(t, s, "/api/crash", `{"writes":20}`, 409)
	s.busy.Unlock()
}

func TestLive(t *testing.T) {
	s := start(t, Options{})
	web := httptest.NewServer(s)
	defer web.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, web.URL+"/api/live", http.NoBody)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	next := func() string {
		for lines.Scan() {
			if line, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return line
			}
		}
		return ""
	}
	if line := next(); !strings.Contains(line, `"seq":101`) {
		t.Error(line)
	}
	_ = s.opt.DB.Put([]byte("more"), nil)
	if line := next(); !strings.Contains(line, `"seq":102`) {
		t.Error(line)
	}
	s.Stop()
	s.Stop()
	if line := next(); line != "" || ctx.Err() != nil {
		t.Error("the stream goes on", line)
	}
}

func TestGuard(t *testing.T) {
	open, locked := start(t, Options{Write: true}), start(t, Options{Write: true, Token: "secret"})
	for _, x := range []struct {
		name   string
		s      http.Handler
		code   int
		change func(*http.Request)
	}{
		{"loopback", open, 200, nil},
		{"other name", open, 403, func(r *http.Request) { r.Host = "panel.example.com" }},
		{"other site", open, 403, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"no token", locked, 401, nil},
		{"wrong token", locked, 401, func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }},
		{"token", locked, 200, func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret"); r.Host = "panel.example.com" }},
	} {
		if code, body := send(t, x.s, "/api/write", `{"key":"YQ=="}`, x.change); code != x.code || !json.Valid([]byte(body)) {
			t.Errorf("%s: %d %s", x.name, code, body)
		}
	}
	if code, _ := send(t, locked, "/api/meta?token=secret", "", nil); code != 200 {
		t.Error("the token in the address")
	}
}

func TestHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	start(t, Options{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	if h := w.Header(); !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") || h.Get("X-Frame-Options") != "DENY" {
		t.Errorf("%v", h)
	}
}
