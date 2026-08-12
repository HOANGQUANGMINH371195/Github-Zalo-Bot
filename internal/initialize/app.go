package initialize

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/application"
	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/infrastructure/bundle"
	githubadapter "github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/infrastructure/github"
	zaloadapter "github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/infrastructure/zalo"
	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/interface/httpui"
)

type App struct {
	Service    *application.Service
	ServerAddr string
	Password   string
}

func Build(ctx context.Context) (*App, error) {
	password := strings.TrimSpace(os.Getenv("SETUP_PASSWORD"))
	if len(password) < 12 {
		return nil, fmt.Errorf("SETUP_PASSWORD phải có ít nhất 12 ký tự")
	}
	encryptionKey := strings.TrimSpace(os.Getenv("BUNDLE_ENCRYPTION_KEY"))
	codec, err := bundle.New(encryptionKey)
	if err != nil {
		return nil, err
	}
	bridgePort := 39001
	if raw := os.Getenv("ZALO_BRIDGE_PORT"); raw != "" {
		if value, parseErr := strconv.Atoi(raw); parseErr == nil {
			bridgePort = value
		}
	}
	bridge, err := zaloadapter.Start(ctx, envOr("ZALO_BRIDGE_SCRIPT", "bridge/server.mjs"), bridgePort)
	if err != nil {
		return nil, err
	}
	var config *domain.BotConfig
	if raw := strings.TrimSpace(os.Getenv("BOT_CONFIG_BUNDLE")); raw != "" {
		decoded, decodeErr := codec.Decode(raw)
		if decodeErr != nil {
			_ = bridge.Close()
			return nil, decodeErr
		}
		config = &decoded
	}
	service := application.New(bridge, githubadapter.Formatter{}, codec, config)
	if err := service.Start(ctx); err != nil {
		log.Printf("Không thể dùng lại phiên Zalo; mở trang setup để quét QR mới: %v", err)
	}
	port := envOr("PORT", "10000")
	return &App{Service: service, ServerAddr: "0.0.0.0:" + port, Password: password}, nil
}

func (a *App) Handler() http.Handler { return httpui.New(a.Service, a.Password) }

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
