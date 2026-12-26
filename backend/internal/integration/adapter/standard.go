package adapter

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Standard is our own language. The simulator speaks it, and so can a small program beside devices that
// cannot reach the internet themselves. backend/api/openapi.yaml describes it.
const Standard = "standard"

type standard struct{}

// StandardReading holds the fields of one kind of device each.
type StandardReading struct {
	Token       string `json:"token,omitempty"`
	CardNumber  string `json:"card_number,omitempty"`
	Plate       string `json:"plate,omitempty"`
	StaffNumber int32  `json:"staff_number,omitempty"`
	Direction   string `json:"direction,omitempty"`
	Note        string `json:"note,omitempty"`
	Alarm       bool   `json:"alarm,omitempty"`
}

// StandardCommand is what a barrier gets.
type StandardCommand struct {
	ID        uuid.UUID `json:"id"`
	Do        string    `json:"do"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (standard) Capabilities(kind string) Capabilities {
	switch kind {
	case CodeReader:
		return Capabilities{Reads: []string{Code}}
	case CardReader:
		return Capabilities{Reads: []string{Card}}
	case Barrier:
		return Capabilities{Opens: true}
	case Attendance:
		return Capabilities{Reads: []string{ClockIn}}
	case PlateCamera:
		return Capabilities{Reads: []string{Plate}}
	case Sensor:
		return Capabilities{Reads: []string{Measured}}
	}
	return Capabilities{} // A camera only says that it works.
}

func (standard) Read(kind string, message json.RawMessage) (Reading, error) {
	var in StandardReading
	if err := json.Unmarshal(message, &in); err != nil {
		return Reading{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	fits := func(s string, limit int) bool { return s != "" && len(s) <= limit }
	switch {
	case kind == CodeReader && fits(in.Token, 200):
		return Reading{Kind: Code, Value: in.Token}, nil
	case kind == CardReader && fits(in.CardNumber, 64):
		return Reading{Kind: Card, Value: in.CardNumber}, nil
	case kind == PlateCamera && fits(in.Plate, 20):
		return Reading{Kind: Plate, Value: in.Plate}, nil
	case kind == Attendance && in.StaffNumber > 0 && (in.Direction == "" || in.Direction == "in" || in.Direction == "out"):
		return Reading{Kind: ClockIn, StaffNumber: in.StaffNumber, Direction: in.Direction}, nil
	case kind == Sensor && (in.Note != "" || in.Alarm) && len([]rune(in.Note)) <= 100:
		return Reading{Kind: Measured, Note: in.Note, Alarm: in.Alarm}, nil
	}
	return Reading{}, ErrUnreadable
}

func (standard) Write(command Open) (json.RawMessage, error) {
	return json.Marshal(StandardCommand{command.ID, "open", command.ExpiresAt})
}
