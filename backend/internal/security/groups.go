package security

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// What is known of somebody on a pass for a group. See ADR-0088.
const (
	stateExpected = "expected"
	stateInside   = "inside"
	// stateGone is for a pass for one visit: somebody who came and left.
	stateGone = "gone"
)

// Expected is a name on a pass for a group.
type Expected struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	State string    `json:"state"`
}

// VisitPerson is somebody of a group who came in with a visit.
type VisitPerson struct {
	ID     uuid.UUID  `json:"id"`
	Name   string     `json:"name"`
	LeftAt *time.Time `json:"left_at"`
}

// group is whether the pass says by name who may come. Work without a name yet lets nobody in.
func (a admission) group() bool {
	return a.pass != nil && (len(a.people) > 0 || a.pass.WorkID != nil)
}

// expected lists the names that matter at the gate: without those who were taken off, unless they are still inside.
func (a admission) expected() []Expected {
	out := []Expected{}
	for _, x := range a.people {
		switch {
		case x.Inside:
			out = append(out, Expected{x.ID, x.Name, stateInside})
		case x.Removed:
		case x.Came && a.pass.SingleUse:
			out = append(out, Expected{x.ID, x.Name, stateGone})
		default:
			out = append(out, Expected{x.ID, x.Name, stateExpected})
		}
	}
	return out
}

func (a admission) inside() []uuid.UUID {
	var out []uuid.UUID
	for _, x := range a.people {
		if x.Inside {
			out = append(out, x.ID)
		}
	}
	return out
}

// choose checks that somebody was ticked, and that each of them is in that state.
func (a admission) choose(people []uuid.UUID, state, nobody string) error {
	if len(people) == 0 {
		return apperr.Invalid(apperr.Detail{Field: "people", Message: nobody})
	}
	known := a.expected()
	for i, id := range people {
		if slices.Contains(people[:i], id) || !slices.ContainsFunc(known, func(x Expected) bool { return x.ID == id && x.State == state }) {
			return apperr.Conflict("NAMES_CHANGED", "The names have changed meanwhile. Look at the pass again.")
		}
	}
	return nil
}

// someLeave records that some of a group leave, whichever visit they came with. A visit is over when its last person has left.
func (a admission) someLeave(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate, people []uuid.UUID) error {
	if err := a.choose(people, stateInside, "Choose who leaves."); err != nil {
		return err
	}
	now := time.Now()
	gone, err := q.LetPeopleLeave(ctx, dbgen.LetPeopleLeaveParams{LeftAt: now, PassID: a.pass.ID, People: people})
	if err != nil {
		return err
	}
	byVisit := map[uuid.UUID]int{}
	for _, x := range gone {
		byVisit[x.VisitID]++
	}
	for visit, n := range byVisit {
		more, err := q.SomebodyStillInside(ctx, visit)
		if err != nil {
			return err
		}
		if more {
			if err := record(ctx, q, p, "visitor.visit.some_left", "visit", g.SocietyID, visit, map[string]any{"gate_id": g.ID, "people": n}); err != nil {
				return err
			}
			continue
		}
		if _, err := q.LeaveVisit(ctx, dbgen.LeaveVisitParams{LeftAt: now, GateID: g.ID, ID: visit}); err != nil {
			return err
		}
		if err := happened(ctx, q, by(p), g, visit, left, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func peopleOfVisits(ctx context.Context, q *dbgen.Queries, visits []uuid.UUID) (map[uuid.UUID][]VisitPerson, error) {
	rows, err := q.ListVisitPeople(ctx, visits)
	out := map[uuid.UUID][]VisitPerson{}
	for _, r := range rows {
		out[r.VisitID] = append(out[r.VisitID], VisitPerson{r.ID, r.Name, r.LeftAt})
	}
	return out, err
}

// names tidies a list of names. Two people with one name could not be told apart at the gate.
func names(v *validate.Validator, field string, in []string, most int) []string {
	out := []string{}
	for _, name := range in {
		if name = strings.Join(strings.Fields(name), " "); name == "" {
			continue
		}
		v.Text(field, name, 80)
		v.Check(!slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, name) }), field, "A name is there twice. Add something by which the guard can tell them apart.")
		out = append(out, name)
	}
	v.Check(len(out) <= most, field, "These are too many names for one list.")
	return out
}
