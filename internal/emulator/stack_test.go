package emulator

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestStack(depth uint) *Stack {
	return NewStack(&Config{StackDepth: depth})
}

func pushAll(t *testing.T, s *Stack, vals ...uint16) {
	t.Helper()
	for i, val := range vals {
		require.NoError(t, s.Push(val), "Push(%#04x) at %d", val, i)
	}
}

func TestStackPushPop(t *testing.T) {
	tests := []struct {
		name string
		push []uint16
	}{
		{name: "single value", push: []uint16{0x0200}},
		{name: "zero value", push: []uint16{0x0000}},
		{name: "multiple values come back in LIFO order", push: []uint16{0x0200, 0x0210, 0x0220}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestStack(16)
			pushAll(t, s, tt.push...)

			for i, want := range slices.Backward(tt.push) {
				got, err := s.Pop()
				require.NoError(t, err, "Pop() %d", i)
				assert.Equal(t, want, got, "Pop() %d", i)
			}
		})
	}
}

func TestStackPopUnderflow(t *testing.T) {
	tests := []struct {
		name  string
		ready func(t *testing.T, s *Stack)
	}{
		{
			name:  "on a fresh stack",
			ready: func(t *testing.T, s *Stack) {},
		},
		{
			name: "after draining all pushes",
			ready: func(t *testing.T, s *Stack) {
				pushAll(t, s, 0x0200, 0x0210)
				for range 2 {
					_, err := s.Pop()
					require.NoError(t, err, "Pop() during setup")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestStack(16)
			tt.ready(t, s)

			_, err := s.Pop()
			assert.ErrorIs(t, err, ErrStackUnderflow)
		})
	}
}

func TestStackPeek(t *testing.T) {
	t.Run("returns the top value without removing it", func(t *testing.T) {
		s := newTestStack(16)
		pushAll(t, s, 0x0234)

		for range 2 { // peeking twice must not consume the value
			got, err := s.Peek()
			require.NoError(t, err)
			assert.Equal(t, uint16(0x0234), got)
		}

		got, err := s.Pop()
		require.NoError(t, err, "Pop() after peeking")
		assert.Equal(t, uint16(0x0234), got, "Pop() after peeking")
	})

	t.Run("underflows on an empty stack", func(t *testing.T) {
		s := newTestStack(16)

		_, err := s.Peek()
		assert.ErrorIs(t, err, ErrStackUnderflow)
	})
}

func TestStackOverflow(t *testing.T) {
	tests := []struct {
		name  string
		depth uint
	}{
		{name: "VIP depth of 12", depth: 12},
		{name: "S-CHIP depth of 16", depth: 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestStack(tt.depth)

			pushed := make([]uint16, tt.depth)
			for i := range pushed {
				pushed[i] = uint16(i)
			}
			pushAll(t, s, pushed...)

			err := s.Push(0xFFFF)
			assert.ErrorIs(t, err, ErrStackOverflow)

			// the failed push must leave the stack intact
			got, err := s.Peek()
			require.NoError(t, err)
			assert.Equal(t, pushed[tt.depth-1], got)

			for i, want := range slices.Backward(pushed) {
				got, err := s.Pop()
				require.NoError(t, err, "Pop() %d after overflow", i)
				assert.Equal(t, want, got, "Pop() %d after overflow", i)
			}
		})
	}
}
