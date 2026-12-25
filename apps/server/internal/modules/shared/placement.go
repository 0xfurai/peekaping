package shared

// Placed is where a record that a person can put in order sits (PP-40): the monitor group it is in,
// "" for none, and its position among the records there. Position 0 is a record nobody placed.
type Placed struct {
	ID        string
	Container string
	Position  int
}

// Append puts the moving records, in their order, after those the container holds already, and
// returns the places they get
func Append(existing, moving []Placed, container string) []Placed {
	last := 0
	for _, record := range existing {
		last = max(last, record.Position)
	}
	placed := make([]Placed, len(moving))
	for i, record := range moving {
		placed[i] = Placed{ID: record.ID, Container: container, Position: last + i + 1}
	}
	return placed
}
