package emulator_test

import (
	"testing"

	"github.com/jamrig/chippy/internal/emulator"
	"github.com/stretchr/testify/assert"
)

var cfgStandard = emulator.Config{
	ExtendedMemory: false,
}

var cfgExtended = emulator.Config{
	ExtendedMemory: true,
}

func TestSuite(t *testing.T) {
	configs := []*emulator.Config{
		&emulator.Config{ExtendedMemory: false},
		&emulator.Config{ExtendedMemory: true},
	}

	for _, cfg := range configs {
		name := "StandardMemory"

		if cfg.ExtendedMemory {
			name = "ExtendedMemory"
		}

		t.Run(name, func(t *testing.T) {
			t.Run("GetSize", func(t *testing.T) {
				testGetSize(t, cfg)
			})
			t.Run("GetOutOfBounds", func(t *testing.T) {
				testGetOutOfBounds(t, cfg)
			})
			t.Run("GetOnThreshold", func(t *testing.T) {
				testGetOnThreshold(t, cfg)
			})
			t.Run("SetOutOfBounds", func(t *testing.T) {
				testSetOutOfBounds(t, cfg)
			})
			t.Run("SetOnThreshold", func(t *testing.T) {
				testSetOnThreshold(t, cfg)
			})
			t.Run("GetInitialData", func(t *testing.T) {
				testGetInitialData(t, cfg)
			})
			t.Run("SetByte", func(t *testing.T) {
				testSetByte(t, cfg)
			})
			t.Run("OverrideByte", func(t *testing.T) {
				testOverrideByte(t, cfg)
			})
			t.Run("SetMultipleBytes", func(t *testing.T) {
				testSetMultipleBytes(t, cfg)
			})
		})
	}
}

func testGetSize(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	var want uint = 4096

	if cfg.ExtendedMemory {
		want = 65536
	}

	assert.Equal(t, want, emulator.NewMemory(cfg).GetSize())
}

func testGetInitialData(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	val, err := emulator.NewMemory(cfg).Get(0)
	assert.NoError(t, err)
	assert.Equal(t, byte(0), val)
}

func testGetOutOfBounds(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	var pos uint = 4096

	if cfg.ExtendedMemory {
		pos = 65536
	}

	_, err := emulator.NewMemory(cfg).Get(pos)
	assert.Error(t, err)
}

func testGetOnThreshold(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	var pos uint = 4095

	if cfg.ExtendedMemory {
		pos = 65535
	}

	val, err := emulator.NewMemory(cfg).Get(pos)
	assert.NoError(t, err)
	assert.Equal(t, byte(0), val)
}

func testSetOutOfBounds(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	var pos uint = 4096

	if cfg.ExtendedMemory {
		pos = 65536
	}

	err := emulator.NewMemory(cfg).Set(pos, byte(0))
	assert.Error(t, err)
}

func testSetOnThreshold(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	var pos uint = 4095

	if cfg.ExtendedMemory {
		pos = 65535
	}

	err := emulator.NewMemory(cfg).Set(pos, byte(0))
	assert.NoError(t, err)
}

func testSetByte(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	m := emulator.NewMemory(cfg)

	err := m.Set(0, byte(42))
	assert.NoError(t, err)

	val, err := m.Get(0)
	assert.NoError(t, err)
	assert.Equal(t, byte(42), val)
}

func testOverrideByte(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	m := emulator.NewMemory(cfg)

	err := m.Set(0, byte(42))
	assert.NoError(t, err)

	err = m.Set(0, byte(255))
	assert.NoError(t, err)

	val, err := m.Get(0)
	assert.NoError(t, err)
	assert.Equal(t, byte(255), val)
}

func testSetMultipleBytes(t *testing.T, cfg *emulator.Config) {
	t.Helper()

	m := emulator.NewMemory(cfg)

	err := m.Set(0, byte(42))
	assert.NoError(t, err)

	err = m.Set(10, byte(255))
	assert.NoError(t, err)

	val, err := m.Get(0)
	assert.NoError(t, err)
	assert.Equal(t, byte(42), val)

	val, err = m.Get(10)
	assert.NoError(t, err)
	assert.Equal(t, byte(255), val)
}
