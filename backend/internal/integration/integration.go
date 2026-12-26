// Package integration connects devices: readers, barriers, attendance machines, cameras and sensors. A device
// reaches nothing but the gateway in gateway.go, and what it reports goes through the rules of the package it
// is about. See ADR-0028 and ADR-0029.
package integration

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/integration/deviceauth"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/security"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct {
	db     *database.DB
	box    *secure.Box
	signer *secure.Signer
	gates  *security.Service
	keys   deviceauth.Service
	makes  map[string]adapter.Adapter
	log    *slog.Logger
}

func NewService(db *database.DB, box *secure.Box, signer *secure.Signer, gates *security.Service, makes map[string]adapter.Adapter, log *slog.Logger) *Service {
	return &Service{db, box, signer, gates, deviceauth.New(db), makes, log}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	device := endpoint.Record{Param: "deviceId", What: "device"}
	gate := endpoint.Record{Param: "gateId", What: "gate"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	const view, manage = authorization.ConnectedView, authorization.ConnectedManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/connected-devices", view, endpoint.Get(society, s.Devices)),
		route("POST", "/societies/{societyId}/connected-devices", manage, endpoint.Make(society, s.AddDevice)),
		route("GET", "/connected-devices/{deviceId}", view, endpoint.Get(device, s.Device)),
		route("PATCH", "/connected-devices/{deviceId}", manage, endpoint.Act(device, s.UpdateDevice)),
		route("DELETE", "/connected-devices/{deviceId}", manage, endpoint.Do(device, s.RemoveDevice)),
		route("POST", "/connected-devices/{deviceId}/pairing-code", manage, endpoint.Get(device, s.NewPairingCode)),
		route("GET", "/connected-devices/{deviceId}/events", view, endpoint.Page(device, s.Events)),
		route("GET", "/connected-devices/{deviceId}/commands", view, endpoint.Page(device, s.Commands)),
		route("POST", "/connected-devices/{deviceId}/open", authorization.BarrierOpen, endpoint.CreateOnce(device, s.OpenBarrier)),
		route("GET", "/gates/{gateId}/connected-devices", authorization.GateEventView, endpoint.Get(gate, s.AtGate)),

		// The gateway. Nothing else is open to devices.
		{Method: "POST", Path: "/device-gateway/pair", Access: httpx.Public, Handler: s.postPair},
		{Method: "POST", Path: "/device-gateway/exchange", Access: httpx.ByDevice, Handler: s.postExchange},
	}
}

// Kinds by who looks after them.
var (
	atGates    = []string{adapter.CodeReader, adapter.CardReader, adapter.Barrier, adapter.PlateCamera, adapter.Camera, adapter.Sensor}
	atWork     = []string{adapter.Attendance}
	everything = slices.Concat(atGates, atWork)
	readers    = []string{adapter.CodeReader, adapter.CardReader, adapter.PlateCamera}
)

// kindsFor lists the kinds of device that somebody looks after in the society.
func kindsFor(p *authorization.Principal, here authorization.Resource) []string {
	if p.Holds(authorization.ConnectedOversee, here) {
		return everything
	}
	kinds := []string{}
	if p.Holds(authorization.GateDevicesWatch, here) {
		kinds = append(kinds, atGates...)
	}
	if p.Holds(authorization.AttendanceWatch, here) {
		kinds = append(kinds, atWork...)
	}
	return kinds
}

func inSociety(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (authorization.Resource, error) {
	society, err := tenancy.LoadSociety(ctx, q, p, id)
	if err != nil {
		return authorization.Resource{}, err
	}
	return tenancy.At(society), p.Require(permission, tenancy.At(society))
}

// load finds a device that the principal looks after.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetConnectedDeviceRow, error) {
	r, err := q.GetConnectedDevice(ctx, id)
	d := r.IntegrationsDevice
	if database.IsNoRows(err) || err == nil && (d.TenantID != p.TenantID || d.SocietyID != p.SocietyID || !slices.Contains(kindsFor(p, p.Here()), d.Kind)) {
		return r, apperr.NotFound("device")
	}
	if err != nil {
		return r, err
	}
	return r, p.Require(permission, authorization.Resource{ID: id, TenantID: d.TenantID, SocietyID: d.SocietyID, GateID: deref(d.GateID)})
}

func deref[T any](v *T) (out T) {
	if v != nil {
		out = *v
	}
	return out
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// record writes to the audit trail. Without a person, the device did it.
func record(ctx context.Context, q *dbgen.Queries, by *uuid.UUID, action string, tenantID, societyID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: &societyID, ActorID: by, Action: action,
		ResourceType: "connected_device", ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

const (
	// silence is how long a device may say nothing before people are told.
	silence = 10 * time.Minute
	// commandLife is short: a barrier that opens a minute late opens for nobody, or hits somebody.
	commandLife = 15 * time.Second
)

// Status of a device: "waiting" until it is connected, then "working", "faulty" or "silent".
func status(d dbgen.IntegrationsDevice) string {
	switch {
	case d.LastSeenAt == nil:
		return "waiting"
	case d.SilentSince != nil || time.Since(*d.LastSeenAt) > silence:
		return "silent"
	case d.Fault != nil:
		return "faulty"
	}
	return "working"
}
