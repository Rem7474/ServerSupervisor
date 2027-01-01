package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/serversupervisor/server/internal/config"
)

func (n *notifier) SendNtfy(cfg *config.Config, url, title, msg, click string) error {
	if url == "" {
		return fmt.Errorf("ntfy: URL is empty")
	}

	client := &http.Client{Timeout: 10 * time.Second}
	payload, _ := json.Marshal(map[string]string{
		"message": msg,
	})

	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if title != "" {
		req.Header.Set("Title", title)
	}

	if click != "" {
		req.Header.Set("Click", click)
	}

	// Add Authorization header if token is configured (e.g., "Bearer <token>")
	if cfg.NtfyAuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.NtfyAuthToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		slog.Error("notify: ntfy failed", slog.Any("err", err))
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return nil
}
