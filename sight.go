package game

import (
	"encoding/json"
	"math"
)

// Walls are the cells nothing is seen through, and no ability is aimed
// through. They are not on the board. A match arena has none.
type Walls map[HexCoord]bool //nolint:recvcheck // only reading it from JSON changes it

// MarshalJSON writes the walls as a list of their cells.
func (w Walls) MarshalJSON() ([]byte, error) {
	cells := make([]HexCoord, 0, len(w))
	for c := range w {
		cells = append(cells, c)
	}

	return json.Marshal(cells)
}

// UnmarshalJSON reads the walls from a list of their cells.
func (w *Walls) UnmarshalJSON(data []byte) error {
	var cells []HexCoord
	err := json.Unmarshal(data, &cells)
	if err != nil {
		return err
	}

	*w = make(Walls, len(cells))
	for _, c := range cells {
		(*w)[c] = true
	}

	return nil
}

// ClearSight reports whether two cells see each other: whether a straight
// line between them crosses no wall. A line that runs exactly between two
// cells is clear when either side is. It is the same both ways.
func (w Walls) ClearSight(from, to HexCoord) bool {
	return len(w) == 0 || w.clearLine(from, to, 1) || w.clearLine(from, to, -1)
}

// clearLine reports whether the line between two cells crosses no wall.
// nudge, 1 or -1, shifts it a hair to one side, which decides the cells it
// runs exactly between two of.
func (w Walls) clearLine(from, to HexCoord, nudge float64) bool {
	// R is shifted twice as far as Q: shifted alike, a line along q = r would
	// only slide along itself.
	const eps = 1e-6

	n := from.Distance(to)
	fq, fr := float64(from.Q)+eps*nudge, float64(from.R)+2*eps*nudge
	dq, dr := float64(to.Q-from.Q), float64(to.R-from.R)
	for i := 1; i < n; i++ {
		t := float64(i) / float64(n)
		if w[roundHex(fq+dq*t, fr+dr*t)] {
			return false
		}
	}

	return true
}

// roundHex returns the cell fractional axial coordinates fall in.
func roundHex(q, r float64) HexCoord {
	s := -q - r
	rq, rr, rs := math.Round(q), math.Round(r), math.Round(s)
	dq, dr, ds := math.Abs(rq-q), math.Abs(rr-r), math.Abs(rs-s)

	switch {
	case dq > dr && dq > ds:
		rq = -rr - rs
	case dr > ds:
		rr = -rq - rs
	}

	return HexCoord{Q: int(rq), R: int(rr)}
}
