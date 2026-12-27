package shared

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAppend(t *testing.T) {
	moving := []Placed{{ID: "a", Container: "gone"}, {ID: "b", Container: "gone"}}

	unplaced := Append([]Placed{{ID: "x"}}, moving, "")
	assert.Equal(t, []Placed{{ID: "a"}, {ID: "b"}}, unplaced, "nobody placed any of them, so they stay newest first")

	after := Append([]Placed{{ID: "x", Position: 1}, {ID: "y", Position: 4}}, moving, "")
	assert.Equal(t, []Placed{{ID: "a", Position: 5}, {ID: "b", Position: 6}}, after, "after the ones in order")

	placed := []Placed{{ID: "b", Container: "gone", Position: 1}, {ID: "a", Container: "gone", Position: 2}}
	kept := Append([]Placed{{ID: "x"}}, placed, "")
	assert.Equal(t, []Placed{{ID: "b", Position: 1}, {ID: "a", Position: 2}}, kept, "their own order is kept")
}
