// Package message defines how the platform sends short messages to phones, by SMS or WhatsApp. No provider
// was chosen yet, so the only adapter is a simulator. See ADR-0026.
package message

import (
	"context"
	"strings"

	"github.com/pradiptac/socman/backend/internal/platform/mail"
)

// ErrRefused means that this number cannot be reached, so that trying again is pointless.
var ErrRefused = mail.ErrRefused

// Message is what one person gets.
type Message struct {
	// Key stays the same when the message is sent again, so that a provider can leave out the second one.
	Key      string
	To, Text string
}

// Sender is the port. A provider implements it once for each channel that it offers.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Simulator puts messages into the mailbox for tests instead of sending them. A number that ends in five
// zeros is refused, to see what happens then.
type Simulator struct {
	Channel string
	Mail    mail.Sender
}

func (s Simulator) Send(ctx context.Context, m Message) error {
	if strings.HasSuffix(m.To, "00000") {
		return ErrRefused
	}
	return s.Mail.Send(ctx, mail.Message{
		To: strings.TrimPrefix(m.To, "+") + "@" + s.Channel + ".example.com", Subject: s.Channel + " to " + m.To, Text: m.Text,
	})
}
