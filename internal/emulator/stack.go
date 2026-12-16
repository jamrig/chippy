package emulator

import (
	"fmt"
)

type Stack struct {
	depth int
	data  []uint16
}

func NewStack(cfg *Config) *Stack {
	return &Stack{
		depth: int(cfg.StackDepth),
		data:  make([]uint16, 0),
	}
}

func (s *Stack) Push(val uint16) error {
	if len(s.data) >= s.depth {
		return fmt.Errorf("stack: %w", ErrStackOverflow)
	}

	s.data = append(s.data, val)
	return nil
}

func (s *Stack) Pop() (uint16, error) {
	if len(s.data) == 0 {
		return 0, fmt.Errorf("stack: %w", ErrStackUnderflow)
	}

	last := s.data[len(s.data)-1]
	s.data = s.data[:len(s.data)-1]

	return last, nil
}

func (s *Stack) Peek() (uint16, error) {
	if len(s.data) == 0 {
		return 0, fmt.Errorf("stack: %w", ErrStackUnderflow)
	}

	return s.data[len(s.data)-1], nil
}
