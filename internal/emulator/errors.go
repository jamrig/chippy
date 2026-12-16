package emulator

import (
	"errors"
	"fmt"
)

var (
	ErrOutOfBounds    = &OutOfBoundsError{}
	ErrStackUnderflow = errors.New("stack underflow")
	ErrStackOverflow  = errors.New("stack overflow")
	ErrUnknownOpcode  = &UnknownOpcodeError{}
)

type OutOfBoundsError struct {
	Pos  uint16
	Size int
}

func (e *OutOfBoundsError) Error() string {
	return fmt.Sprintf("position %#04x out of bounds (size %d)", e.Pos, e.Size)
}

func (e *OutOfBoundsError) Is(target error) bool { return target == ErrOutOfBounds }

type UnknownOpcodeError struct {
	Op uint16
	PC uint16
}

func (e *UnknownOpcodeError) Error() string {
	return fmt.Sprintf("unknown opcode %#04x at %#04x", e.Op, e.PC)
}

func (e *UnknownOpcodeError) Is(target error) bool { return target == ErrUnknownOpcode }
