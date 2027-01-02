package security

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A visitor can scan a code at a gate and ask a home by themselves. The home has to agree, and the guard still decides.
// Whoever asks learns nothing about the home, not even whether it exists. See ADR-0071.

const (
	// mostOpen is how many people can ask one home by themselves in 15 minutes.
	mostOpen = 3
	// sameTime hides in how long an answer took whether anybody was asked.
	sameTime = 400 * time.Millisecond
)

// AskCode is shown once, to be printed. We only keep its hash.
type AskCode struct {
	ID    uuid.UUID `json:"id"`
	Token string    `json:"token"`
}

func (s *Service) changeAskCode(ctx context.Context, p *authorization.Principal, id uuid.UUID, action string, hash []byte) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := loadGate(ctx, q, p, id, authorization.GateManage)
		if err != nil {
			return err
		}
		if hash != nil && (g.Status != gateActive || g.BuildingID != nil) {
			return apperr.Conflict("NO_CODE_HERE", "Only an open gate can have this code, not the desk of a building.")
		}
		if err := q.SetGateAskCode(ctx, dbgen.SetGateAskCodeParams{AskHash: hash, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, action, "gate", g.SocietyID, id, map[string]any{"name": g.Name})
	})
}

// RenewAskCode makes the code of a gate. One that was printed before stops working.
func (s *Service) RenewAskCode(ctx context.Context, p *authorization.Principal, id uuid.UUID) (AskCode, error) {
	token, hash := secure.NewToken()
	if err := s.changeAskCode(ctx, p, id, "security.gate.ask_code.make", hash); err != nil {
		return AskCode{}, err
	}
	return AskCode{id, token}, nil
}

func (s *Service) RemoveAskCode(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeAskCode(ctx, p, id, "security.gate.ask_code.remove", nil)
}

type AskToken struct {
	Token string `json:"token"`
}

// AskPlace is what the visitor sees of where they stand.
type AskPlace struct {
	SocietyName string `json:"society_name"`
	GateName    string `json:"gate_name"`
}

func (s *Service) postAskLook(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[AskToken](w, r)
	if err != nil {
		return err
	}
	g, err := s.codes.Find(r.Context(), in.Token, false)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, AskPlace{g.SocietyName, g.Name})
}

type SelfAsk struct {
	AskToken
	// Home is its number as the visitor knows it.
	Home        string `json:"home"`
	VisitorName string `json:"visitor_name"`
	Purpose     string `json:"purpose"`
	PartySize   int32  `json:"party_size"`
	particulars
}

func (in *SelfAsk) check() error {
	in.Home, in.VisitorName = strings.TrimSpace(in.Home), strings.TrimSpace(in.VisitorName)
	var v validate.Validator
	v.Text("home", in.Home, 40)
	v.Text("visitor_name", in.VisitorName, 120)
	v.OneOf("purpose", in.Purpose, "guest", "delivery", "service", "other")
	party(&v, &in.PartySize)
	in.particulars.check(&v)
	return v.Err()
}

func (s *Service) postAsk(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[SelfAsk](w, r)
	if err != nil {
		return err
	}
	if err := in.check(); err != nil {
		return err
	}
	until := time.After(sameTime)
	if err := s.SelfAsk(r.Context(), in); err != nil {
		return err
	}
	select {
	case <-until:
	case <-r.Context().Done():
		return r.Context().Err()
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// SelfAsk asks the home, if there is one to ask. It does not tell when nobody was asked.
func (s *Service) SelfAsk(ctx context.Context, in SelfAsk) error {
	at, err := s.codes.Find(ctx, in.Token, true)
	if err != nil {
		return err
	}
	typed := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, in.Home)
	if typed == "" {
		return nil
	}
	return s.db.TenantTx(ctx, at.TenantID, func(q *dbgen.Queries) error {
		g, err := q.LockGate(ctx, at.ID)
		if err != nil {
			return err
		}
		units, err := q.FindUnitsTyped(ctx, dbgen.FindUnitsTypedParams{SocietyID: g.SocietyID, Typed: typed})
		if err != nil || len(units) != 1 {
			return err
		}
		unit := units[0]
		people, err := hosts(ctx, q, unit)
		if err != nil || len(people) == 0 {
			return err
		}
		if err := q.OneAskAtATime(ctx, unit); err != nil {
			return err
		}
		if n, err := q.CountSelfAsked(ctx, unit); err != nil || n >= mostOpen {
			return err
		}
		sealed, hash := s.contact(g.SocietyID, in.Phone)
		if blocked, err := q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: g.SocietyID, PhoneHash: hash, Registration: in.Registration}); err != nil || blocked {
			return err
		}
		until := time.Now().Add(answerTime)
		id, err := q.CreateVisit(ctx, dbgen.CreateVisitParams{
			TenantID: g.TenantID, SocietyID: g.SocietyID, Kind: byScan, UnitID: &unit, HouseholdSince: people.since(),
			VisitorName: in.VisitorName, Purpose: in.Purpose, PartySize: in.PartySize, Registration: in.Registration,
			PhoneSealed: sealed, PhoneHash: hash, Status: waiting, AnswerBy: &until,
		})
		if err != nil {
			return err
		}
		if err := happened(ctx, q, author{}, g, id, asked, nil, nil); err != nil {
			return err
		}
		// Not urgent: that would send an SMS, which costs money, for somebody whom no guard has looked at.
		return tell(ctx, q, notification.Announcement{
			SocietyID: g.SocietyID, Title: "Someone at the gate asks to visit you", Path: "/visits/" + id.String(),
			SubjectType: notification.SubjectWaiting, SubjectID: id,
		}, g.TenantID, people.logins())
	})
}
