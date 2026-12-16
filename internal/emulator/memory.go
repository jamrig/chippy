package emulator

import "fmt"

type Memory struct {
	data []byte
	size int
}

func NewMemory(cfg *Config) *Memory {
	size := 4096

	if cfg.ExtendedMemory {
		size = 65536
	}

	return &Memory{
		data: make([]byte, size),
		size: size,
	}
}

func (m *Memory) GetSize() int {
	return m.size
}

func (m *Memory) checkBounds(pos uint) error {
	if int(pos) >= m.size {
		return fmt.Errorf("memory: %w", &OutOfBoundsError{Pos: pos, Size: m.size})
	}

	return nil
}

func (m *Memory) Set(pos uint16, val byte) error {
	if err := m.checkBounds(uint(pos)); err != nil {
		return err
	}

	m.data[pos] = val
	return nil
}

func (m *Memory) Get(pos uint16) (byte, error) {
	if err := m.checkBounds(uint(pos)); err != nil {
		return 0, err
	}

	return m.data[pos], nil
}

func (m *Memory) GetLong(pos uint16) (uint16, error) {
	if err := m.checkBounds(uint(pos) + 1); err != nil {
		return 0, err
	}

	return uint16(m.data[pos])<<8 | uint16(m.data[pos+1]), nil
}
