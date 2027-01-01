package util

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const maxWebhookRetries = 3

var webhookClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func SendJSONWebhook(webhookURL string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	var lastErr error
	retryDelay := time.Second
	for attempt := range maxWebhookRetries + 1 {
		if attempt > 0 {
			retryDelay *= 2
			time.Sleep(retryDelay)
		}

		resp, err := webhookClient.Post(webhookURL, "application/json", bytes.NewReader(data))
		if err != nil {
			// net/http transport errors may contain the webhook token in the URL.
			lastErr = errors.New("webhook transport failed")
			continue
		}
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Errorf("webhook redirects are not allowed (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("webhook returned status code: %d", resp.StatusCode)
			continue
		}
		return nil
	}

	return fmt.Errorf("webhook failed after %d retries: %w", maxWebhookRetries, lastErr)
}
