package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"naokiagents/service/adapters/httpapi/platform"
	"naokiagents/service/core/application/library/pushdispatch"
	resolveforrepo "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/presentation/service/internal/bootstrap"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func main() {
	cfg := config.LoadBoot()

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	deps, err := bootstrap.Bootstrap(cfg, workerCtx)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	cfg = deps.Config
	if resolveforrepo.DevSkipRepoBlob != "" {
		log.Printf("naoki: DevSkipRepoBlob=%q (resolve GitHub blob skipped for this build)", resolveforrepo.DevSkipRepoBlob)
	}

	if deps.Infra.GitHubPushInbox != nil {
		go func() {
			pushdispatch.StartPushWorker(workerCtx, deps.Infra.GitHubPushInbox)
		}()
	}
	workersDone := make(chan struct{})
	if deps.Infra.WorkerPool != nil {
		go func() {
			defer close(workersDone)
			deps.Infra.WorkerPool.Run(workerCtx)
		}()
	} else {
		close(workersDone)
	}
	if deps.Infra.Reaper != nil {
		go deps.Infra.Reaper.Run(workerCtx)
	}
	if deps.Infra.StorageReaper != nil {
		go deps.Infra.StorageReaper.Run(workerCtx)
	}
	if deps.Infra.LLMUsageReaper != nil {
		go deps.Infra.LLMUsageReaper.Run(workerCtx)
	}
	if deps.Infra.MemoryReaper != nil {
		go deps.Infra.MemoryReaper.Run(workerCtx)
	}
	if deps.Infra.MemoryPromoter != nil {
		go deps.Infra.MemoryPromoter.Run(workerCtx)
	}
	if deps.Infra.SupabaseReconciler != nil {
		go deps.Infra.SupabaseReconciler.Run(workerCtx)
	}

	mux := http.NewServeMux()
	bootstrap.ConfigureHTTPMux(mux, deps)
	handler := http.Handler(mux)
	if deps.Infra.EnvironmentProxy != nil {
		handler = deps.Infra.EnvironmentProxy.Wrap(mux)
	}

	serverCfg := platform.ServerConfig{
		Addr:        cfg.Application.Port,
		ReadTimeout: 15 * time.Second,
		// Interactive session SSE can run for MaxMinutesTimeout (default 10m).
		// A non-zero WriteTimeout bounds the entire response and kills long turns
		// (~90s historically), leaving send leases held and the UI stuck on Working.
		WriteTimeout: 0,
	}
	srv := platform.NewServer(serverCfg, handler)

	go func() {
		if deps.Infra.EnvironmentReaper != nil {
			deps.Infra.EnvironmentReaper.Run(workerCtx)
		}
	}()

	go func() {
		addr := serverCfg.Addr
		if len(cfg.Application.TLSCert) > 0 && len(cfg.Application.TLSKey) > 0 {
			cert, err := tls.X509KeyPair(cfg.Application.TLSCert, cfg.Application.TLSKey)
			if err != nil {
				log.Fatalf("tls: %v", err)
			}
			// Go enables HTTP/2 by default on TLS. Under H2, Nuxt/Vite `/_nuxt/@fs/...`
			// module fan-out (hundreds of concurrent streams) intermittently gets
			// upstream Vite 404s through this reverse proxy; the same URLs are fine
			// over HTTP/1.1 (verified with Chrome --disable-http2). Prefer h1 until
			// the H2 proxy path is fixed.
			srv.TLSConfig = &tls.Config{
				Certificates: []tls.Certificate{cert},
				NextProtos:   []string{"http/1.1"},
			}
			fmt.Printf("Service API listening on %s (TLS)\n", addr)
			if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
				log.Fatalf("listen: %v", err)
			}
			return
		}
		fmt.Printf("Service API listening on %s\n", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("Shutting down server...")
	workerCancel()
	select {
	case <-workersDone:
	case <-time.After(5 * time.Second):
	}

	shCtx, shCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shCancel()
	if err := srv.Shutdown(shCtx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
	if err := deps.Close(); err != nil {
		log.Printf("dependencies close: %v", err)
	}
	fmt.Println("Server stopped")
}
