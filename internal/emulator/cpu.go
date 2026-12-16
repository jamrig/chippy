package emulator

type CPU struct {
	// registers
	V     [16]byte
	I     uint16
	PC    uint16
	DT    byte
	ST    byte
	Flags [16]byte
	// subsystems
	memory  *Memory
	stack   *Stack
	display *Display
	// input
	Keys    [16]bool
	WaitKey *byte
	// audio
	Pattern [16]byte
	Pitch   byte
	// config
	cfg    *Config
	Halted bool
}

func NewCPU(
	cfg *Config, memory *Memory, stack *Stack, display *Display) *CPU {
	return &CPU{
		memory:  memory,
		stack:   stack,
		display: display,
		cfg:     cfg,
		Pitch:   64,
	}
}

func (c *CPU) Fetch() (uint16, error) {
	op, err := c.memory.GetLong(c.PC)
	if err != nil {
		return 0, err
	}

	c.PC += 2

	return op, nil
}

func (c *CPU) Cycle() error {
	if c.WaitKey != nil {
		return nil
	}

	op, err := c.Fetch()
	if err != nil {
		return err
	}

	return c.Execute(op)
}

func (c *CPU) TickTimers() {
	if c.DT > 0 {
		c.DT--
	}

	if c.ST > 0 {
		c.ST--
	}
}

func (c *CPU) SetKey(k byte, down bool) {
	c.Keys[k] = down

	if c.WaitKey == nil {
		return
	}

	if down {
		c.V[*c.WaitKey] = k
		return
	}

	if c.V[*c.WaitKey] == k {
		c.WaitKey = nil
	}
}
