package emulator

import (
	"errors"
	"fmt"
)

var (
	ErrOutOfBounds      = &OutOfBoundsError{}
	ErrStackUnderflow   = errors.New("stack underflow")
	ErrStackOverflow    = errors.New("stack overflow")
	ErrUnknownOpcode    = &UnknownOpcodeError{}
	ErrPixelOutOfBounds = &PixelOutOfBoundsError{}
)

type OutOfBoundsError struct {
	Pos  uint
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

type PixelOutOfBoundsError struct {
	X, Y int
}

func (e *PixelOutOfBoundsError) Error() string {
	return fmt.Sprintf("pixel (%d, %d) out of bounds", e.X, e.Y)
}

func (e *PixelOutOfBoundsError) Is(target error) bool { return target == ErrPixelOutOfBounds }
