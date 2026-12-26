package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// quickForm is the request given as flags instead of a file: a rectangular
// room with a door on wall 2 and a window on wall 0.
type quickForm struct {
	purpose    string
	width      int
	length     int
	budget     int
	occupants  int
	activities string
}

func (q *quickForm) register(fs *flag.FlagSet) {
	fs.StringVar(&q.purpose, "purpose", "", "quick form: bedroom | living_room | office")
	fs.IntVar(&q.width, "w", 4000, "quick form: room width, mm")
	fs.IntVar(&q.length, "l", 3500, "quick form: room length, mm")
	fs.IntVar(&q.budget, "budget", 900000, "quick form: budget, KZT")
	fs.IntVar(&q.occupants, "occupants", 1, "quick form: number of occupants")
	fs.StringVar(&q.activities, "activities", "", "quick form: comma-separated activities")
}

// Fixed layout of the openings of the quick form, in millimetres.
const (
	quickDoorOffset   = 600
	quickDoorWidth    = 900
	quickWindowWidth  = 1400
	quickWindowSill   = 850
	quickRoomHeightMM = 2700
)

// request builds the request of the quick form.
func (q quickForm) request() engine.Request {
	room := model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: q.width, Z: 0}, {X: q.width, Z: q.length}, {X: 0, Z: q.length}},
		HeightMM: quickRoomHeightMM,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 2, OffsetMM: quickDoorOffset, WidthMM: quickDoorWidth, Opens: "in"},
			{Kind: model.OpeningWindow, Wall: 0, OffsetMM: q.width / 2, WidthMM: quickWindowWidth, SillMM: quickWindowSill},
		},
	}
	brief := model.Brief{Purpose: q.purpose, Occupants: q.occupants, BudgetKZT: q.budget}
	if q.activities != "" {
		brief.Activities = strings.Split(q.activities, ",")
	}
	return engine.Request{Room: room, Brief: brief}
}

// buildRequest reads the request file, or builds the quick form when no file
// is given.
func buildRequest(path string, q quickForm) (engine.Request, error) {
	switch {
	case path != "" && q.purpose != "":
		return engine.Request{}, errors.New("give either -request or -purpose, not both")
	case path != "":
		return readRequest(path)
	case q.purpose != "":
		return q.request(), nil
	}
	return engine.Request{}, errors.New("give -request <file> or the quick form (-purpose, -w, -l, -budget)")
}

// readRequest decodes a request file and rejects unknown fields, so a typo in
// a key is an error and not a silently different room.
func readRequest(path string) (engine.Request, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return engine.Request{}, err
	}
	var req engine.Request
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return engine.Request{}, fmt.Errorf("%s: %w", path, err)
	}
	return req, nil
}
