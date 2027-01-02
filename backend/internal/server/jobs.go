package server

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/pradiptac/socman/backend/internal/amenity"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/club"
	"github.com/pradiptac/socman/backend/internal/community"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/hr"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/integration"
	"github.com/pradiptac/socman/backend/internal/maintenance"
	"github.com/pradiptac/socman/backend/internal/mydata"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/organization"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/message"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/push"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/poll"
	"github.com/pradiptac/socman/backend/internal/procurement"
	"github.com/pradiptac/socman/backend/internal/property"
	"github.com/pradiptac/socman/backend/internal/recovery"
	"github.com/pradiptac/socman/backend/internal/reporting"
	"github.com/pradiptac/socman/backend/internal/security"
	"github.com/pradiptac/socman/backend/internal/subscription"
	"github.com/pradiptac/socman/backend/internal/support"
)

// Jobs is the background work of all modules.
type Jobs struct {
	Handlers map[string]outbox.Handler
	files    document.Store
	// Services are what the work needs besides the database and the queue.
	Services map[string]func(context.Context) error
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
	devices := push.Services{push.WebService: push.Web{Keys: keys, About: cfg.PublicURL.String()}}
	if cfg.FCMKey != nil {
		if devices[push.FCMService], err = push.NewFCM(cfg.FCMKey); err != nil {
			return Jobs{}, fmt.Errorf("FCM_KEY: %w", err)
		}
	}
	if cfg.APNs.Key != nil {
		if devices[push.APNsService], err = push.NewAPNs(push.APNsConfig(cfg.APNs)); err != nil {
			return Jobs{}, fmt.Errorf("APNS_KEY: %w", err)
		}
	}
	out := notification.Channels{Mail: sender, Box: box, PublicURL: cfg.PublicURL, Push: devices}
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
		notification.Handlers(out), document.Handlers(files, scanner), approval.Handlers(), maintenance.Handlers(), finance.Handlers(), property.Handlers(),
		club.Handlers(), amenity.Handlers(), poll.Handlers(), community.Handlers(), procurement.Handlers(), hr.Handlers(), organization.Handlers(), reporting.Handlers(files),
		subscription.Handlers(sender, cfg.PublicURL), support.Handlers(sender, cfg.PublicURL), security.Handlers(out.SMS), recovery.Handlers(sender, cfg.PublicURL),
	} {
		maps.Copy(handlers, more)
	}
	services := map[string]func(context.Context) error{"storage": files.Ping}
	if clam, ok := scanner.(document.ClamAV); ok {
		services["scanner"] = clam.Ping
	}
	return Jobs{handlers, files, services}, nil
}

// Watch looks for what has stopped or did not happen: devices that nobody hears any more, events that the queue lost,
// visitors who did not leave and patrols that nobody walked.
func (Jobs) Watch(ctx context.Context, q *dbgen.Queries) error {
	_, err := q.QueueLostEvents(ctx)
	return errors.Join(err, integration.Watch(ctx, q), security.Watch(ctx, q))
}

// RemoveCopies deletes the files with a person's own data whose hour is over.
func (j Jobs) RemoveCopies(ctx context.Context, q *dbgen.Queries) error {
	return mydata.RemoveExpired(ctx, q, j.files)
}

// Sweep deletes what has expired, and queues the daily work of each account where a new day has begun and the
// bills of the societies whose day has come. It also looks again at the places where somebody waits.
func (j Jobs) Sweep(ctx context.Context, q *dbgen.Queries) error {
	_, keysErr := q.PurgeExpiredIdempotencyKeys(ctx)
	_, throttleErr := q.PurgeExpiredThrottles(ctx)
	_, devicesErr := q.PurgePushDevices(ctx)
	codesErr := q.DropOldDayCodes(ctx)
	failuresErr := q.DropOldFailures(ctx)
	return errors.Join(keysErr, failuresErr, throttleErr, devicesErr, codesErr, reporting.RemoveExpired(ctx, q, j.files), subscription.NewDays(ctx, q), finance.PrepareDue(ctx, q), finance.ValueDue(ctx, q), amenity.LookAgain(ctx, q))
}
