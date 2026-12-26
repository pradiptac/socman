package integration

import (
	"context"
	"slices"
	"time"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/notification"
)

// quiet is how long a device that reports one fault after another is left alone.
const quiet = time.Hour

var faults = []string{"jammed", "power", "opened", "other"}

// hear notes that a device is there and how it is, and tells people when that has changed.
func (s *Service) hear(ctx context.Context, q *dbgen.Queries, d dbgen.IntegrationsDevice, fault *string) error {
	if fault != nil && !slices.Contains(faults, *fault) {
		fault = ptr("other")
	}
	isNew := fault != nil && (d.Fault == nil || *d.Fault != *fault) && (d.FaultToldAt == nil || time.Since(*d.FaultToldAt) > quiet)
	if err := q.HearDevice(ctx, dbgen.HearDeviceParams{Fault: fault, Tell: isNew, ID: d.ID}); err != nil {
		return err
	}
	if d.SilentSince != nil {
		if err := tell(ctx, q, d, "answers again"); err != nil {
			return err
		}
	}
	if !isNew {
		return nil
	}
	return tell(ctx, q, d, map[string]string{
		"jammed": "is jammed", "power": "has no mains power", "opened": "was opened by somebody", "other": "has a fault",
	}[*fault])
}

// Watch tells people about devices that have just fallen silent. The worker runs it every minute, across
// all customers.
func Watch(ctx context.Context, q *dbgen.Queries) error {
	silent, err := q.MarkSilentDevices(ctx, time.Now().Add(-silence))
	if err != nil {
		return err
	}
	for _, d := range silent {
		if err := tell(ctx, q, d, "does not answer. Until it does, carry on by hand"); err != nil {
			return err
		}
	}
	return nil
}

// tell addresses those who look after a device, or the office when nobody does.
func tell(ctx context.Context, q *dbgen.Queries, d dbgen.IntegrationsDevice, what string) error {
	a := notification.Announcement{
		SocietyID: d.SocietyID, Topic: notification.Gate, Title: d.Name + " " + what, Path: "/devices/" + d.ID.String(),
		SubjectType: "connected_device", SubjectID: d.ID, Permission: authorization.GateDevicesWatch, OrElse: authorization.ConnectedOversee, AlwaysEmail: true,
	}
	if d.Kind == adapter.Attendance {
		a.Topic, a.Permission = notification.Staff, authorization.AttendanceWatch
	}
	return notification.Announce(ctx, q, d.TenantID, a)
}
