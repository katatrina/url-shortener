package mail

import (
	"context"
	"log/slog"
)

// LogSender writes mails to the log instead of sending them. Local only:
// the log then holds addresses and codes.
type LogSender struct{}

func NewLogSender() *LogSender {
	return &LogSender{}
}

func (s *LogSender) Send(ctx context.Context, msg Message) error {
	slog.InfoContext(ctx, "mail not sent (log sender)",
		slog.String("to", msg.To),
		slog.String("subject", msg.Subject),
		slog.String("text", msg.Text),
	)
	return nil
}
