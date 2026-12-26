package resident

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const maxContacts = 5

// EmergencyContact is someone to call when something happens to a resident.
type EmergencyContact struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Relationship *string   `json:"relationship"`
	Phone        string    `json:"phone"`
	// TellBySMS sends them an SMS when this resident raises an alarm.
	TellBySMS bool  `json:"tell_by_sms"`
	Version   int32 `json:"version"`
}

// EmergencyContacts are personal details of people outside the society. When the office looks at them,
// the audit trail says so.
func (s *Service) EmergencyContacts(ctx context.Context, p *authorization.Principal, residentID uuid.UUID) (list []EmergencyContact, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, residentID, authorization.EmergencyContactView)
		if err != nil {
			return err
		}
		rows, err := q.ListEmergencyContacts(ctx, residentID)
		if err != nil {
			return err
		}
		list = httpx.Convert(rows, func(c dbgen.ResidentEmergencyContact) EmergencyContact {
			return EmergencyContact{c.ID, c.Name, c.Relationship, c.Phone, c.TellBySms, c.Version}
		})
		if r.UserID != nil && *r.UserID == p.UserID {
			return nil
		}
		return record(ctx, q, p, "resident.emergency_contact.view", r.SocietyID, residentID, nil)
	})
	return list, err
}

type NewEmergencyContact struct {
	Name         string  `json:"name"`
	Relationship *string `json:"relationship"`
	Phone        string  `json:"phone"`
	// TellBySMS needs the agreement of that person, whom the resident asks.
	TellBySMS bool `json:"tell_by_sms"`
}

var fullNumber = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func (in *NewEmergencyContact) check() error {
	in.Name, in.Relationship, in.Phone = strings.TrimSpace(in.Name), validate.Clean(in.Relationship), strings.TrimSpace(in.Phone)
	var v validate.Validator
	v.Text("name", in.Name, 120)
	v.Optional("relationship", in.Relationship, 60)
	v.Text("phone", in.Phone, 30)
	if in.TellBySMS {
		in.Phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(in.Phone)
		v.Check(fullNumber.MatchString(in.Phone), "phone", "For an SMS, enter the number with the country code, such as +91 98765 43210.")
	}
	return v.Err()
}

func (s *Service) AddEmergencyContact(ctx context.Context, p *authorization.Principal, residentID uuid.UUID, in NewEmergencyContact) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, residentID, authorization.EmergencyContactManage)
		if err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		if _, err := q.LockResident(ctx, residentID); err != nil {
			return err
		}
		existing, err := q.ListEmergencyContacts(ctx, residentID)
		if err != nil {
			return err
		}
		if len(existing) >= maxContacts {
			return apperr.Conflict("TOO_MANY", "Five emergency contacts are enough. Remove one first.")
		}
		if id, err = q.CreateEmergencyContact(ctx, dbgen.CreateEmergencyContactParams{
			TenantID: r.TenantID, SocietyID: r.SocietyID, ResidentID: residentID, Name: in.Name, Relationship: in.Relationship, Phone: in.Phone, TellBySms: in.TellBySMS,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "resident.emergency_contact.create", r.SocietyID, residentID, nil)
	})
	return id, err
}

type EmergencyContactChange struct {
	NewEmergencyContact
	Version int32 `json:"version"`
}

func (s *Service) UpdateEmergencyContact(ctx context.Context, p *authorization.Principal, id uuid.UUID, in EmergencyContactChange) error {
	return s.changeContact(ctx, p, id, "resident.emergency_contact.update", func(q *dbgen.Queries) error {
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.UpdateEmergencyContact(ctx, dbgen.UpdateEmergencyContactParams{Name: in.Name, Relationship: in.Relationship, Phone: in.Phone, TellBySms: in.TellBySMS, ID: id, Version: in.Version})
		if err == nil && n == 0 {
			err = apperr.StaleVersion()
		}
		return err
	})
}

func (s *Service) DeleteEmergencyContact(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeContact(ctx, p, id, "resident.emergency_contact.delete", func(q *dbgen.Queries) error {
		return q.DeleteEmergencyContact(ctx, id)
	})
}

func (s *Service) changeContact(ctx context.Context, p *authorization.Principal, id uuid.UUID, action string, fn func(*dbgen.Queries) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("emergency contact")
		c, err := q.GetEmergencyContact(ctx, id)
		if database.IsNoRows(err) {
			return missing
		}
		if err != nil {
			return err
		}
		if _, err := load(ctx, q, p, c.ResidentID, authorization.EmergencyContactManage); errors.Is(err, missing) {
			return missing
		} else if err != nil {
			return err
		}
		if err := fn(q); err != nil {
			return err
		}
		return record(ctx, q, p, action, c.SocietyID, c.ResidentID, nil)
	})
}
