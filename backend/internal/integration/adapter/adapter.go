// Package adapter translates between devices and the application. Each make of device has an adapter; the rest of
// the application sees only readings and commands, and never what a manufacturer calls them. See ADR-0028.
package adapter

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Kinds of device.
const (
	CodeReader  = "code_reader"
	CardReader  = "card_reader"
	Barrier     = "barrier"
	Attendance  = "attendance"
	PlateCamera = "plate_camera"
	Camera      = "camera"
	Sensor      = "sensor"
)

// Kinds of reading.
const (
	Code     = "code"
	Card     = "card"
	Plate    = "plate"
	ClockIn  = "attendance"
	Measured = "sensor"
)

// Reading is something that a device noticed.
type Reading struct {
	Kind string
	// Value is the token of a QR code, the number of a card or a number plate.
	Value string
	// StaffNumber and Direction are what an attendance machine knows. Direction is "in", "out" or empty.
	StaffNumber int32
	Direction   string
	// Note and Alarm are what a sensor says.
	Note  string
	Alarm bool
}

// Open tells a barrier to open once. It closes by itself: nothing here can bring it down on somebody.
type Open struct {
	ID        uuid.UUID
	ExpiresAt time.Time
}

// Capabilities say what a device of some kind can do. Whatever else it sends is refused.
type Capabilities struct {
	Reads []string
	Opens bool
}

func (c Capabilities) CanRead(kind string) bool { return slices.Contains(c.Reads, kind) }

// ErrUnreadable means that sending the same again will not help.
var ErrUnreadable = errors.New("the adapter cannot read this")

// Adapter is what each make of device needs. It only translates: it has no access to the database, and what
// it returns goes through the same rules as what a guard enters.
type Adapter interface {
	Capabilities(kind string) Capabilities
	Read(kind string, message json.RawMessage) (Reading, error)
	Write(command Open) (json.RawMessage, error)
}

// Known lists the adapters by the make that a device is registered with.
func Known() map[string]Adapter { return map[string]Adapter{Standard: standard{}} }
