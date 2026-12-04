// Package push sends alert notifications through APNs (iOS) and FCM (Android).
package push

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"goodwind/api/internal/domain"
)

// Message is the payload common to both providers.
type Message struct {
	Title string
	Body  string
	Data  map[string]string
}

var (
	// ErrInvalidToken means the device token is gone for good. The caller removes the device.
	ErrInvalidToken = errors.New("push token is invalid")
	// ErrTransient means a retry later may succeed.
	ErrTransient = errors.New("push transient failure")
)

// Sender sends one message to one device token.
type Sender interface {
	Send(ctx context.Context, token string, msg Message) error
}

// Router picks the sender for each platform.
type Router struct {
	IOS     Sender
	Android Sender
}

// Send routes by platform.
func (r Router) Send(ctx context.Context, d domain.Device, msg Message) error {
	switch d.Platform {
	case domain.PlatformIOS:
		return r.IOS.Send(ctx, d.PushToken, msg)
	case domain.PlatformAndroid:
		return r.Android.Send(ctx, d.PushToken, msg)
	}
	return fmt.Errorf("unknown platform %q", d.Platform)
}

// LogSender writes messages to the log instead of sending them (PUSH_DRY_RUN).
type LogSender struct {
	Log *slog.Logger
}

// Send logs the message.
func (l LogSender) Send(_ context.Context, token string, msg Message) error {
	l.Log.Info("push dry run", "token_suffix", tail(token), "title", msg.Title, "body", msg.Body)
	return nil
}

func tail(s string) string {
	if len(s) <= 6 {
		return "******"
	}
	return s[len(s)-6:]
}
