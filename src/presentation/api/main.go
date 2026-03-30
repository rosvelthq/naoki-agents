package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	env := LoadEnv()

	accountID, _, db, registry, schemaStore, llm, cleanup, err := WireProject(env)
	if err != nil {
		log.Fatalf("wire: %v", err)
	}
	defer cleanup()

	pctx := projectContext{
		env:         env,
		accountID:   accountID,
		db:          db,
		schemaStore: schemaStore,
		llm:         llm,
	}

	mux := http.NewServeMux()

	h := NewProjectHandler(registry, pctx)
	mux.HandleFunc("POST /v1/projects", h.Projects)
	mux.HandleFunc("POST /v1/projects/{name}", h.Show)
	mux.HandleFunc("DELETE /v1/projects/{name}", h.Delete)
	mux.HandleFunc("POST /v1/projects/{name}/directives", h.AddDirectives)
	mux.HandleFunc("POST /v1/projects/{name}/directives/list", h.ListDirectives)
	mux.HandleFunc("POST /v1/projects/{name}/directives/remove", h.RemoveDirectives)
	mux.HandleFunc("POST /v1/projects/{name}/repositories", h.Repositories)
	mux.HandleFunc("POST /v1/projects/{name}/repositories/remove", h.RemoveRepositories)
	mux.HandleFunc("POST /v1/projects/{name}/isstrackers", h.Isstrackers)
	mux.HandleFunc("POST /v1/projects/{name}/isstrackers/remove", h.RemoveIsstrackers)

	addr := env.APIAddr
	if addr == "" {
		addr = ":8080"
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		fmt.Printf("API server listening on %s\n", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
	fmt.Println("Server stopped")
}
