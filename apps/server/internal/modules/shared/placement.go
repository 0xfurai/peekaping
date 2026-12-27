package shared

import (
	"errors"
	"slices"
)

// Placed is where a record that a person can put in order sits (PP-40): the monitor group it is in,
// "" for none, and its position among the records there. Position 0 is a record nobody placed.
type Placed struct {
	ID        string
	Container string
	Position  int
}

// ErrTwoNeighbours is a move that names both the record to go before and the one to go after
var ErrTwoNeighbours = errors.New("give before_id or after_id, not both")

// ErrNotANeighbour is a move next to a record that isn't one of the others where the moved one goes
var ErrNotANeighbour = errors.New("before_id and after_id must name another one in the same group")

// Move puts the moved record in the container, directly before the record beforeID or after afterID,
// and first with neither. siblings are the container's records in their order, the moved one among
// them when it is there already. The container is numbered from 1, and only the records whose place
// changes are returned.
func Move(siblings []Placed, moved Placed, container, beforeID, afterID string) ([]Placed, error) {
	others := slices.DeleteFunc(slices.Clone(siblings), func(p Placed) bool { return p.ID == moved.ID })
	at, err := placeAmong(others, beforeID, afterID)
	if err != nil {
		return nil, err
	}
	var changed []Placed
	for i, record := range slices.Insert(others, at, moved) {
		next := Placed{ID: record.ID, Container: container, Position: i + 1}
		if next != record {
			changed = append(changed, next)
		}
	}
	return changed, nil
}

// placeAmong is the index a record takes among the others to sit directly before beforeID or after
// afterID, and 0 with neither
func placeAmong(others []Placed, beforeID, afterID string) (int, error) {
	neighbour, offset := beforeID, 0
	switch {
	case beforeID != "" && afterID != "":
		return 0, ErrTwoNeighbours
	case afterID != "":
		neighbour, offset = afterID, 1
	case beforeID == "":
		return 0, nil
	}
	i := slices.IndexFunc(others, func(p Placed) bool { return p.ID == neighbour })
	if i < 0 {
		return 0, ErrNotANeighbour
	}
	return i + offset, nil
}

// Append puts the moving records, in their order, after those the container holds already, and
// returns the places they get. While nobody has placed any of them, the moving ones stay unplaced
// too, so that the container keeps listing newest first.
func Append(existing, moving []Placed, container string) []Placed {
	last := 0
	for _, record := range existing {
		last = max(last, record.Position)
	}
	unplaced := last == 0 && !slices.ContainsFunc(moving, func(p Placed) bool { return p.Position != 0 })
	placed := make([]Placed, len(moving))
	for i, record := range moving {
		placed[i] = Placed{ID: record.ID, Container: container}
		if !unplaced {
			placed[i].Position = last + i + 1
		}
	}
	return placed
}
