package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"additiongame/internal/room"
	"additiongame/internal/transport"
)

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:8080", "HTTP/WS listen address (use 0.0.0.0:8080 for LAN)")
	turnTimeout := flag.Duration("turn-timeout", 30*time.Second, "per-action timeout")
	rescueTimeout := flag.Duration("rescue-timeout", 15*time.Second, "dying rescue timeout")
	maxRooms := flag.Int("max-rooms", 100, "maximum concurrent rooms")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mgr := room.NewManager(*maxRooms, room.Config{
		TurnTimeout:   *turnTimeout,
		RescueTimeout: *rescueTimeout,
	})
	srv := transport.NewServer(mgr)

	httpServer := &http.Server{
		Addr:              *listenAddr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("addition-server listening", "addr", *listenAddr, "maxRooms", *maxRooms)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server listen failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down addition-server")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutCtx)
	mgr.CloseAll()
}
