package emulator

import (
	"math/rand/v2"
)

func (c *CPU) Execute(op uint16) error {
	x := byte(op & 0x0F00 >> 8)
	y := byte(op & 0x00F0 >> 4)
	n := byte(op & 0x000F)
	nn := byte(op & 0x00FF)
	nnn := uint16(op & 0x0FFF)

	switch op & 0xF000 {
	case 0x0000:
		switch op & 0x00F0 {
		case 0x00C0:
			if !c.cfg.Scrolling {
				return &UnknownOpcodeError{Op: op, PC: c.PC}
			}
			return c.opScrollDown(n)
		case 0x00D0:
			if !c.cfg.Scrolling {
				return &UnknownOpcodeError{Op: op, PC: c.PC}
			}
			return c.opScrollUp(n)
		}
		switch op & 0x0FFF {
		case 0x00E0:
			return c.opCls()
		case 0x00EE:
			return c.opRet()
		case 0x00FB:
			if c.cfg.Scrolling {
				return c.opScrollRight()
			}
		case 0x00FC:
			if c.cfg.Scrolling {
				return c.opScrollLeft()
			}
		case 0x00FD:
			return c.opExit()
		case 0x00FE:
			if c.cfg.HiResCapable {
				return c.opHiresOff()
			}
		case 0x00FF:
			if c.cfg.HiResCapable {
				return c.opHiresOn()
			}
		default:
			return nil
		}
	case 0x1000:
		return c.opJp(nnn)
	case 0x2000:
		return c.opCall(nnn)
	case 0x3000:
		return c.opSeVxByte(x, nn)
	case 0x4000:
		return c.opSneVxByte(x, nn)
	case 0x5000:
		switch op & 0x000F {
		case 0x0000:
			return c.opSeVxVy(x, y)
		case 0x0002:
			return c.opStorRange(x, y)
		case 0x0003:
			return c.opLoadRange(x, y)
		}
	case 0x6000:
		return c.opLdVxByte(x, nn)
	case 0x7000:
		return c.opAddVxByte(x, nn)
	case 0x8000:
		switch op & 0x000F {
		case 0x0000:
			return c.opLdVxVy(x, y)
		case 0x0001:
			return c.opOrVxVy(x, y)
		case 0x0002:
			return c.opAndVxVy(x, y)
		case 0x0003:
			return c.opXorVxVy(x, y)
		case 0x0004:
			return c.opAddVxVy(x, y)
		case 0x0005:
			return c.opSubVxVy(x, y)
		case 0x0006:
			return c.opShrVx(x, y)
		case 0x0007:
			return c.opSubnVxVy(x, y)
		case 0x000E:
			return c.opShlVx(x, y)
		}
	case 0x9000:
		switch op & 0x000F {
		case 0x0000:
			return c.opSneVxVy(x, y)
		}
	case 0xA000:
		return c.opLdI(nnn)
	case 0xB000:
		return c.opJpV0(x, nnn)
	case 0xC000:
		return c.opRnd(x, nn)
	case 0xD000:
		return c.opDrw(x, y, n)
	case 0xE000:
		switch op & 0x00FF {
		case 0x009E:
			return c.opSkp(x)
		case 0x00A1:
			return c.opSknp(x)
		}
	case 0xF000:
		switch op & 0x00FF {
		case 0x0001:
			if c.cfg.Dualplane {
				return c.opSelectPlane(x)
			}
		case 0x0002:
			if c.cfg.CustomWaveforms {
				return c.opAudioPattern()
			}
		case 0x0007:
			return c.opLdVxDelay(x)
		case 0x000A:
			return c.opLdVxKey(x)
		case 0x0015:
			return c.opLdDelayVx(x)
		case 0x0018:
			return c.opLdSoundVx(x)
		case 0x001E:
			return c.opAddIVx(x)
		case 0x0029:
			return c.opLdFontVx(x)
		case 0x0030:
			if c.cfg.HiResCapable {
				return c.opLdLargeFontVx(x)
			}
		case 0x0033:
			return c.opLdBcdVx(x)
		case 0x003A:
			if c.cfg.PitchControl {
				return c.opSetPitch(x)
			}
		case 0x0055:
			return c.opLdMemVx(x)
		case 0x0065:
			return c.opLdVxMem(x)
		case 0x0075:
			if c.cfg.FlagRegisters {
				return c.opStorFlags(x)
			}
		case 0x0085:
			if c.cfg.FlagRegisters {
				return c.opLoadFlags(x)
			}
		}

		if c.cfg.LongIRegister && op == 0xF000 {
			addr, err := c.memory.GetLong(c.PC)
			if err != nil {
				return err
			}

			c.PC += 2

			return c.opLdILong(addr)
		}
	}

	return &UnknownOpcodeError{Op: op, PC: c.PC}
}

func (c *CPU) nextIsF000() bool {
	hi, _ := c.memory.Get(c.PC)
	lo, _ := c.memory.Get(c.PC + 1)
	return hi == 0xF0 && lo == 0x00
}

func (c *CPU) skipIf(cond bool) {
	if !cond {
		return
	}

	if c.cfg.LongIRegister && c.nextIsF000() {
		c.PC += 4
		return
	}

	c.PC += 2
}

func (c *CPU) opScrollDown(n byte) error {
	c.display.ScrollDown(int(n))

	return nil
}

func (c *CPU) opScrollUp(n byte) error {
	c.display.ScrollUp(int(n))

	return nil
}

func (c *CPU) opCls() error {
	c.display.Clear()
	return nil
}

func (c *CPU) opRet() error {
	val, err := c.stack.Pop()

	if err != nil {
		return err
	}

	c.PC = val

	return nil
}

func (c *CPU) opScrollRight() error {
	c.display.ScrollRight(4)

	return nil
}

func (c *CPU) opScrollLeft() error {
	c.display.ScrollLeft(4)

	return nil
}

func (c *CPU) opExit() error {
	c.Halted = true
	return nil
}

func (c *CPU) opHiresOff() error {
	c.display.Hires = false
	return nil
}

func (c *CPU) opHiresOn() error {
	c.display.Hires = true
	return nil
}

func (c *CPU) opJp(nnn uint16) error {
	c.PC = nnn

	return nil
}

func (c *CPU) opCall(nnn uint16) error {
	err := c.stack.Push(c.PC)

	if err != nil {
		return err
	}

	c.PC = nnn

	return nil
}

func (c *CPU) opSeVxByte(x, nn byte) error {
	c.skipIf(c.V[x] == nn)

	return nil
}

func (c *CPU) opSneVxByte(x, nn byte) error {
	c.skipIf(c.V[x] != nn)

	return nil
}

func (c *CPU) opSeVxVy(x, y byte) error {
	c.skipIf(c.V[x] == c.V[y])

	return nil
}

func (c *CPU) opStorRange(x, y byte) error {
	dist := int(x) - int(y)
	step := 1
	if dist > 0 {
		step = -1
	} else {
		dist = -dist
	}

	for z := range dist + 1 {
		reg := int(x) + z*step

		if err := c.memory.Set(c.I+uint16(z), c.V[reg]); err != nil {
			return err
		}
	}

	return nil
}

func (c *CPU) opLoadRange(x, y byte) error {
	dist := int(x) - int(y)
	step := 1
	if dist > 0 {
		step = -1
	} else {
		dist = -dist
	}

	for z := range dist + 1 {
		reg := int(x) + z*step

		val, err := c.memory.Get(c.I + uint16(z))
		if err != nil {
			return err
		}

		c.V[reg] = val
	}

	return nil
}

func (c *CPU) opLdVxByte(x, nn byte) error {
	c.V[x] = nn

	return nil
}

func (c *CPU) opAddVxByte(x, nn byte) error {
	c.V[x] += nn

	return nil
}

func (c *CPU) opLdVxVy(x, y byte) error {
	c.V[x] = c.V[y]

	return nil
}

func (c *CPU) opOrVxVy(x, y byte) error {
	c.V[x] |= c.V[y]

	if c.cfg.Quirks.VFReset {
		c.V[15] = 0
	}

	return nil
}

func (c *CPU) opAndVxVy(x, y byte) error {
	c.V[x] &= c.V[y]

	if c.cfg.Quirks.VFReset {
		c.V[15] = 0
	}

	return nil
}

func (c *CPU) opXorVxVy(x, y byte) error {
	c.V[x] ^= c.V[y]

	if c.cfg.Quirks.VFReset {
		c.V[15] = 0
	}

	return nil
}

func (c *CPU) opAddVxVy(x, y byte) error {
	res := int(c.V[x]) + int(c.V[y])
	c.V[x] = byte(res)
	c.V[15] = byte(res >> 8)

	return nil
}

func (c *CPU) opSubVxVy(x, y byte) error {
	res := int(c.V[x]) - int(c.V[y]) + 0x100
	c.V[x] = byte(res)
	c.V[15] = byte(res >> 8)

	return nil
}

func (c *CPU) opShrVx(x, y byte) error {
	src := x
	if !c.cfg.Quirks.ShiftInPlace {
		src = y
	}

	v := c.V[src]
	c.V[x] = v >> 1
	c.V[15] = v & 1

	return nil
}

func (c *CPU) opSubnVxVy(x, y byte) error {
	res := int(c.V[y]) - int(c.V[x]) + 0x100
	c.V[x] = byte(res)
	c.V[15] = byte(res >> 8)

	return nil
}

func (c *CPU) opShlVx(x, y byte) error {
	src := x
	if !c.cfg.Quirks.ShiftInPlace {
		src = y
	}

	v := c.V[src]
	c.V[x] = v << 1
	c.V[15] = v >> 7

	return nil
}

func (c *CPU) opSneVxVy(x, y byte) error {
	c.skipIf(c.V[x] != c.V[y])

	return nil
}

func (c *CPU) opLdI(nnn uint16) error {
	c.I = nnn

	return nil
}

func (c *CPU) opJpV0(x byte, nnn uint16) error {
	jmp := nnn

	if c.cfg.Quirks.JumpWithVX {
		jmp += uint16(c.V[x])
	} else {
		jmp += uint16(c.V[0])
	}

	c.PC = jmp

	return nil
}

func (c *CPU) opRnd(x, nn byte) error {
	c.V[x] = byte(rand.Uint()) & nn

	return nil
}

func (c *CPU) opDrw(x, y, n byte) error {
	if c.cfg.Quirks.DisplayWait && c.drewThisFrame {
		c.PC -= 2
		return nil
	}

	c.drewThisFrame = true

	rows := n
	width := 8

	if n == 0 {
		if !c.cfg.ExtendedSprites {
			return nil
		}

		rows = 16
		width = 16
	}

	sprite := make([]byte, int(rows)*width/8)

	for i := range sprite {
		b, err := c.memory.Get(c.I + uint16(i))

		if err != nil {
			return err
		}

		sprite[i] = b
	}

	if c.display.DrawSprite(int(c.V[x]), int(c.V[y]), sprite, width) {
		c.V[15] = 1
	} else {
		c.V[15] = 0
	}

	return nil
}

func (c *CPU) opSkp(x byte) error {
	c.skipIf(c.Keys[c.V[x]])
	return nil
}

func (c *CPU) opSknp(x byte) error {
	c.skipIf(!c.Keys[c.V[x]])
	return nil
}

func (c *CPU) opSelectPlane(x byte) error {
	c.display.Plane = x
	return nil
}

func (c *CPU) opAudioPattern() error {
	for i := range 16 {
		b, err := c.memory.Get(c.I + uint16(i))
		if err != nil {
			return err
		}

		c.Pattern[i] = b
	}

	return nil
}

func (c *CPU) opLdVxDelay(x byte) error {
	c.V[x] = c.DT

	return nil
}

func (c *CPU) opLdVxKey(x byte) error {
	c.WaitKey = new(x)

	return nil
}

func (c *CPU) opLdDelayVx(x byte) error {
	c.DT = c.V[x]

	return nil
}

func (c *CPU) opLdSoundVx(x byte) error {
	c.ST = c.V[x]

	return nil
}

func (c *CPU) opAddIVx(x byte) error {
	c.I += uint16(c.V[x])

	return nil
}

func (c *CPU) opLdFontVx(x byte) error {
	c.I = fontBase + 5*uint16(c.V[x]&0x0F)

	return nil
}

func (c *CPU) opLdLargeFontVx(x byte) error {
	c.I = largeFontBase + 10*uint16(c.V[x]&0x0F)
	return nil
}

func (c *CPU) opLdBcdVx(x byte) error {
	v := c.V[x]

	if err := c.memory.Set(c.I, v/100); err != nil {
		return err
	}

	if err := c.memory.Set(c.I+1, (v/10)%10); err != nil {
		return err
	}

	return c.memory.Set(c.I+2, v%10)
}

func (c *CPU) opSetPitch(x byte) error {
	c.Pitch = c.V[x]
	return nil
}

func (c *CPU) opLdMemVx(x byte) error {
	for i := 0; i <= int(x); i++ {
		if err := c.memory.Set(c.I+uint16(i), c.V[i]); err != nil {
			return err
		}
	}

	if c.cfg.Quirks.MemoryIncrement {
		c.I += uint16(x) + 1
	}

	return nil
}

func (c *CPU) opLdVxMem(x byte) error {
	for i := 0; i <= int(x); i++ {
		val, err := c.memory.Get(c.I + uint16(i))

		if err != nil {
			return err
		}

		c.V[i] = val
	}

	if c.cfg.Quirks.MemoryIncrement {
		c.I += uint16(x) + 1
	}

	return nil
}

func (c *CPU) opStorFlags(x byte) error {
	for i := range x + 1 {
		c.Flags[i] = c.V[i]
	}

	return nil
}

func (c *CPU) opLoadFlags(x byte) error {
	for i := range x + 1 {
		c.V[i] = c.Flags[i]
	}

	return nil
}

func (c *CPU) opLdILong(nnnn uint16) error {
	c.I = nnnn

	return nil
}
