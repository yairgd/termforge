package termforge

import (
	"github.com/gdamore/tcell/v2"
)

// Line is the weight of a border line; a cell has one weight, so lines of
// different weights meeting in a cell are drawn with the first one's glyphs.
type Line uint8

const (
	LineSingle Line = iota
	LineBold
	LineDouble
)

type Cell struct {
	Up    bool
	Down  bool
	Left  bool
	Right bool
	Rune  rune
	Line  Line // weight of the border glyph
	Style tcell.Style
}

func NewCell() Cell {
	return Cell{
		Up:    false,
		Down:  false,
		Left:  false,
		Right: false,
	}
}

func (c *Cell) IsBorder() bool {
	return c.Up || c.Down || c.Left || c.Right
}

// The ideal solution is to use mixed-weight corner/separator glyphs,
// but this becomes significantly more complex at this stage.
//
// For example, we would need to know whether the bold window
// is connected from the top, bottom, left, or right side.
func (c *Cell) EdgesToRune() {

	switch {

	// Cross
	case c.Up && c.Down && c.Left && c.Right:

		c.Rune = c.pick('┼', '╋', '╬')

	// T junctions
	case c.Up && c.Down && c.Right && !c.Left:

		c.Rune = c.pick('├', '┣', '╠')

	case c.Up && c.Down && c.Left && !c.Right:

		c.Rune = c.pick('┤', '┫', '╣')

	case c.Left && c.Right && c.Down && !c.Up:

		c.Rune = c.pick('┬', '┳', '╦')

	case c.Left && c.Right && c.Up && !c.Down:

		c.Rune = c.pick('┴', '┻', '╩')

	// Corners
	case c.Left && c.Down && !c.Up && !c.Right:

		c.Rune = c.pick('┐', '┓', '╗')

	case c.Right && c.Down && !c.Up && !c.Left:

		c.Rune = c.pick('┌', '┏', '╔')

	case c.Right && c.Up && !c.Down && !c.Left:

		c.Rune = c.pick('└', '┗', '╚')

	case c.Left && c.Up && !c.Down && !c.Right:

		c.Rune = c.pick('┘', '┛', '╝')

	// Simple lines
	case c.Up && c.Down && !c.Left && !c.Right:

		c.Rune = c.pick('│', '┃', '║')

	case c.Left && c.Right && !c.Up && !c.Down:

		c.Rune = c.pick('─', '━', '═')

	default:
		c.Rune = ' '
	}
}

// pick returns the glyph for the cell's line weight.
func (c *Cell) pick(single, bold, double rune) rune {
	switch c.Line {
	case LineBold:
		return bold
	case LineDouble:
		return double
	}
	return single
}
