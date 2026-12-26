// Command device-simulator plays a reader, a barrier or another device against a running installation. It is for
// development and training, and is not part of the images.
//
//	device-simulator pair -code ABCDE-FGHJK -memory reader.json
//	device-simulator show -memory reader.json -token … | -card … | -plate … | -staff 12 [-way in] | -note "Tank is low" [-alarm]
//	device-simulator run  -memory barrier.json [-broken jammed]
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/integration/simulator"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
		stop()
		os.Exit(1) //nolint:gocritic // stop has run.
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("say what to do: pair, show or run")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	address := flags.String("url", "http://localhost:3000/api/v1", "address of the API")
	file := flags.String("memory", "device.json", "file that holds the key of the device; keep it secret")
	code := flags.String("code", "", "code from the screen of the device")
	var r adapter.StandardReading
	flags.StringVar(&r.Token, "token", "", "text of a QR code")
	flags.StringVar(&r.CardNumber, "card", "", "number of a card")
	flags.StringVar(&r.Plate, "plate", "", "number plate")
	staff := flags.Int("staff", 0, "staff number")
	flags.StringVar(&r.Direction, "way", "", "in or out, if the attendance machine knows")
	flags.StringVar(&r.Note, "note", "", "what a sensor says")
	flags.BoolVar(&r.Alarm, "alarm", false, "the sensor raises an alarm")
	broken := flags.String("broken", "", "why the barrier does not open: jammed, power or blocked")
	fault := flags.String("fault", "", "fault to report: jammed, power or opened")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	r.StaffNumber = int32(*staff) //nolint:gosec // Typed by hand; the server checks it.
	send := simulator.Over(&http.Client{Timeout: 40 * time.Second}, *address)

	if args[0] == "pair" {
		d, err := simulator.Pair(ctx, send, *code)
		if err != nil {
			return err
		}
		fmt.Println("Connected as", d.Name)
		return save(*file, d)
	}
	d, err := load(*file)
	if err != nil {
		return err
	}
	d.Send, d.Broken = send, *broken
	if *fault != "" {
		d.Fault = fault
	}
	switch args[0] {
	case "show":
		d.Notice(r)
		answers, err := d.Exchange(ctx, 0)
		for _, a := range answers {
			fmt.Println(a.Answer)
		}
		return errors.Join(err, save(*file, d))
	case "run":
		for pause := time.Second; ; {
			opened := d.Opened
			_, err := d.Exchange(ctx, 15*time.Second)
			if saved := save(*file, d); saved != nil {
				return saved
			}
			if d.Opened > opened {
				fmt.Println(time.Now().Format(time.TimeOnly), "open")
			}
			if err == nil {
				pause = time.Second
				continue
			}
			var refused *simulator.Refused
			if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized || ctx.Err() != nil {
				return err
			}
			// Longer each time, so that many devices do not all come back at once and keep the server down.
			fmt.Fprintln(os.Stderr, err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pause):
			}
			pause = min(2*pause, time.Minute)
		}
	}
	return errors.New("say what to do: pair, show or run")
}

func load(file string) (*simulator.Device, error) {
	raw, err := os.ReadFile(file) //nolint:gosec // Chosen by whoever runs this.
	if err != nil {
		return nil, err
	}
	d := &simulator.Device{}
	return d, json.Unmarshal(raw, &d.Memory)
}

func save(file string, d *simulator.Device) error {
	raw, err := json.Marshal(d.Memory) //nolint:gosec // This file is where the device keeps its key.
	if err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0o600) //nolint:gosec // Chosen by whoever runs this.
}
