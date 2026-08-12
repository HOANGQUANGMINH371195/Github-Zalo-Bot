package domain

import "encoding/json"

type BotConfig struct {
	Version         int             `json:"version"`
	Repository      string          `json:"repository"`
	Branches        []string        `json:"branches,omitempty"`
	Events          []string        `json:"events,omitempty"`
	GroupID         string          `json:"groupId"`
	WebhookSecret   string          `json:"webhookSecret"`
	ZaloCredentials json.RawMessage `json:"zaloCredentials"`
}

type Group struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
}

type LoginStatus struct {
	Status      string `json:"status"`
	QRImage     string `json:"qrImage,omitempty"`
	AccountName string `json:"accountName,omitempty"`
	Error       string `json:"error,omitempty"`
}

type Notification struct {
	Repository string
	Branch     string
	Event      string
	Message    string
}
