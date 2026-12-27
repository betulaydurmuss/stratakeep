package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/demo"
	"github.com/betulaydurmuss/stratakeep/internal/logging"
	"github.com/betulaydurmuss/stratakeep/internal/server"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

func init() {
	register(command{"serve", "look into a store in the browser", serveCmd})
}

func serveCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("serve", stderr, "[DIR]")
	opt := fs.store()
	write := fs.Bool("write", false, "permit changes to the store in DIR")
	addr := fs.String("addr", "127.0.0.1:8778", "panel listen address")
	listenAny := fs.Bool("listen-any", false, "permit a panel address other than loopback")
	token := fs.String("token", os.Getenv("STRATAKEEP_TOKEN"), "API token (default $STRATAKEEP_TOKEN)")
	logFormat := fs.String("log-format", "text", "log format: text or json")
	logLevel := fs.String("log-level", "info", "log level")
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(0, 1); err != nil {
		return err
	}
	if err := checkListen(*addr, *listenAny); err != nil {
		return err
	}
	if *listenAny && *token == "" {
		return errors.New("-listen-any needs -token (or $STRATAKEEP_TOKEN): anybody could read the store")
	}
	log, err := logging.New(stderr, *logFormat, *logLevel)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	so := server.Options{Log: log, Token: *token, Version: version}
	if len(fs.args) == 0 {
		db, sys, err := demo.Open(opt.Strategy)
		if err != nil {
			return err
		}
		defer db.Close()
		go demo.Live(ctx, db)
		so.DB, so.FS, so.Dir, so.Title, so.Write = db, sys, demo.Dir, "an example in memory", true
	} else {
		opt.MustExist, opt.ReadOnly, opt.Log = true, !*write, log
		db, err := stratakeep.Open(fs.args[0], opt)
		if err != nil {
			return err
		}
		defer db.Close()
		so.DB, so.FS, so.Dir, so.Title, so.Write = db, vfs.OS{}, fs.args[0], fs.args[0], *write
	}
	panel := server.New(so)
	srv := &http.Server{
		Handler:           panel,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	srv.RegisterOnShutdown(panel.Stop)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	link := panelURL(ln.Addr().String(), *token)
	log.Info("panel", "url", link)
	fmt.Fprintf(stdout, "panel: %s\n", link)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err = <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// checkListen refuses an address outside loopback unless allowed.
func checkListen(addr string, anyAddr bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if anyAddr || strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("refusing to listen on %q: use a loopback address or pass -listen-any", addr)
}

func panelURL(addr, token string) string {
	u := url.URL{Scheme: "http", Host: addr, Path: "/"}
	if token != "" {
		u.RawQuery = url.Values{"token": {token}}.Encode()
	}
	return u.String()
}
