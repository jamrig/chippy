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
