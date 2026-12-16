package emulator_test

import (
	"testing"

	"github.com/jamrig/chippy/internal/emulator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemory(t *testing.T) {
	configs := []struct {
		name string
		cfg  emulator.Config
		size int
		last uint16 // the highest valid address
	}{
		{name: "standard 4KB", cfg: emulator.Config{}, size: 4096, last: 4095},
		{name: "extended 64KB", cfg: emulator.Config{ExtendedMemory: true}, size: 65536, last: 65535},
	}

	for _, tc := range configs {
		t.Run(tc.name, func(t *testing.T) {
			behaviors := []struct {
				name string
				run  func(t *testing.T, m *emulator.Memory)
			}{
				{
					name: "reports the configured size",
					run: func(t *testing.T, m *emulator.Memory) {
						assert.Equal(t, tc.size, m.GetSize())
					},
				},
				{
					name: "fresh memory reads as zero",
					run: func(t *testing.T, m *emulator.Memory) {
						val, err := m.Get(0)
						require.NoError(t, err)
						assert.Equal(t, byte(0), val)
					},
				},
				{
					name: "set then get round-trips",
					run: func(t *testing.T, m *emulator.Memory) {
						require.NoError(t, m.Set(0x123, 42))

						val, err := m.Get(0x123)
						require.NoError(t, err)
						assert.Equal(t, byte(42), val)
					},
				},
				{
					name: "set overwrites an existing value",
					run: func(t *testing.T, m *emulator.Memory) {
						require.NoError(t, m.Set(0x123, 42))
						require.NoError(t, m.Set(0x123, 255))

						val, err := m.Get(0x123)
						require.NoError(t, err)
						assert.Equal(t, byte(255), val)
					},
				},
				{
					name: "independent addresses do not interfere",
					run: func(t *testing.T, m *emulator.Memory) {
						require.NoError(t, m.Set(0, 42))
						require.NoError(t, m.Set(10, 255))

						val, err := m.Get(0)
						require.NoError(t, err)
						assert.Equal(t, byte(42), val)

						val, err = m.Get(10)
						require.NoError(t, err)
						assert.Equal(t, byte(255), val)
					},
				},
				{
					name: "the last valid address is readable and writable",
					run: func(t *testing.T, m *emulator.Memory) {
						require.NoError(t, m.Set(tc.last, 0xFF))

						val, err := m.Get(tc.last)
						require.NoError(t, err)
						assert.Equal(t, byte(0xFF), val)
					},
				},
			}

			for _, tt := range behaviors {
				t.Run(tt.name, func(t *testing.T) {
					tt.run(t, emulator.NewMemory(&tc.cfg))
				})
			}
		})
	}
}

func TestMemoryOutOfBounds(t *testing.T) {
	m := emulator.NewMemory(&emulator.Config{}) // 4KB

	t.Run("get past the end reports out of bounds", func(t *testing.T) {
		_, err := m.Get(4096)
		assert.ErrorIs(t, err, emulator.ErrOutOfBounds)
	})

	t.Run("set past the end reports out of bounds", func(t *testing.T) {
		err := m.Set(4096, 0xFF)
		assert.ErrorIs(t, err, emulator.ErrOutOfBounds)
	})

	t.Run("the maximum uint16 address is out of bounds too", func(t *testing.T) {
		_, err := m.Get(0xFFFF)
		assert.ErrorIs(t, err, emulator.ErrOutOfBounds)
	})
}

func TestMemoryExtendedCoversFullAddressSpace(t *testing.T) {
	// With 64KB of memory, every uint16 address is valid: 65536 (the first
	// out-of-bounds position) is not representable in uint16, so the bounds
	// check can never trip. The highest address must therefore work.
	m := emulator.NewMemory(&emulator.Config{ExtendedMemory: true})

	val, err := m.Get(0xFFFF)
	require.NoError(t, err)
	assert.Equal(t, byte(0), val)
}

func TestMemoryGetLong(t *testing.T) {
	t.Run("reads two bytes as a big-endian word", func(t *testing.T) {
		m := emulator.NewMemory(&emulator.Config{})
		require.NoError(t, m.Set(0x100, 0x12))
		require.NoError(t, m.Set(0x101, 0x34))

		val, err := m.GetLong(0x100)
		require.NoError(t, err)
		assert.Equal(t, uint16(0x1234), val)
	})

	t.Run("reads zero from fresh memory", func(t *testing.T) {
		m := emulator.NewMemory(&emulator.Config{})

		val, err := m.GetLong(0x200)
		require.NoError(t, err)
		assert.Equal(t, uint16(0), val)
	})

	t.Run("reads the last full word at the end of extended memory", func(t *testing.T) {
		m := emulator.NewMemory(&emulator.Config{ExtendedMemory: true})
		require.NoError(t, m.Set(0xFFFE, 0xAB))
		require.NoError(t, m.Set(0xFFFF, 0xCD))

		val, err := m.GetLong(0xFFFE)
		require.NoError(t, err)
		assert.Equal(t, uint16(0xABCD), val)
	})

	t.Run("errors when the high byte is out of bounds", func(t *testing.T) {
		m := emulator.NewMemory(&emulator.Config{}) // 4KB

		_, err := m.GetLong(4096)
		assert.ErrorIs(t, err, emulator.ErrOutOfBounds)
	})

	t.Run("errors when the low byte is out of bounds", func(t *testing.T) {
		m := emulator.NewMemory(&emulator.Config{}) // 4KB

		_, err := m.GetLong(4095) // high byte at 4095 is valid, low byte at 4096 is not
		assert.ErrorIs(t, err, emulator.ErrOutOfBounds)
	})

	t.Run("errors when the low byte would wrap past the end of memory", func(t *testing.T) {
		m := emulator.NewMemory(&emulator.Config{ExtendedMemory: true})

		// pos+1 must not silently wrap 0xFFFF -> 0x0000 and read address 0
		_, err := m.GetLong(0xFFFF)
		assert.ErrorIs(t, err, emulator.ErrOutOfBounds)
	})
}
