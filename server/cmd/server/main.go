package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sync-party-template/server/internal/rooms"
	"sync-party-template/server/internal/server"
)

// main is the entry point for the Go server. Go programs always start
// from a function named main in package main.
func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	roomManager := rooms.NewInMemoryRoomManager()
	hub := server.NewHub(roomManager)
	go hub.Run()

	srv := server.NewServer(roomManager, hub, server.NewGorillaUpgrader())
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("server listening on http://localhost:%s", port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	// Wait for Ctrl+C and shut down gracefully.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	hub.Stop()
	log.Println("server stopped")
}
