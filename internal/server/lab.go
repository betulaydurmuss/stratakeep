package server

import (
	"errors"
	"net/http"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/bench"
	"github.com/betulaydurmuss/stratakeep/internal/crash"
)

// alone lets one experiment run at a time. They use stores of their own in
// memory, never the one that is shown.
func (s *Server) alone(w http.ResponseWriter) bool {
	if s.busy.TryLock() {
		return true
	}
	writeError(w, http.StatusConflict, "another run is not finished yet")
	return false
}

const (
	maxOps    = 200000
	maxValue  = 1000
	maxWrites = 400
)

// load puts the same load on a store of each strategy.
func (s *Server) load(w http.ResponseWriter, r *http.Request) {
	var c bench.Config
	if !body(w, r, &c) {
		return
	}
	c.Workers = 2
	if err := c.Check(); err != nil || c.Ops > maxOps || c.Keys > maxOps || c.ValueBytes > maxValue {
		answer(w, nil, errors.Join(err, errors.New("at most 200000 operations and keys, and 1000 bytes per value")))
		return
	}
	if !s.alone(w) {
		return
	}
	defer s.busy.Unlock()
	list := []map[string]any{}
	for _, strategy := range []string{stratakeep.Leveled, stratakeep.Tiered} {
		res, stats, err := try(r, c, strategy)
		if err != nil {
			answer(w, nil, err)
			return
		}
		list = append(list, map[string]any{"strategy": strategy, "result": res, "bytes": stats.Bytes(), "tables": stats.Tables()})
	}
	answer(w, list, r.Context().Err())
}

func try(r *http.Request, c bench.Config, strategy string) (res bench.Result, st stratakeep.Stats, err error) {
	db, err := stratakeep.OpenMemory(&stratakeep.Options{
		Strategy: strategy, NoSync: true, MemtableBytes: 256 << 10, TableBytes: 256 << 10, LevelBytes: 1 << 20, Growth: 8, CacheBytes: 2 << 20,
	})
	if err != nil {
		return res, st, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if w, _ := bench.Find(c.Workload); w.Reads {
		fill := c
		fill.Workload, fill.Ops = "random", c.Keys
		if _, err := bench.Run(r.Context(), db, fill, nil); err != nil {
			return res, st, err
		}
		if err := db.Settle(); err != nil {
			return res, st, err
		}
	}
	if res, err = bench.Run(r.Context(), db, c, nil); err != nil {
		return res, st, err
	}
	err = db.Settle()
	return res, db.Stats(), err
}

func (s *Server) crash(w http.ResponseWriter, r *http.Request) {
	var c crash.Config
	if !body(w, r, &c) {
		return
	}
	if c.Writes > maxWrites {
		answer(w, nil, errors.New("at most 400 batches"))
		return
	}
	if !s.alone(w) {
		return
	}
	defer s.busy.Unlock()
	res, err := crash.Run(c)
	answer(w, res, err)
}
