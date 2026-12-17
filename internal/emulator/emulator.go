package emulator

import "fmt"

type Emulator struct {
	cfg *Config
	cpu *CPU
}

func NewEmulator(variant Variant) *Emulator {
	cfg := GetConfigForVariant(variant)
	mem := NewMemory(cfg)
	stack := NewStack(cfg)
	display := NewDisplay(cfg)

	return &Emulator{
		cfg: cfg,
		cpu: NewCPU(cfg, mem, stack, display),
	}
}

func (e *Emulator) LoadROM(rom []byte) error {
	for i, b := range rom {
		if err := e.cpu.memory.Set(0x200+uint16(i), b); err != nil {
			return err
		}
	}

	return nil
}

func (e *Emulator) RunCycles(n int) {
	for range n {
		if e.cpu.Halted {
			return
		}

		if err := e.cpu.Cycle(); err != nil {
			fmt.Errorf("emulator: %w", err)
		}
	}
}

func (e *Emulator) TickTimers() {
	e.cpu.TickTimers()
}

func (e *Emulator) SetKey(k byte, down bool) {
	e.cpu.SetKey(k, down)
}

func (e *Emulator) Display() [64][128]byte {
	return e.cpu.display.Pixels
}

func (e *Emulator) ST() byte {
	return e.cpu.ST
}
