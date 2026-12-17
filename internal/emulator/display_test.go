package emulator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDisplayLoresPixelsAreDoubled(t *testing.T) {
	d := NewDisplay(GetConfigForVariant(VariantVipChip8))

	require.NoError(t, d.Set(10, 5, 1))

	// a lores pixel is a 2x2 block in the physical 128x64 buffer
	// (S-CHIP spec: "low-resolution mode is a special mode where
	// DXYN's coordinates are doubled")
	assert.Equal(t, byte(1), d.Pixels[10][20])
	assert.Equal(t, byte(1), d.Pixels[10][21])
	assert.Equal(t, byte(1), d.Pixels[11][20])
	assert.Equal(t, byte(1), d.Pixels[11][21])

	// neighbors stay off
	assert.Equal(t, byte(0), d.Pixels[10][19])
	assert.Equal(t, byte(0), d.Pixels[10][22])
	assert.Equal(t, byte(0), d.Pixels[9][20])
	assert.Equal(t, byte(0), d.Pixels[12][20])

	val, err := d.Get(10, 5)
	require.NoError(t, err)
	assert.Equal(t, byte(1), val)
}

func TestDisplayHiresPixelsAreSingleCells(t *testing.T) {
	d := NewDisplay(GetConfigForVariant(VariantSuperChip))
	d.Hires = true

	require.NoError(t, d.Set(10, 5, 1))

	assert.Equal(t, byte(1), d.Pixels[5][10])  // one cell, no doubling
	assert.Equal(t, byte(0), d.Pixels[10][20]) // the lores block position stays off

	val, err := d.Get(10, 5)
	require.NoError(t, err)
	assert.Equal(t, byte(1), val)
}

func TestDisplayClear(t *testing.T) {
	tests := []struct {
		name  string
		hires bool
	}{
		{name: "lores", hires: false},
		{name: "hires", hires: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewDisplay(GetConfigForVariant(VariantSuperChip))
			d.Hires = tt.hires
			require.NoError(t, d.Set(0, 0, 1))
			require.NoError(t, d.Set(63, 31, 1)) // valid in both modes

			d.Clear()

			for y := range d.Pixels {
				for x := range d.Pixels[y] {
					assert.Equal(t, byte(0), d.Pixels[y][x], "pixel (%d,%d)", x, y)
				}
			}
		})
	}
}

func TestDisplayBounds(t *testing.T) {
	tests := []struct {
		name  string
		hires bool
		x, y  int
		valid bool
	}{
		{name: "lores bottom-right corner", x: 63, y: 31, valid: true},
		{name: "lores x past the edge", x: 64, y: 0},
		{name: "lores y past the edge", x: 0, y: 32},
		{name: "hires maximum is out of bounds in lores", x: 127, y: 63},
		{name: "hires bottom-right corner", hires: true, x: 127, y: 63, valid: true},
		{name: "hires accepts lores-range coordinates", hires: true, x: 63, y: 31, valid: true},
		{name: "hires x past the edge", hires: true, x: 128, y: 0},
		{name: "hires y past the edge", hires: true, x: 0, y: 64},
		{name: "negative x", x: -1, y: 0},
		{name: "negative y", x: 0, y: -1},
		{name: "negative x and y", hires: true, x: -1, y: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewDisplay(GetConfigForVariant(VariantSuperChip))
			d.Hires = tt.hires

			err := d.Set(tt.x, tt.y, 1)
			if tt.valid {
				require.NoError(t, err)
				val, err := d.Get(tt.x, tt.y)
				require.NoError(t, err)
				assert.Equal(t, byte(1), val, "set pixel must read back")
			} else {
				assert.Error(t, err, "Set(%d, %d) should be out of bounds", tt.x, tt.y)
				_, err = d.Get(tt.x, tt.y)
				assert.Error(t, err, "Get(%d, %d) should be out of bounds", tt.x, tt.y)
			}
		})
	}
}

// Scroll tests run in hires mode: scrolling operates on the raw physical
// buffer, and hires gives a 1:1 mapping between Set/Get coordinates and
// Pixels indices. The lores logical-pixel behavior is covered by the
// opcode-level 00CN/00DN cases.

func newHiresDisplay() *Display {
	d := NewDisplay(GetConfigForVariant(VariantSuperChip))
	d.Hires = true
	return d
}

func wantPixelAt(t *testing.T, d *Display, x, y int, want byte) {
	t.Helper()
	got, err := d.Get(x, y)
	require.NoError(t, err, "display.Get(%d, %d)", x, y)
	assert.Equal(t, want, got, "pixel (%d,%d)", x, y)
}

func TestDisplayScrollDown(t *testing.T) {
	tests := []struct {
		name  string
		n     int
		setup func(t *testing.T, d *Display)
		check func(t *testing.T, d *Display)
	}{
		{
			name: "moves pixels down by n rows",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(10, 5, 1))
				require.NoError(t, d.Set(20, 8, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 10, 7, 1)
				wantPixelAt(t, d, 20, 10, 1)
				wantPixelAt(t, d, 10, 5, 0)
				wantPixelAt(t, d, 20, 8, 0)
			},
		},
		{
			name: "zeroes the vacated top rows",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(5, 1, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 5, 3, 1)
				wantPixelAt(t, d, 5, 0, 0)
				wantPixelAt(t, d, 5, 1, 0)
			},
		},
		{
			name: "destroys content pushed off the bottom",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(10, 63, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 10, 63, 0)
				wantPixelAt(t, d, 10, 0, 0) // no wrap to the top
			},
		},
		{
			name: "shifts every row without smearing",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				for y := range displayHeight {
					for x := range displayWidth {
						d.Pixels[y][x] = byte(y + 1) // row y filled with value y+1
					}
				}
			},
			check: func(t *testing.T, d *Display) {
				for y := range displayHeight {
					want := byte(0)
					if y >= 2 {
						want = byte(y - 1) // original row y-2 held value y-1
					}
					for x := range displayWidth {
						assert.Equal(t, want, d.Pixels[y][x], "pixel (%d,%d)", x, y)
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newHiresDisplay()
			tt.setup(t, d)
			d.ScrollDown(tt.n)
			tt.check(t, d)
		})
	}
}

func TestDisplayScrollUp(t *testing.T) {
	tests := []struct {
		name  string
		n     int
		setup func(t *testing.T, d *Display)
		check func(t *testing.T, d *Display)
	}{
		{
			name: "moves pixels up by n rows",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(10, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 10, 3, 1)
				wantPixelAt(t, d, 10, 5, 0)
			},
		},
		{
			name: "zeroes the vacated bottom rows",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(5, 62, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 5, 60, 1)
				wantPixelAt(t, d, 5, 62, 0)
				wantPixelAt(t, d, 5, 63, 0)
			},
		},
		{
			name: "destroys content pushed off the top",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(10, 0, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 10, 0, 0)
				wantPixelAt(t, d, 10, 63, 0) // no wrap to the bottom
			},
		},
		{
			name: "shifts every row without smearing",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				for y := range displayHeight {
					for x := range displayWidth {
						d.Pixels[y][x] = byte(y + 1)
					}
				}
			},
			check: func(t *testing.T, d *Display) {
				for y := range displayHeight {
					want := byte(0)
					if y < displayHeight-2 {
						want = byte(y + 3) // original row y+2 held value y+3
					}
					for x := range displayWidth {
						assert.Equal(t, want, d.Pixels[y][x], "pixel (%d,%d)", x, y)
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newHiresDisplay()
			tt.setup(t, d)
			d.ScrollUp(tt.n)
			tt.check(t, d)
		})
	}
}

func TestDisplayScrollRight(t *testing.T) {
	tests := []struct {
		name  string
		n     int
		setup func(t *testing.T, d *Display)
		check func(t *testing.T, d *Display)
	}{
		{
			name: "moves pixels right by n columns",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(10, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 12, 5, 1)
				wantPixelAt(t, d, 10, 5, 0)
			},
		},
		{
			name: "zeroes the vacated left columns",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(1, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 3, 5, 1)
				wantPixelAt(t, d, 0, 5, 0)
				wantPixelAt(t, d, 1, 5, 0)
			},
		},
		{
			name: "destroys content pushed off the right edge",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(127, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 127, 5, 0)
				wantPixelAt(t, d, 0, 5, 0) // no wrap to the left
			},
		},
		{
			name: "shifts every column without smearing",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				for x := range displayWidth {
					d.Pixels[5][x] = byte(x + 1) // column x filled with value x+1
				}
			},
			check: func(t *testing.T, d *Display) {
				for x := range displayWidth {
					want := byte(0)
					if x >= 2 {
						want = byte(x - 1) // original column x-2 held value x-1
					}
					assert.Equal(t, want, d.Pixels[5][x], "pixel (%d,5)", x)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newHiresDisplay()
			tt.setup(t, d)
			d.ScrollRight(tt.n)
			tt.check(t, d)
		})
	}
}

func TestDisplayScrollLeft(t *testing.T) {
	tests := []struct {
		name  string
		n     int
		setup func(t *testing.T, d *Display)
		check func(t *testing.T, d *Display)
	}{
		{
			name: "moves pixels left by n columns",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(10, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 8, 5, 1)
				wantPixelAt(t, d, 10, 5, 0)
			},
		},
		{
			name: "zeroes the vacated right columns",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(126, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 124, 5, 1)
				wantPixelAt(t, d, 126, 5, 0)
				wantPixelAt(t, d, 127, 5, 0)
			},
		},
		{
			name: "destroys content pushed off the left edge",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				require.NoError(t, d.Set(0, 5, 1))
			},
			check: func(t *testing.T, d *Display) {
				wantPixelAt(t, d, 0, 5, 0)
				wantPixelAt(t, d, 127, 5, 0) // no wrap to the right
			},
		},
		{
			name: "shifts every column without smearing",
			n:    2,
			setup: func(t *testing.T, d *Display) {
				for x := range displayWidth {
					d.Pixels[5][x] = byte(x + 1)
				}
			},
			check: func(t *testing.T, d *Display) {
				for x := range displayWidth {
					want := byte(0)
					if x < displayWidth-2 {
						want = byte(x + 3) // original column x+2 held value x+3
					}
					assert.Equal(t, want, d.Pixels[5][x], "pixel (%d,5)", x)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newHiresDisplay()
			tt.setup(t, d)
			d.ScrollLeft(tt.n)
			tt.check(t, d)
		})
	}
}
