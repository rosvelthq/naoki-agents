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

	"naokiagents/service/adapters/httpapi/platform"
)

func main() {
	cfg := LoadConfig()

	deps, err := Bootstrap(cfg)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}

	mux := http.NewServeMux()

	authHandler := platform.NewAuthHandler(deps.AuthProvider, deps.Register)
	projectsHandler := platform.NewProjectsHandler(
		deps.CreateProject, deps.ListProjects, deps.GetProject, deps.DeleteProject,
		deps.AddRepos, deps.ListRepos, deps.RemoveRepos,
		deps.AddTrackers, deps.ListTrackers, deps.RemoveTrackers,
		deps.AddDirectives, deps.ListDirectives, deps.RemoveDirectives,
	)
	authMw := platform.AuthMiddleware(deps.AuthProvider)

	platform.RegisterRoutes(mux, authHandler, projectsHandler, authMw)

	serverCfg := platform.ServerConfig{
		Addr:         cfg.Addr,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}
	srv := platform.NewServer(serverCfg, mux)

	go func() {
		fmt.Printf("Service API listening on %s\n", serverCfg.Addr)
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
