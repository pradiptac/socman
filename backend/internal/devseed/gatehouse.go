package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
)

// gatehouse gives the first society a day of life at its gates. There are no passes: a pass is of no use
// without its code, and codes are shown once.
func gatehouse(ctx context.Context, q *dbgen.Queries, tenant, society, gate uuid.UUID) error {
	guard, err := q.GetUserByEmail(ctx, "guard@example.com")
	if err != nil {
		return err
	}
	resident, err := q.GetUserByEmail(ctx, "resident@example.com")
	if err != nil {
		return err
	}
	found, err := q.FindGateUnits(ctx, dbgen.FindGateUnitsParams{SocietyID: society, Search: "Rohan"})
	if err != nil {
		return err
	}
	home, since := found[0].ID, on(2023, time.September, 1)

	cook, err := q.CreateHelper(ctx, dbgen.CreateHelperParams{TenantID: tenant, SocietyID: society, Name: "Lakshmi", Kind: "cook", CreatedBy: resident.ID})
	if err != nil {
		return err
	}
	if _, err := q.Engage(ctx, dbgen.EngageParams{TenantID: tenant, SocietyID: society, HelperID: cook, UnitID: home, HouseholdSince: since, CreatedBy: resident.ID, EngagedAt: ptr(time.Now().AddDate(0, 0, -30))}); err != nil {
		return err
	}
	for day := range 5 {
		came := time.Now().AddDate(0, 0, day-6).Truncate(time.Hour)
		visit, err := q.CreateVisit(ctx, dbgen.CreateVisitParams{
			TenantID: tenant, SocietyID: society, Kind: "helper", HelperID: &cook, VisitorName: "Lakshmi", Purpose: "helper", PartySize: 1,
			Status: "inside", EnteredAt: &came, EntryGateID: &gate, CreatedBy: &guard.ID,
		})
		if err != nil {
			return err
		}
		went := came.Add(2 * time.Hour)
		if _, err := q.LeaveVisit(ctx, dbgen.LeaveVisitParams{LeftAt: went, GateID: gate, ID: visit}); err != nil {
			return err
		}
		for _, e := range []struct {
			kind string
			at   time.Time
		}{{"entered", came}, {"left", went}} {
			if _, err := q.AddGateEvent(ctx, dbgen.AddGateEventParams{
				TenantID: tenant, SocietyID: society, VisitID: &visit, GateID: &gate, Kind: e.kind, ActorID: &guard.ID, OccurredAt: &e.at,
			}); err != nil {
				return err
			}
		}
	}
	if _, err := q.CreateParcel(ctx, dbgen.CreateParcelParams{
		TenantID: tenant, SocietyID: society, UnitID: home, HouseholdSince: since, GateID: gate, Carrier: "India Post", Description: ptr("A small box"), ReceivedBy: guard.ID,
	}); err != nil {
		return err
	}
	_, err = q.CreateIncident(ctx, dbgen.CreateIncidentParams{
		TenantID: tenant, SocietyID: society, GateID: &gate, Category: "damage", Title: "The barrier does not close",
		Description: "It stops halfway since this morning. Someone has to watch the gate until it is repaired.", ReportedBy: guard.ID,
	})
	return err
}

// machines registers devices that nobody has connected. For that, make a new code on the screen of a device
// and use backend/tools/device-simulator.
func machines(ctx context.Context, q *dbgen.Queries, tenant, society, gate, by uuid.UUID) error {
	add := func(kind, name string, gate *uuid.UUID, place, direction *string, opens *uuid.UUID) (uuid.UUID, error) {
		return q.AddConnectedDevice(ctx, dbgen.AddConnectedDeviceParams{
			TenantID: tenant, SocietyID: society, Kind: kind, Name: name, GateID: gate, Place: place, Direction: direction, OpensID: opens, CreatedBy: by,
		})
	}
	barrier, err := add("barrier", "North barrier", &gate, nil, nil, nil)
	if err != nil {
		return err
	}
	if _, err := add("code_reader", "North QR reader", &gate, ptr("Left lane"), ptr("both"), &barrier); err != nil {
		return err
	}
	if _, err := add("attendance", "Office clock", nil, ptr("Office"), nil, nil); err != nil {
		return err
	}
	_, err = add("camera", "Garage camera", nil, ptr("Garage"), nil, nil)
	return err
}
