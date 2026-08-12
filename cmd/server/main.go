package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/initialize"
	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/interface/httpui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	app, err := initialize.Build(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Service.Close()
	server := httpui.HTTPServer(app.ServerAddr, app.Handler())
	go func() {
		log.Printf("GitHub Zalo Bot listening on http://%s", app.ServerAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}
