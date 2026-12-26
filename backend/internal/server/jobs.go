package server

import (
	"context"
	"errors"
	"maps"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/club"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/hr"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/integration"
	"github.com/pradiptac/socman/backend/internal/maintenance"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/message"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/push"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/procurement"
	"github.com/pradiptac/socman/backend/internal/reporting"
	"github.com/pradiptac/socman/backend/internal/subscription"
	"github.com/pradiptac/socman/backend/internal/support"
)

// Jobs is the background work of all modules.
type Jobs struct {
	Handlers map[string]outbox.Handler
	files    document.Store
}

// NewJobs connects the modules to the services that the installation uses.
func NewJobs(cfg config.Config, db *database.DB, hasher *secure.Hasher, sender mail.Sender) (Jobs, error) {
	box, err := secure.NewBox(cfg.EncryptionKey)
	if err != nil {
		return Jobs{}, err
	}
	keys, err := secure.NewPushKeys(cfg.EncryptionKey)
	if err != nil {
		return Jobs{}, err
	}
	files, err := document.NewS3(document.S3Config(cfg.Storage))
	if err != nil {
		return Jobs{}, err
	}
	var scanner document.Scanner = document.SimulatedScanner{}
	if cfg.ClamAVAddr != "" {
		scanner = document.ClamAV{Addr: cfg.ClamAVAddr}
	}
	out := notification.Channels{Mail: sender, Box: box, PublicURL: cfg.PublicURL, Push: push.Web{Keys: keys, About: cfg.PublicURL.String()}}
	if cfg.PushProvider == config.Simulator {
		out.Push = push.Simulator{Mail: sender}
	}
	if cfg.SMSProvider == config.Simulator {
		out.SMS = message.Simulator{Channel: notification.SMS, Mail: sender}
	}
	if cfg.WhatsAppProvider == config.Simulator {
		out.WhatsApp = message.Simulator{Channel: notification.WhatsApp, Mail: sender}
	}

	handlers := identity.NewService(db, hasher, box, cfg.PublicURL).Handlers(sender)
	for _, more := range []map[string]outbox.Handler{
		notification.Handlers(out), document.Handlers(files, scanner), approval.Handlers(), maintenance.Handlers(), finance.Handlers(),
		club.Handlers(), procurement.Handlers(), hr.Handlers(), reporting.Handlers(files),
		subscription.Handlers(sender, cfg.PublicURL), support.Handlers(sender, cfg.PublicURL),
	} {
		maps.Copy(handlers, more)
	}
	return Jobs{handlers, files}, nil
}

// Watch looks for what has stopped: devices that nobody hears any more.
func (Jobs) Watch(ctx context.Context, q *dbgen.Queries) error { return integration.Watch(ctx, q) }

// Sweep deletes what has expired, and queues the daily work of each account where a new day has begun.
func (j Jobs) Sweep(ctx context.Context, q *dbgen.Queries) error {
	_, keysErr := q.PurgeExpiredIdempotencyKeys(ctx)
	_, throttleErr := q.PurgeExpiredThrottles(ctx)
	_, devicesErr := q.PurgePushDevices(ctx)
	return errors.Join(keysErr, throttleErr, devicesErr, reporting.RemoveExpired(ctx, q, j.files), subscription.NewDays(ctx, q))
}
