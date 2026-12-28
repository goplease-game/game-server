package game

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ds"
)

// Board layout and hexagonal dimension settings.
const (
	// SafeZoneSize defines the number of hex columns at each edge reserved for safe zones.
	SafeZoneSize = 2
	// BoardSize determines the maximum radial size of the hexagonal coordinate system grid.
	BoardSize = 4
)

// HexCoord represents a location on a hexagonal grid using axial coordinates (Q and R).
type HexCoord struct {
	Q int `json:"q"`
	R int `json:"r"`
}

// Key formats and returns the coordinate as a unique string identifier "Q:R".
func (h HexCoord) Key() string {
	return strconv.Itoa(h.Q) + ":" + strconv.Itoa(h.R)
}

// String implements the fmt.Stringer interface by returning the unique "Q:R" format.
func (h HexCoord) String() string {
	return h.Key()
}

// Distance calculates the manhattan distance between this hex coordinate and another.
func (h HexCoord) Distance(to HexCoord) int {
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}

	return (abs(h.Q-to.Q) + abs(h.Q+h.R-to.Q-to.R) + abs(h.R-to.R)) / 2
}

// Opposite returns the hex coordinate directly opposite to the origin relative to the center.
func (h HexCoord) Opposite(center HexCoord) HexCoord {
	return HexCoord{
		Q: 2*center.Q - h.Q,
		R: 2*center.R - h.R,
	}
}

// Neighbors returns the 6 adjacent hex coordinates without checking board limits or occupancy.
func (h HexCoord) Neighbors() []HexCoord {
	dirs := []HexCoord{
		{Q: 1, R: 0}, {Q: -1, R: 0},
		{Q: 0, R: 1}, {Q: 0, R: -1},
		{Q: 1, R: -1}, {Q: -1, R: 1},
	}

	coords := make([]HexCoord, 0, 6)
	for _, d := range dirs {
		coords = append(coords, HexCoord{Q: h.Q + d.Q, R: h.R + d.R})
	}

	return coords
}

// BoardCell represents a single grid tile on the map, containing its location, unit presence, and zone status.
type BoardCell struct {
	Coord          HexCoord `json:"coord"`
	Unit           *Unit    `json:"unit,omitempty"`
	IsSafeZone     bool     `json:"is_safe_zone,omitzero"`
	SafeZonePlayer int      `json:"-"` // 0 or 1
}

// Board encapsulates the collection of cells forming the match battlefield map.
type Board struct {
	Cells BoardCells `json:"cells"`
	// Walls stand in the way of sight; a match arena has none.
	Walls Walls `json:"walls,omitempty"`
}

// NewBoard instantiates, shapes, and returns a fully configured map grid using default BoardSize limits.
func NewBoard() *Board {
	b := newHexBoard(BoardSize)
	return &b
}

// CellExists validates if a target hex coordinate is present within the current board bounds.
func (b *Board) CellExists(at HexCoord) bool {
	_, ok := b.Cells[at]
	return ok
}

// BoardCells maps individual HexCoord structures to their active BoardCell pointer references.
type BoardCells map[HexCoord]*BoardCell

// MarshalJSON serializes the map into a JSON object using stringified "Q:R" keys.
func (b *BoardCells) MarshalJSON() ([]byte, error) {
	type Alias BoardCell

	out := make(map[string]*BoardCell, len(*b))
	for coord, cell := range *b {
		if cell == nil {
			continue
		}

		key := fmt.Sprintf("%d:%d", coord.Q, coord.R)

		out[key] = cell
	}

	return json.Marshal(out)
}

// UnmarshalJSON deserializes a JSON object using stringified keys back into a BoardCells map structure.
func (b *BoardCells) UnmarshalJSON(data []byte) error {
	tmp := make(map[string]*BoardCell)
	err := json.Unmarshal(data, &tmp)
	if err != nil {
		return err
	}

	if *b == nil {
		*b = make(BoardCells, len(tmp))
	}

	for k, cell := range tmp {
		parts := strings.Split(k, ":")
		q, _ := strconv.Atoi(parts[0])
		r, _ := strconv.Atoi(parts[1])
		coord := HexCoord{Q: q, R: r}

		(*b)[coord] = cell
	}

	return nil
}

// InRange queries and returns all board cells located within a specified radius from a source coordinate.
func (b *BoardCells) InRange(from HexCoord, rangeN int) []*BoardCell {
	return b.inRange(from, rangeN, func(*BoardCell) bool { return true })
}

// InRangeHavingUnit queries and returns cells within a specified radius that currently contain a unit.
func (b *BoardCells) InRangeHavingUnit(from HexCoord, rangeN int) []*BoardCell {
	return b.inRange(from, rangeN, func(c *BoardCell) bool { return c.Unit != nil })
}

// IsUnitInRange checks whether a specific unit instance is located within a given hex range.
func (b *BoardCells) IsUnitInRange(from HexCoord, rangeN int, unitID ds.ID) bool {
	for to, cell := range *b {
		if cell.Unit == nil {
			continue
		}
		if from.Distance(to) <= rangeN {
			if cell.Unit.ID == unitID {
				return true
			}
		}
	}

	return false
}

// InReachOfUnitPassive returns the cells of the units that have passive base,
// or one made after it, and whose own passive reaches from.
func (b *BoardCells) InReachOfUnitPassive(from HexCoord, base ability.ID) []*BoardCell {
	return b.inRange(from, math.MaxInt, func(c *BoardCell) bool {
		if c.Unit == nil {
			return false
		}
		ab, ok := c.Unit.Passive(base)

		return ok && from.Distance(c.Coord) <= ab.Reach()
	})
}

// Line returns cells along a ray from the source hex directly in the direction of targetPos, up to radius steps.
// If the target position does not lie strictly on any of the 6 hex axes, it returns an empty slice.
func (b *BoardCells) Line(from, to HexCoord, size int) []*BoardCell {
	cells := *b
	if from == to {
		return []*BoardCell{}
	}

	dq := to.Q - from.Q
	dr := to.R - from.R

	// A valid hex axis requires dr==0, dq==0, or dq==-dr.
	if dr != 0 && dq != 0 && dq != -dr {
		return []*BoardCell{}
	}

	sign := func(x int) int {
		if x > 0 {
			return 1
		}
		if x < 0 {
			return -1
		}
		return 0
	}

	dir := HexCoord{Q: sign(dq), R: sign(dr)}

	var result []*BoardCell
	cur := from
	for range size {
		cur = HexCoord{Q: cur.Q + dir.Q, R: cur.R + dir.R}
		cell, ok := cells[cur]
		if !ok {
			break
		}
		result = append(result, cell)
	}

	return result
}

// inRange returns the cells within rangeN of from that keep accepts, row by
// row from the top, each row from the left. The order is fixed, not the
// map's: abilities that walk the cells in turn, like Equalize handing out
// its leftover HP, must do the same thing every time.
func (b *BoardCells) inRange(from HexCoord, rangeN int, keep func(*BoardCell) bool) []*BoardCell {
	var coords []HexCoord
	for to, cell := range *b {
		if from.Distance(to) <= rangeN && keep(cell) {
			coords = append(coords, to)
		}
	}
	slices.SortFunc(coords, func(x, y HexCoord) int {
		if x.R != y.R {
			return cmp.Compare(x.R, y.R)
		}
		return cmp.Compare(x.Q, y.Q)
	})

	result := make([]*BoardCell, len(coords))
	for i, at := range coords {
		result[i] = (*b)[at]
	}
	return result
}

// inRows returns every cell there is, in the order of inRange.
func (b *BoardCells) inRows() []*BoardCell {
	return b.inRange(HexCoord{}, math.MaxInt, func(c *BoardCell) bool { return c != nil })
}

// newHexBoard builds the hexagonal cell matrix layout and establishes player safe zone restrictions.
func newHexBoard(size int) Board {
	b := Board{
		Cells: make(map[HexCoord]*BoardCell),
	}

	for q := -size; q <= size; q++ {
		for r := -size; r <= size; r++ {
			if s := -q - r; s < -size || s > size {
				continue
			}
			coord := HexCoord{Q: q, R: r}
			cell := &BoardCell{Coord: coord}

			if coord.Q <= -size+SafeZoneSize-1 {
				cell.IsSafeZone = true
				cell.SafeZonePlayer = 0
			} else if coord.Q >= size-SafeZoneSize+1 {
				cell.IsSafeZone = true
				cell.SafeZonePlayer = 1
			}

			b.Cells[coord] = cell
		}
	}

	return b
}

// lineAreaCells aggregates all existing map cells pointing down all 6 axial directions out to a maximum radius.
func lineAreaCells(cells BoardCells, from HexCoord, radius int) []*BoardCell {
	dirs := []HexCoord{
		{Q: 1, R: 0}, {Q: -1, R: 0},
		{Q: 0, R: 1}, {Q: 0, R: -1},
		{Q: 1, R: -1}, {Q: -1, R: 1},
	}

	var result []*BoardCell
	for _, dir := range dirs {
		cur := from
		for range radius {
			cur = HexCoord{Q: cur.Q + dir.Q, R: cur.R + dir.R}
			cell, ok := cells[cur]
			if !ok {
				break
			}
			result = append(result, cell)
		}
	}
	return result
}

// ReachableCells computes all walkable tile coordinates a unit can access using standard pathfinding routines.
func ReachableCells(from HexCoord, movePoints int, board Board) []HexCoord {
	_, order := walkCosts(from, movePoints, board)
	return order
}

// PathCost returns how many movement points the shortest walk between the
// two cells takes, going round units, corpses and holes in the board. ok is
// false when the destination cannot be reached within movePoints.
func PathCost(from, to HexCoord, movePoints int, board Board) (cost int, ok bool) {
	if from == to {
		return 0, true
	}

	costs, _ := walkCosts(from, movePoints, board)
	cost, ok = costs[to]

	return cost, ok
}

// walkCosts finds every cell a unit at from can walk to within movePoints,
// with the cost of the shortest walk there. order lists those cells, from
// not included, in the order they were found.
func walkCosts(from HexCoord, movePoints int, board Board) (costs map[HexCoord]int, order []HexCoord) {
	type node struct {
		pos  HexCoord
		cost int
	}

	visited := make(map[HexCoord]int)
	visited[from] = 0

	queue := []node{{from, 0}}
	result := make([]HexCoord, 0)

	dirs := []HexCoord{
		{+1, 0}, {+1, -1}, {0, -1},
		{-1, 0}, {-1, +1}, {0, +1},
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		for _, d := range dirs {
			next := HexCoord{
				Q: cur.pos.Q + d.Q,
				R: cur.pos.R + d.R,
			}

			cell, ok := board.Cells[next]
			if !ok {
				continue
			}

			if cell.Unit != nil && next != from {
				continue
			}

			newCost := cur.cost + 1
			if newCost > movePoints {
				continue
			}

			prev, seen := visited[next]
			if seen && prev <= newCost {
				continue
			}

			visited[next] = newCost
			queue = append(queue, node{next, newCost})

			if !seen {
				result = append(result, next)
			}
		}
	}

	delete(visited, from)

	return visited, result
}

// PullDestination returns the cell a unit standing at from ends on when it
// is pulled up to steps cells towards to. Each step goes to a free cell
// next to it that is one closer to to, the one nearest the straight line
// first. The pull stops next to to, or when no such cell is free.
func (b *Board) PullDestination(from, to HexCoord, steps int) HexCoord {
	cur := from
	for range steps {
		dist := cur.Distance(to)
		if dist <= 1 {
			break
		}

		next, ok := b.pullStep(cur, to, dist)
		if !ok {
			break
		}
		cur = next
	}

	return cur
}

// pullStep picks the free neighbour of cur one cell closer to the cell to
// (dist away now) that lies nearest the straight line between them.
func (b *Board) pullStep(cur, to HexCoord, dist int) (HexCoord, bool) {
	// The point one step along the straight line, in cube coordinates.
	t := 1 / float64(dist)
	px := float64(cur.Q) + float64(to.Q-cur.Q)*t
	pz := float64(cur.R) + float64(to.R-cur.R)*t
	py := -px - pz

	var best HexCoord
	bestDev := math.Inf(1)
	for _, n := range cur.Neighbors() {
		if n.Distance(to) != dist-1 {
			continue
		}
		cell, ok := b.Cells[n]
		if !ok || cell == nil || cell.Unit != nil {
			continue
		}

		dx, dz := float64(n.Q)-px, float64(n.R)-pz
		dy := float64(-n.Q-n.R) - py
		if dev := dx*dx + dy*dy + dz*dz; dev < bestDev {
			best, bestDev = n, dev
		}
	}

	return best, !math.IsInf(bestDev, 1)
}
