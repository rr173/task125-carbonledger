// Command task125-carbonledger runs the carbon emissions accounting & allowance
// trading engine either as an HTTP service or in --smoke-test mode (which
// exercises the full business loop in-process against an in-memory SQLite and
// exits).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"task125-carbonledger/internal/allowance"
	"task125-carbonledger/internal/audit"
	"task125-carbonledger/internal/compliance"
	"task125-carbonledger/internal/eflib"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/httpapi"
	"task125-carbonledger/internal/offset"
	"task125-carbonledger/internal/plan"
	"task125-carbonledger/internal/report"
	"task125-carbonledger/internal/scheme"
	"task125-carbonledger/internal/selfcheck"
	"task125-carbonledger/internal/store"
	"task125-carbonledger/internal/trade"
	"task125-carbonledger/internal/verify"
	"task125-carbonledger/internal/webfs"
)

// webFS is the embedded static frontend (native HTML/CSS/JS, no build step).
// The embed lives in package webfs so the selfcheck can serve the same page.
var webFS = webfs.HTTPFS()

// buildServices wires all business services to a store. Used by both the HTTP
// server and the smoke test (against an in-memory store).
func buildServices(st *store.Store) httpapi.Services {
	sch := scheme.New(st)
	fs := facility.New(st)
	allow := allowance.New(st)
	cs := compliance.NewWithAux(st, sch, offset.New(st))
	tr := trade.New(st, allow.TradeSettle)
	ofs := offset.New(st)
	efs := eflib.New(st)
	ver := verify.New(st)
	aud := audit.New(st)
	pln := plan.New(st)
	rp := report.New(st)
	return httpapi.Services{
		Store: st, Facilities: fs, Compliance: cs, Trades: tr, Offsets: ofs,
		EFs: efs, Schemes: sch, Verifiers: ver, Audit: aud, Planning: pln,
		Reports: rp, Allowance: allow,
	}
}

func main() {
	smoke := flag.Bool("smoke-test", false, "run self-check and exit")
	dbPath := flag.String("db", "carbonledger.db", "SQLite database file path")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	if *smoke {
		selfcheck.RunAndExit()
		return
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	svc := buildServices(st)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.NewMux(svc, webFS),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("task125-carbonledger %s listening on %s (db=%s)", httpapi.Version, *addr, *dbPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	_ = fmt.Sprintf
}
