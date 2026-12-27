package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/bench"
	"github.com/betulaydurmuss/stratakeep/internal/inspect"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
)

const maxBody = 1 << 20

// body reads the body of a request.
func body(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		code := http.StatusBadRequest
		if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
			code = http.StatusRequestEntityTooLarge
		}
		writeError(w, code, "the request cannot be read")
		return false
	}
	return true
}

// answer writes a value, or what went wrong.
func answer(w http.ResponseWriter, v any, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		writeError(w, http.StatusNotFound, "no such file any more")
	case err != nil:
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeJSON(w, http.StatusOK, v)
	}
}

func (s *Server) meta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.opt.Version, "title": s.opt.Title, "write": s.opt.Write,
		"recovered": s.opt.DB.Recovered(), "loads": bench.Workloads,
	})
}

// live streams the state of the store whenever it changes.
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var last []byte
	for quiet := 0; ; quiet++ {
		now, err := json.Marshal(s.opt.DB.Stats())
		if err != nil {
			return
		}
		text := ""
		switch {
		case string(now) != string(last):
			last, text, quiet = now, fmt.Sprintf("data: %s\n\n", now), 0
		case quiet > 40:
			text, quiet = ": still here\n\n", 0
		}
		if text != "" {
			if _, err := w.Write([]byte(text)); err != nil || out.Flush() != nil {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.stop:
			return
		case <-tick.C:
		}
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	writeJSON(w, http.StatusOK, s.opt.DB.Events(after))
}

// keyParam reads a key from the address: as text, or with 64 behind the name
// as base64.
func keyParam(r *http.Request, name string) ([]byte, error) {
	q := r.URL.Query()
	if s := q.Get(name + "64"); s != "" {
		return base64.StdEncoding.DecodeString(s)
	}
	return []byte(q.Get(name)), nil
}

func (s *Server) explain(w http.ResponseWriter, r *http.Request) {
	k, err := keyParam(r, "key")
	if err != nil {
		answer(w, nil, err)
		return
	}
	p, err := s.opt.DB.Explain(k)
	answer(w, map[string]any{"key": k, "path": p}, err)
}

type pair struct {
	Key   []byte `json:"key"`
	Value []byte `json:"value"`
	// Size is that of the whole value, which may be cut.
	Size int `json:"size"`
}

const (
	pageKeys  = 30
	showValue = 2000
)

// keys returns a page of keys with a prefix: those after a key, or with back
// those before it.
func (s *Server) keys(w http.ResponseWriter, r *http.Request) {
	prefix, err := keyParam(r, "prefix")
	at, err2 := keyParam(r, "at")
	if err = errors.Join(err, err2); err != nil {
		answer(w, nil, err)
		return
	}
	back := r.URL.Query().Get("back") != ""
	lower, upper := stratakeep.Prefix(prefix)
	if len(at) > 0 {
		if back {
			upper = at
		} else {
			lower = append(slices.Clone(at), 0)
		}
	}
	it, err := s.opt.DB.Iter(lower, upper)
	if err != nil {
		answer(w, nil, err)
		return
	}
	start, step := it.First, it.Next
	if back {
		start, step = it.Last, it.Prev
	}
	list := []pair{}
	for start(); it.Valid() && len(list) < pageKeys; step() {
		v := it.Value()
		list = append(list, pair{it.Key(), v[:min(len(v), showValue)], len(v)})
	}
	more := it.Valid()
	if back {
		slices.Reverse(list)
	}
	answer(w, map[string]any{"keys": list, "more": more}, it.Close())
}

// may reports whether the store can be changed, and says so if not.
func (s *Server) may(w http.ResponseWriter) bool {
	if !s.opt.Write {
		writeError(w, http.StatusForbidden, "the panel was started without -write")
	}
	return s.opt.Write
}

func (s *Server) write(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key    []byte `json:"key"`
		Value  []byte `json:"value"`
		Delete bool   `json:"delete"`
	}
	if !s.may(w) || !body(w, r, &in) {
		return
	}
	var b stratakeep.Batch
	if in.Delete {
		b.Delete(in.Key)
	} else {
		b.Put(in.Key, in.Value)
	}
	err := s.opt.DB.Write(&b)
	answer(w, map[string]bool{"ok": true}, err)
}

func (s *Server) compact(w http.ResponseWriter, _ *http.Request) {
	if s.may(w) {
		answer(w, map[string]bool{"ok": true}, s.opt.DB.Compact())
	}
}

func (s *Server) table(w http.ResponseWriter, r *http.Request) {
	num, err := strconv.ParseUint(r.URL.Query().Get("num"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "num: want the number of a table")
		return
	}
	t, err := inspect.OpenTable(s.opt.FS, filepath.Join(s.opt.Dir, manifest.TableName(num)), 40)
	if err != nil {
		answer(w, nil, err)
		return
	}
	for i := range t.Entries {
		t.Entries[i].Value = t.Entries[i].Value[:min(len(t.Entries[i].Value), showValue)]
	}
	answer(w, t, nil)
}

// log shows the end of the newest log, and of the manifest.
func (s *Server) log(w http.ResponseWriter, _ *http.Request) {
	names, err := s.opt.FS.List(s.opt.Dir)
	if err != nil {
		answer(w, nil, err)
		return
	}
	logs := []string{}
	for _, n := range names {
		if _, ext, ok := manifest.Parse(n); ok && ext == manifest.LogExt {
			logs = append(logs, n)
		}
	}
	out := map[string]any{"logs": logs}
	if len(logs) > 0 {
		l, err := inspect.OpenLog(s.opt.FS, filepath.Join(s.opt.Dir, logs[len(logs)-1]), 25, nil)
		if err != nil {
			answer(w, nil, err)
			return
		}
		out["log"] = l
	}
	edits := []manifest.Edit{}
	_, num, err := manifest.Read(s.opt.FS, s.opt.Dir, func(e manifest.Edit) {
		if edits = append(edits, e); len(edits) > 15 {
			edits = edits[1:]
		}
	})
	out["manifest"], out["edits"] = manifest.Name(num), edits
	answer(w, out, err)
}
