package domain

import (
	"context"
	"encoding/json"
)

type ZaloGateway interface {
	StartQRLogin(context.Context) error
	LoginStatus(context.Context) (LoginStatus, error)
	LoginWithCredentials(context.Context, json.RawMessage) error
	ExportCredentials(context.Context) (json.RawMessage, error)
	Groups(context.Context) ([]Group, error)
	SendGroupMessage(context.Context, string, string) error
	Close() error
}

type EventFormatter interface {
	Format(event string, payload []byte) (Notification, error)
}
