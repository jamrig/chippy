package emulator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCPU(t *testing.T, quirks *Quirks, variant Variant) *CPU {
	t.Helper()
	if variant == "" {
		variant = VariantVipChip8
	}
	cfg := GetConfigForVariant(variant)
	if quirks != nil {
		cfg.Quirks = *quirks
	}
	cpu := NewCPU(cfg, NewMemory(cfg), NewStack(cfg), NewDisplay(cfg))
	cpu.PC = 0x200
	return cpu
}

func wantPC(t *testing.T, c *CPU, want uint16) {
	t.Helper()
	assert.Equal(t, want, c.PC, "PC")
}

func wantReg(t *testing.T, c *CPU, x int, want byte) {
	t.Helper()
	assert.Equal(t, want, c.V[x], "V%d", x)
}

// register, and execution resumes only when that key is released (the
// Timendus keypad test's NOT HALTING / NOT RELEASED contracts).
func TestFX0AKeyDelivery(t *testing.T) {
	t.Run("a fresh press is stored into the waiting register", func(t *testing.T) {
		c := newTestCPU(t, nil, "")
		require.NoError(t, c.Execute(0xF30A))
		require.NotNil(t, c.WaitKey)

		c.SetKey(0xA, true)

		wantReg(t, c, 3, 0x0A)
		assert.NotNil(t, c.WaitKey, "still waiting for the key to be released")
	})

	t.Run("execution resumes when the key is released", func(t *testing.T) {
		c := newTestCPU(t, nil, "")
		require.NoError(t, c.Execute(0xF30A))
		require.NotNil(t, c.WaitKey, "FX0A should be waiting")

		c.SetKey(0xA, true)
		c.SetKey(0xA, false)

		assert.Nil(t, c.WaitKey, "release should clear the wait")
	})

	t.Run("releasing a different key does not resume", func(t *testing.T) {
		c := newTestCPU(t, nil, "")
		require.NoError(t, c.Execute(0xF30A))

		c.SetKey(0xA, true)
		c.SetKey(0x5, false)

		assert.NotNil(t, c.WaitKey, "the pressed key is still held")
	})
}

// These tests drive CPU.Execute directly with fully formed opcodes, one
// instruction per case, and assert against the known CHIP-8 specification
// (Cowgod's reference / devernay's technical reference).
//
// Conventions:
//   - Execute assumes PC has already been advanced past the opcode by Fetch,
//     so "skip" instructions add 2 to PC inside Execute. Tests start PC at
//     0x200 and expect 0x202 after a skip.
//   - Cases default to the VIP (VariantVipChip8) quirk preset. Quirk-sensitive
//     instructions (8XY1-3, 8XY6/8XYE, FX55/FX65, BNNN, DXYN) have one case
//     per side of their fork, selected via the quirks field.
//   - DisplayWait is not covered here: it governs frame pacing rather than
//     Execute's state transitions, so it needs cycle-level tests instead.

// Must match the base address of the built-in font in memory. The standard
// convention is 0x50 (the 80 bytes after the reserved area at 0x000).
const testFontBase = 0x50

func wantPixel(t *testing.T, c *CPU, x, y int, want byte) {
	t.Helper()
	got, err := c.display.Get(x, y)
	require.NoError(t, err, "display.Get(%d, %d)", x, y)
	assert.Equal(t, want, got, "pixel (%d,%d)", x, y)
}

func setPixel(t *testing.T, c *CPU, x, y int, v byte) {
	t.Helper()
	require.NoError(t, c.display.Set(x, y, v), "setup: display.Set(%d, %d)", x, y)
}

func setMem(t *testing.T, c *CPU, pos uint16, val byte) {
	t.Helper()
	require.NoError(t, c.memory.Set(pos, val), "setup: memory.Set(%#04x)", pos)
}

func wantMem(t *testing.T, c *CPU, pos uint16, want byte) {
	t.Helper()
	got, err := c.memory.Get(pos)
	require.NoError(t, err, "memory.Get(%#04x)", pos)
	assert.Equal(t, want, got, "mem[%#04x]", pos)
}

// setF000Pair places a double-wide F000 NNNN instruction at PC, so skip
// tests can verify that skips jump over the entire 4-byte pair.
func setF000Pair(t *testing.T, c *CPU) {
	t.Helper()
	setMem(t, c, 0x200, 0xF0)
	setMem(t, c, 0x201, 0x00)
	setMem(t, c, 0x202, 0x12) // second word — content irrelevant
	setMem(t, c, 0x203, 0x34)
}

func TestExecute(t *testing.T) {
	tests := []struct {
		name    string
		op      uint16
		quirks  *Quirks
		variant Variant // "" defaults to VIP
		setup   func(t *testing.T, c *CPU)
		wantErr bool
		check   func(t *testing.T, c *CPU)
	}{
		// --- 0xxx: system ---

		{
			name: "0NNN machine code call is ignored",
			op:   0x0FFF,
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},
		{
			name: "00E0 CLS clears the display",
			op:   0x00E0,
			setup: func(t *testing.T, c *CPU) {
				setPixel(t, c, 0, 0, 1)
				setPixel(t, c, 63, 31, 1)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 0)
				wantPixel(t, c, 63, 31, 0)
			},
		},
		{
			name:  "00EE RET pops the return address into PC",
			op:    0x00EE,
			setup: func(t *testing.T, c *CPU) { c.stack.Push(0x0300) },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x0300)
			},
		},
		{
			name:    "00FF HIRES switches the display to hires on S-CHIP",
			op:      0x00FF,
			variant: VariantSuperChip,
			check: func(t *testing.T, c *CPU) {
				assert.True(t, c.display.Hires)
			},
		},
		{
			name:    "00FE LORES switches the display back to lores",
			op:      0x00FE,
			variant: VariantSuperChip,
			setup:   func(t *testing.T, c *CPU) { c.display.Hires = true },
			check: func(t *testing.T, c *CPU) {
				assert.False(t, c.display.Hires)
			},
		},
		{
			name:    "00FF HIRES is not valid on VIP",
			op:      0x00FF,
			variant: VariantVipChip8,
			wantErr: true,
			check: func(t *testing.T, c *CPU) {
				assert.False(t, c.display.Hires)
			},
		},
		{
			name:    "00FE LORES is not valid on VIP",
			op:      0x00FE,
			variant: VariantVipChip8,
			wantErr: true,
		},

		// --- 00Cx/00Dx/00FB/00FC: scrolling (S-CHIP 1.1+, 00DN: XO only) ---

		{
			name:    "00CN scrolls the display down by N logical pixels (modern S-CHIP)",
			op:      0x00C2,
			variant: VariantSuperChip,
			setup:   func(t *testing.T, c *CPU) { setPixel(t, c, 10, 5, 1) },
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 10, 7, 1) // 2 logical = 4 physical rows
				wantPixel(t, c, 10, 5, 0)
			},
		},
		{
			name:    "00DN scrolls the display up on XO-CHIP",
			op:      0x00D2,
			variant: VariantXOChip,
			setup:   func(t *testing.T, c *CPU) { setPixel(t, c, 10, 5, 1) },
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 10, 3, 1)
				wantPixel(t, c, 10, 5, 0)
			},
		},
		{
			name:    "00FB scrolls the display right by 4 logical pixels",
			op:      0x00FB,
			variant: VariantSuperChip,
			setup:   func(t *testing.T, c *CPU) { setPixel(t, c, 10, 5, 1) },
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 14, 5, 1) // 4 logical = 8 physical columns
				wantPixel(t, c, 10, 5, 0)
			},
		},
		{
			name:    "00FC scrolls the display left by 4 logical pixels",
			op:      0x00FC,
			variant: VariantSuperChip,
			setup:   func(t *testing.T, c *CPU) { setPixel(t, c, 10, 5, 1) },
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 6, 5, 1)
				wantPixel(t, c, 10, 5, 0)
			},
		},
		{
			name:    "00FB scrolls by 4 pixels in hires too",
			op:      0x00FB,
			variant: VariantSuperChip,
			setup: func(t *testing.T, c *CPU) {
				c.display.Hires = true
				setPixel(t, c, 70, 5, 1)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 74, 5, 1)
				wantPixel(t, c, 70, 5, 0)
			},
		},
		{
			name:    "00DN scrolling moves content off the screen without wrapping",
			op:      0x00D2,
			variant: VariantXOChip,
			setup:   func(t *testing.T, c *CPU) { setPixel(t, c, 10, 1, 1) },
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 10, 0, 0) // scrolled past the top, gone
			},
		},
		{
			name:    "00CN scroll is not valid on VIP",
			op:      0x00C2,
			variant: VariantVipChip8,
			wantErr: true,
		},
		{
			name:    "00DN scroll up works on S-CHIP too (no XO gate — same machinery as 00CN)",
			op:      0x00D2,
			variant: VariantSuperChip,
			setup:   func(t *testing.T, c *CPU) { setPixel(t, c, 10, 5, 1) },
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 10, 3, 1)
				wantPixel(t, c, 10, 5, 0)
			},
		},
		{
			name:    "00FD EXIT halts the interpreter",
			op:      0x00FD,
			variant: VariantSuperChip,
			check: func(t *testing.T, c *CPU) {
				assert.True(t, c.Halted)
			},
		},
		{
			name:    "00FD EXIT is valid even on VIP (no gate — it needs no resources)",
			op:      0x00FD,
			variant: VariantVipChip8,
			check: func(t *testing.T, c *CPU) {
				assert.True(t, c.Halted)
			},
		},

		// --- 1xxx, 2xxx: jumps and calls ---

		{
			name: "1NNN JP sets PC to nnn",
			op:   0x1234,
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x0234)
			},
		},
		{
			name: "2NNN CALL pushes PC and jumps to nnn",
			op:   0x2345,
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x0345)
				top, err := c.stack.Peek()
				require.NoError(t, err)
				assert.Equal(t, uint16(0x200), top, "stack top after CALL")
			},
		},

		// --- 3xxx, 4xxx, 5xxx, 9xxx: skips ---

		{
			name:  "3XNN SE skips when VX == nn",
			op:    0x3342,
			setup: func(t *testing.T, c *CPU) { c.V[3] = 0x42 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x202)
			},
		},
		{
			name:  "3XNN SE does not skip when VX != nn",
			op:    0x3342,
			setup: func(t *testing.T, c *CPU) { c.V[3] = 0x43 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},
		{
			name:  "4XNN SNE skips when VX != nn",
			op:    0x4342,
			setup: func(t *testing.T, c *CPU) { c.V[3] = 0x43 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x202)
			},
		},
		{
			name:  "4XNN SNE does not skip when VX == nn",
			op:    0x4342,
			setup: func(t *testing.T, c *CPU) { c.V[3] = 0x42 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},
		{
			name: "5XY0 SE skips when VX == VY",
			op:   0x5290,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x07
				c.V[9] = 0x07
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x202)
			},
		},
		{
			name: "5XY0 SE does not skip when VX != VY",
			op:   0x5290,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x07
				c.V[9] = 0x08
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},
		{
			name:    "5XY1 is not a valid instruction",
			op:      0x5291,
			wantErr: true,
		},

		// --- 5XY2/5XY3: register range save/load (XO-CHIP) ---

		{
			name: "5XY2 STOR saves VX-VY to memory in ascending order",
			op:   0x5242, // X=2, Y=4, N=2 = STOR
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x11
				c.V[3] = 0x22
				c.V[4] = 0x33
				c.I = 0x400
			},
			check: func(t *testing.T, c *CPU) {
				wantMem(t, c, 0x400, 0x11)
				wantMem(t, c, 0x401, 0x22)
				wantMem(t, c, 0x402, 0x33)
				assert.Equal(t, uint16(0x400), c.I, "I must not move")
			},
		},
		{
			name: "5XY2 STOR saves descending when X > Y",
			op:   0x5422, // X=4, Y=2, N=2 = STOR
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x11
				c.V[3] = 0x22
				c.V[4] = 0x33
				c.I = 0x400
			},
			check: func(t *testing.T, c *CPU) {
				wantMem(t, c, 0x400, 0x33) // V4 first
				wantMem(t, c, 0x401, 0x22)
				wantMem(t, c, 0x402, 0x11)
			},
		},
		{
			name: "5XY3 LOAD fills VX-VY from memory in ascending order",
			op:   0x5243, // X=2, Y=4, N=3 = LOAD
			setup: func(t *testing.T, c *CPU) {
				c.I = 0x400
				setMem(t, c, 0x400, 0x11)
				setMem(t, c, 0x401, 0x22)
				setMem(t, c, 0x402, 0x33)
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x11)
				wantReg(t, c, 3, 0x22)
				wantReg(t, c, 4, 0x33)
				assert.Equal(t, uint16(0x400), c.I, "I must not move")
			},
		},
		{
			name: "5XY3 LOAD fills descending when X > Y",
			op:   0x5423,
			setup: func(t *testing.T, c *CPU) {
				c.I = 0x400
				setMem(t, c, 0x400, 0x11)
				setMem(t, c, 0x401, 0x22)
				setMem(t, c, 0x402, 0x33)
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 4, 0x11) // V4 = mem[I+0]
				wantReg(t, c, 3, 0x22)
				wantReg(t, c, 2, 0x33)
			},
		},
		{
			name: "9XY0 SNE skips when VX != VY",
			op:   0x9290,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x07
				c.V[9] = 0x08
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x202)
			},
		},
		{
			name: "9XY0 SNE does not skip when VX == VY",
			op:   0x9290,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x07
				c.V[9] = 0x07
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},
		{
			name:    "9XY1 is not a valid instruction",
			op:      0x9291,
			wantErr: true,
		},

		// --- skips over a double-wide F000 NNNN instruction ---

		{
			name:    "3XNN SE skips over a following F000 NNNN pair",
			op:      0x3342,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setF000Pair(t, c)
				c.V[3] = 0x42
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x204)
			},
		},
		{
			name:    "4XNN SNE skips over a following F000 NNNN pair",
			op:      0x4342,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setF000Pair(t, c)
				c.V[3] = 0x43
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x204)
			},
		},
		{
			name:    "5XY0 SE skips over a following F000 NNNN pair",
			op:      0x5290,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setF000Pair(t, c)
				c.V[2] = 0x07
				c.V[9] = 0x07
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x204)
			},
		},
		{
			name:    "9XY0 SNE skips over a following F000 NNNN pair",
			op:      0x9290,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setF000Pair(t, c)
				c.V[2] = 0x07
				c.V[9] = 0x08
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x204)
			},
		},
		{
			name:    "EX9E SKP skips over a following F000 NNNN pair",
			op:      0xE09E,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setF000Pair(t, c)
				c.V[0] = 5
				c.Keys[5] = true
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x204)
			},
		},
		{
			name:    "EXA1 SKNP skips over a following F000 NNNN pair",
			op:      0xE0A1,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setF000Pair(t, c)
				c.V[0] = 5
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x204)
			},
		},

		// --- 6xxx, 7xxx: register load and immediate add ---

		{
			name: "6XNN LD loads nn into VX",
			op:   0x65AB,
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 5, 0xAB)
			},
		},
		{
			name:  "7XNN ADD adds nn to VX without carry",
			op:    0x7501,
			setup: func(t *testing.T, c *CPU) { c.V[5] = 0x10 },
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 5, 0x11)
				wantReg(t, c, 15, 0) // VF must be untouched
			},
		},
		{
			name:  "7XNN ADD wraps around 8 bits and leaves VF alone",
			op:    0x7501,
			setup: func(t *testing.T, c *CPU) { c.V[5] = 0xFF },
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 5, 0x00)
				wantReg(t, c, 15, 0) // no carry flag on 7XNN
			},
		},

		// --- 8xxx: register math ---

		{
			name: "8XY0 LD copies VY into VX",
			op:   0x8270,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x01
				c.V[7] = 0x99
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x99)
			},
		},
		{
			name: "8XY1 OR sets VX to VX | VY and resets VF when VFReset is on",
			op:   0x8271,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xF0
				c.V[7] = 0x0F
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0xFF)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:   "8XY1 OR leaves VF alone when VFReset is off",
			op:     0x8271,
			quirks: &Quirks{},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xF0
				c.V[7] = 0x0F
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0xFF)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8XY2 AND sets VX to VX & VY and resets VF when VFReset is on",
			op:   0x8272,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xF0
				c.V[7] = 0x0F
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x00)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:   "8XY2 AND leaves VF alone when VFReset is off",
			op:     0x8272,
			quirks: &Quirks{},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xF0
				c.V[7] = 0x0F
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x00)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8XY3 XOR sets VX to VX ^ VY and resets VF when VFReset is on",
			op:   0x8273,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xAA
				c.V[7] = 0xFF
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x55)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:   "8XY3 XOR leaves VF alone when VFReset is off",
			op:     0x8273,
			quirks: &Quirks{},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xAA
				c.V[7] = 0xFF
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x55)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8XY4 ADD sets VF on carry",
			op:   0x8274,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xFF
				c.V[7] = 0x01
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x00)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8XY4 ADD clears VF without carry",
			op:   0x8274,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x0F
				c.V[7] = 0x01
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x10)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "8XY5 SUB sets VF when no borrow",
			op:   0x8275,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x10
				c.V[7] = 0x04
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x0C)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8XY5 SUB clears VF and wraps on borrow",
			op:   0x8275,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x04
				c.V[7] = 0x10
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0xF4)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "8XY6 SHR shifts VY into VX when ShiftInPlace is off",
			op:   0x8276,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xFF // sentinel: must be overwritten by VY's shift
				c.V[7] = 0x0B // 0b1011 -> 0b101, LSB 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x05)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name:   "8XY6 SHR shifts VX in place and sets VF when ShiftInPlace is on",
			op:     0x8276,
			quirks: &Quirks{ShiftInPlace: true},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x03
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x01)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name:   "8XY6 SHR clears VF when the shifted bit is 0",
			op:     0x8276,
			quirks: &Quirks{ShiftInPlace: true},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x04
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x02)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "8XY7 SUBN sets VX to VY - VX and sets VF when no borrow",
			op:   0x8277,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x04
				c.V[7] = 0x10
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x0C)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8XY7 SUBN clears VF and wraps on borrow",
			op:   0x8277,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x10
				c.V[7] = 0x04
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0xF4)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "8XYE SHL shifts VY into VX when ShiftInPlace is off",
			op:   0x827E,
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0xFF // sentinel: must be overwritten by VY's shift
				c.V[7] = 0x81 // 0b1000_0001 -> 0b10, MSB 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x02)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name:   "8XYE SHL shifts VX in place and sets VF when ShiftInPlace is on",
			op:     0x827E,
			quirks: &Quirks{ShiftInPlace: true},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x80
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x00)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name:   "8XYE SHL clears VF when the shifted bit is 0",
			op:     0x827E,
			quirks: &Quirks{ShiftInPlace: true},
			setup: func(t *testing.T, c *CPU) {
				c.V[2] = 0x40
				c.V[15] = 1
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x80)
				wantReg(t, c, 15, 0)
			},
		},
		// --- VF as operand: the write-order cases (result first, flag second) ---

		{
			name: "8F04 ADD with VF as VX keeps the carry flag",
			op:   0x8F04, // X=15: VX and VF are the same cell
			setup: func(t *testing.T, c *CPU) {
				c.V[15] = 0xFF
				c.V[0] = 0x01
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 15, 1) // carry, not the result byte 0x00
			},
		},
		{
			name: "80F4 ADD with VF as VY reads it before writing",
			op:   0x80F4, // Y=15
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0x01
				c.V[15] = 0xFF
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 0, 0x00)
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "8F05 SUB with VF as VX keeps the no-borrow flag",
			op:   0x8F05,
			setup: func(t *testing.T, c *CPU) {
				c.V[15] = 0x10
				c.V[0] = 0x04
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 15, 1) // flag, not the result byte 0x0C
			},
		},
		{
			name: "8F07 SUBN with VF as VX keeps the borrow flag",
			op:   0x8F07,
			setup: func(t *testing.T, c *CPU) {
				c.V[15] = 0x10
				c.V[0] = 0x04
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 15, 0) // flag, not the result byte 0xF4
			},
		},
		{
			name: "80F6 SHR with VF as VY reads it before the flag write",
			op:   0x80F6, // X=0, Y=15, VIP shifts VY
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0xFF // sentinel: must be overwritten by VY's shift
				c.V[15] = 0x10
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 0, 0x08) // V[15]>>1, not flag>>1
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "80FE SHL with VF as VY reads it before the flag write",
			op:   0x80FE, // X=0, Y=15, VIP shifts VY
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0xFF // sentinel
				c.V[15] = 0x10
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 0, 0x20) // V[15]<<1, not flag<<1
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:   "8F06 SHR in place with VF as VX: flag wins over the result",
			op:     0x8F06, // X=15
			quirks: &Quirks{ShiftInPlace: true},
			setup:  func(t *testing.T, c *CPU) { c.V[15] = 0x03 }, // result 0x01, flag 1
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 15, 1) // both nonzero — only order makes this 1
			},
		},
		{
			name:   "8F0E SHL in place with VF as VX: flag wins over the result",
			op:     0x8F0E, // X=15
			quirks: &Quirks{ShiftInPlace: true},
			setup:  func(t *testing.T, c *CPU) { c.V[15] = 0x80 }, // result 0x00, flag 1
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 15, 1)
			},
		},

		{
			name:    "8XY8 is not a valid instruction",
			op:      0x8238,
			wantErr: true,
		},

		// --- Axxx, Bxxx, Cxxx ---

		{
			name: "ANNN LD sets I to nnn",
			op:   0xA456,
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(0x456), c.I)
			},
		},
		{
			name:  "BNNN JP jumps to nnn + V0 when JumpWithVX is off",
			op:    0xB200,
			setup: func(t *testing.T, c *CPU) { c.V[0] = 0x10 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x0210)
			},
		},
		{
			name:   "BNNN JP jumps to xnn + VX when JumpWithVX is on",
			op:     0xB234, // X = 2, XNN = 0x234
			quirks: &Quirks{JumpWithVX: true},
			setup:  func(t *testing.T, c *CPU) { c.V[2] = 0x10 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x0244)
			},
		},
		{
			name: "CXNN RND with mask 0 always yields 0",
			op:   0xC400,
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 4, 0)
			},
		},
		{
			name: "CXNN RND result always fits the mask",
			op:   0xC40F,
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(0), c.V[4]&0xF0, "V4 has bits outside mask 0x0F")
			},
		},

		// --- Dxxx: display ---

		{
			name: "DXYN draws a sprite onto a blank display and clears VF",
			op:   0xD011, // DRW V0, V1, 1
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11110000)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 1)
				wantPixel(t, c, 3, 0, 1)
				wantPixel(t, c, 4, 0, 0)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "DXYN erases on collision and sets VF",
			op:   0xD011, // DRW V0, V1, 1
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000)
				setPixel(t, c, 0, 0, 1)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 0) // XORed off
				wantReg(t, c, 15, 1)
			},
		},
		{
			name: "DXYN wraps start coordinates modulo the display size",
			op:   0xD011, // DRW V0, V1, 1
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 66 // -> x = 2
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 2, 0, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "DXYN clips sprites at the right edge when Clipping is on",
			op:   0xD011, // DRW V0, V1, 1
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 60
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 60, 0, 1)
				wantPixel(t, c, 63, 0, 1)
				wantPixel(t, c, 0, 0, 0) // no wrap onto the next column
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:   "DXYN wraps sprites around the edge when Clipping is off",
			op:     0xD011, // DRW V0, V1, 1
			quirks: &Quirks{},
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 62
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 62, 0, 1)
				wantPixel(t, c, 63, 0, 1)
				wantPixel(t, c, 0, 0, 1) // wrapped to the left edge
				wantPixel(t, c, 1, 0, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name: "DXYN resets VF when there is no collision",
			op:   0xD011, // DRW V0, V1, 1
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0
				c.V[1] = 0
				c.V[15] = 1
				c.I = 0x400
				setMem(t, c, 0x400, 0b00000001)
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXYN clips at the hires right edge when Clipping is on",
			op:      0xD011, // DRW V0, V1, 1
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				c.display.Hires = true
				c.V[0] = 120
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 120, 0, 1)
				wantPixel(t, c, 127, 0, 1)
				wantPixel(t, c, 0, 0, 0) // clipped, not wrapped
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXYN wraps around the hires right edge when Clipping is off",
			op:      0xD011, // DRW V0, V1, 1
			variant: VariantSuperChip,
			quirks:  &Quirks{ShiftInPlace: true, JumpWithVX: true}, // Clipping off
			setup: func(t *testing.T, c *CPU) {
				c.display.Hires = true
				c.V[0] = 124
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 124, 0, 1)
				wantPixel(t, c, 127, 0, 1)
				wantPixel(t, c, 0, 0, 1) // wrapped to the left edge
				wantPixel(t, c, 3, 0, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXYN wraps start coordinates modulo the hires display",
			op:      0xD011, // DRW V0, V1, 1
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				c.display.Hires = true
				c.V[0] = 70 // 70 %% 128 = 70 — but 70 %% 64 = 6, so this catches a lores modulo
				c.V[1] = 40 // 40 %% 64 = 40 — but 40 %% 32 = 8
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 70, 40, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXYN clips at the hires bottom edge when Clipping is on",
			op:      0xD012, // DRW V0, V1, 2
			variant: VariantSuperChip,
			setup: func(t *testing.T, c *CPU) {
				c.display.Hires = true
				c.V[0] = 0
				c.V[1] = 63
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
				setMem(t, c, 0x401, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 63, 1)
				wantPixel(t, c, 0, 0, 0) // second row clipped, not wrapped to the top
				wantReg(t, c, 15, 0)
			},
		},

		// --- DXY0: 16x16 sprites (ExtendedSprites) ---

		{
			name:    "DXY0 draws a 16x16 sprite on XO-CHIP",
			op:      0xD010,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000) // row 0, left byte
				setMem(t, c, 0x401, 0b00000001) // row 0, right byte
				setMem(t, c, 0x41E, 0b10000000) // row 15, left byte
				setMem(t, c, 0x41F, 0b00000001) // row 15, right byte
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 1)
				wantPixel(t, c, 15, 0, 1)
				wantPixel(t, c, 0, 15, 1)
				wantPixel(t, c, 15, 15, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXY0 erases on collision and sets VF",
			op:      0xD010,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000)
				setPixel(t, c, 0, 0, 1)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 0) // XORed off
				wantReg(t, c, 15, 1)
			},
		},
		{
			name:    "DXY0 clips at the right edge when Clipping is on",
			op:      0xD010,
			variant: VariantSuperChip,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 56 // 16-wide sprite: columns 56-71, 64+ clipped
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
				setMem(t, c, 0x401, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 56, 0, 1)
				wantPixel(t, c, 63, 0, 1)
				wantPixel(t, c, 0, 0, 0) // clipped, not wrapped
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXY0 wraps around the hires right edge when Clipping is off",
			op:      0xD010,
			variant: VariantSuperChip,
			quirks:  &Quirks{ShiftInPlace: true, JumpWithVX: true}, // Clipping off
			setup: func(t *testing.T, c *CPU) {
				c.display.Hires = true
				c.V[0] = 124 // columns 124-139: 124-127 drawn, 0-3 wrapped
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b11111111)
				setMem(t, c, 0x401, 0b11111111)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 124, 0, 1)
				wantPixel(t, c, 127, 0, 1)
				wantPixel(t, c, 0, 0, 1)
				wantPixel(t, c, 3, 0, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXY0 draws in lores too (Octo behavior)",
			op:      0xD010,
			variant: VariantSuperChip,
			setup: func(t *testing.T, c *CPU) {
				// Hires stays false — Octo draws 16x16 even in lores,
				// unlike original S-CHIP which restricts it to hires
				c.V[0] = 0
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000)
				setMem(t, c, 0x401, 0b00000001)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 1)
				wantPixel(t, c, 15, 0, 1)
				wantReg(t, c, 15, 0)
			},
		},
		{
			name:    "DXY0 draws nothing on VIP",
			op:      0xD010,
			variant: VariantVipChip8,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0
				c.V[1] = 0
				c.I = 0x400
				setMem(t, c, 0x400, 0b10000000)
				setMem(t, c, 0x401, 0b00000001)
			},
			check: func(t *testing.T, c *CPU) {
				wantPixel(t, c, 0, 0, 0)
				wantPixel(t, c, 15, 0, 0)
				wantReg(t, c, 15, 0)
			},
		},

		// --- Exxx: input skips ---

		{
			name: "EX9E SKP skips when the key is pressed",
			op:   0xE09E,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 5
				c.Keys[5] = true
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x202)
			},
		},
		{
			name:  "EX9E SKP does not skip when the key is not pressed",
			op:    0xE09E,
			setup: func(t *testing.T, c *CPU) { c.V[0] = 5 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},
		{
			name:  "EXA1 SKNP skips when the key is not pressed",
			op:    0xE0A1,
			setup: func(t *testing.T, c *CPU) { c.V[0] = 5 },
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x202)
			},
		},
		{
			name: "EXA1 SKNP does not skip when the key is pressed",
			op:   0xE0A1,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 5
				c.Keys[5] = true
			},
			check: func(t *testing.T, c *CPU) {
				wantPC(t, c, 0x200)
			},
		},

		// --- Fxxx: timers, keys, memory ---

		{
			name:    "F000 NNNN loads a 16-bit address into I on XO-CHIP",
			op:      0xF000,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				// PC points at the second word of the 4-byte instruction
				setMem(t, c, 0x200, 0x12)
				setMem(t, c, 0x201, 0x34)
			},
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(0x1234), c.I)
				wantPC(t, c, 0x202) // stepped past the second word
			},
		},
		{
			name:    "F000 NNNN loads the maximum 16-bit address",
			op:      0xF000,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				setMem(t, c, 0x200, 0xFF)
				setMem(t, c, 0x201, 0xFF)
			},
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(0xFFFF), c.I)
			},
		},
		{
			name:    "F000 NNNN is not valid on VIP",
			op:      0xF000,
			variant: VariantVipChip8,
			wantErr: true,
			check: func(t *testing.T, c *CPU) {
				// the rejected instruction must not touch state
				assert.Equal(t, uint16(0), c.I)
				wantPC(t, c, 0x200)
			},
		},

		{
			name:  "FX07 LD copies the delay timer into VX",
			op:    0xF207,
			setup: func(t *testing.T, c *CPU) { c.DT = 0x33 },
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 2, 0x33)
			},
		},
		{
			name: "FX0A LD waits for a fresh press even when a key is already held",
			op:   0xF30A,
			setup: func(t *testing.T, c *CPU) {
				c.Keys[0xA] = true // held before FX0A — must not count
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 3, 0) // VX untouched by the pre-held key
				require.NotNil(t, c.WaitKey, "should be waiting for a fresh press")
				assert.Equal(t, byte(3), *c.WaitKey, "waitKey should point at register 3")
			},
		},
		{
			name: "FX0A LD records a wait when no key is pressed",
			op:   0xF30A,
			check: func(t *testing.T, c *CPU) {
				require.NotNil(t, c.WaitKey, "waitKey should be set to the target register")
				assert.Equal(t, byte(3), *c.WaitKey, "waitKey should point at register 3")
			},
		},
		{
			name:  "FX15 LD sets the delay timer from VX",
			op:    0xF215,
			setup: func(t *testing.T, c *CPU) { c.V[2] = 0x25 },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(0x25), c.DT)
			},
		},
		{
			name:  "FX18 LD sets the sound timer from VX",
			op:    0xF218,
			setup: func(t *testing.T, c *CPU) { c.V[2] = 0x60 },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(0x60), c.ST)
			},
		},
		{
			name: "FX1E ADD adds VX to I without touching VF",
			op:   0xF11E,
			setup: func(t *testing.T, c *CPU) {
				c.I = 0x300
				c.V[1] = 0x10
				c.V[15] = 0x7F
			},
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(0x310), c.I)
				wantReg(t, c, 15, 0x7F) // spec: no overflow flag
			},
		},
		{
			name:  "FX29 LD F points I at the font sprite for VX",
			op:    0xF029,
			setup: func(t *testing.T, c *CPU) { c.V[0] = 0x0D },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(testFontBase+5*0x0D), c.I, "font base + 5*V0")
			},
		},
		{
			name:    "FX30 LD F points I at the large font sprite on S-CHIP",
			op:      0xF030,
			variant: VariantSuperChip,
			setup:   func(t *testing.T, c *CPU) { c.V[0] = 0x05 },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(largeFontBase+10*0x05), c.I, "large font base + 10*V0")
			},
		},
		{
			name:    "FX30 LD F serves all 16 digits on XO-CHIP",
			op:      0xF030,
			variant: VariantXOChip,
			setup:   func(t *testing.T, c *CPU) { c.V[0] = 0x0F },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(largeFontBase+10*0x0F), c.I, "large font base + 10*VF")
			},
		},
		{
			name:    "FX30 LD F is not valid on VIP",
			op:      0xF030,
			variant: VariantVipChip8,
			wantErr: true,
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, uint16(0), c.I)
				wantPC(t, c, 0x200)
			},
		},

		// --- FN01: plane select (Dualplane, XO-CHIP) ---

		{
			name:    "FN01 PLANE selects a single drawing plane",
			op:      0xF201, // X=2 -> plane 2
			variant: VariantXOChip,
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(2), c.display.Plane)
			},
		},
		{
			name:    "FN01 PLANE selects both planes with mask 3",
			op:      0xF301, // X=3 -> planes 1+2
			variant: VariantXOChip,
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(3), c.display.Plane)
			},
		},
		{
			name:    "FN01 PLANE is not valid on VIP",
			op:      0xF101,
			variant: VariantVipChip8,
			wantErr: true,
		},

		// --- F002/FX3A: audio (XO-CHIP) ---

		{
			name:    "F002 AUDIO loads the 16-byte pattern from I",
			op:      0xF002,
			variant: VariantXOChip,
			setup: func(t *testing.T, c *CPU) {
				c.I = 0x400
				for i := range 16 {
					setMem(t, c, 0x400+uint16(i), byte(i+1))
				}
			},
			check: func(t *testing.T, c *CPU) {
				for i := range 16 {
					assert.Equal(t, byte(i+1), c.Pattern[i], "pattern[%d]", i)
				}
			},
		},
		{
			name:    "F002 AUDIO is not valid on VIP",
			op:      0xF002,
			variant: VariantVipChip8,
			wantErr: true,
		},
		{
			name:    "FX3A PITCH sets the pitch register from VX",
			op:      0xF33A, // X=3
			variant: VariantXOChip,
			setup:   func(t *testing.T, c *CPU) { c.V[3] = 100 },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(100), c.Pitch)
			},
		},
		{
			name:    "FX3A PITCH is not valid on VIP",
			op:      0xF33A,
			variant: VariantVipChip8,
			wantErr: true,
		},

		// --- FX75/FX85: persistent flag registers (S-CHIP+) ---

		{
			name:    "FX75 STOR FLAGS saves V0-VX to the flag store",
			op:      0xF275, // X=2
			variant: VariantSuperChip,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0x11
				c.V[1] = 0x22
				c.V[2] = 0x33
			},
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(0x11), c.Flags[0])
				assert.Equal(t, byte(0x22), c.Flags[1])
				assert.Equal(t, byte(0x33), c.Flags[2])
			},
		},
		{
			name:    "FX85 LOAD FLAGS restores V0-VX from the flag store",
			op:      0xF285,
			variant: VariantSuperChip,
			setup: func(t *testing.T, c *CPU) {
				c.Flags[0] = 0x11
				c.Flags[1] = 0x22
				c.Flags[2] = 0x33
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 0, 0x11)
				wantReg(t, c, 1, 0x22)
				wantReg(t, c, 2, 0x33)
			},
		},
		{
			name:    "FX75 STOR FLAGS saves all 16 registers on XO-CHIP",
			op:      0xFF75, // X=15
			variant: VariantXOChip,
			setup:   func(t *testing.T, c *CPU) { c.V[15] = 0x99 },
			check: func(t *testing.T, c *CPU) {
				assert.Equal(t, byte(0x99), c.Flags[15])
			},
		},
		{
			name:    "FX75 STOR FLAGS is not valid on VIP",
			op:      0xF275,
			variant: VariantVipChip8,
			wantErr: true,
		},
		{
			name:    "FX85 LOAD FLAGS is not valid on VIP",
			op:      0xF285,
			variant: VariantVipChip8,
			wantErr: true,
		},
		{
			name: "FX33 LD B stores the BCD digits of VX at I",
			op:   0xF033,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0x7B // 123
				c.I = 0x500
			},
			check: func(t *testing.T, c *CPU) {
				for i, want := range []byte{1, 2, 3} {
					got, err := c.memory.Get(0x500 + uint16(i))
					require.NoError(t, err, "mem[%#04x]", 0x500+uint16(i))
					assert.Equal(t, want, got, "mem[%#04x]", 0x500+uint16(i))
				}
			},
		},
		{
			name: "FX33 LD B handles the maximum value 255",
			op:   0xF033,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0xFF
				c.I = 0x500
			},
			check: func(t *testing.T, c *CPU) {
				for i, want := range []byte{2, 5, 5} {
					got, err := c.memory.Get(0x500 + uint16(i))
					require.NoError(t, err, "mem[%#04x]", 0x500+uint16(i))
					assert.Equal(t, want, got, "mem[%#04x]", 0x500+uint16(i))
				}
			},
		},
		{
			name: "FX55 LD stores V0-VX at I and increments I when MemoryIncrement is on",
			op:   0xF255,
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0x11
				c.V[1] = 0x22
				c.V[2] = 0x33
				c.I = 0x400
			},
			check: func(t *testing.T, c *CPU) {
				for i, want := range []byte{0x11, 0x22, 0x33} {
					got, err := c.memory.Get(0x400 + uint16(i))
					require.NoError(t, err, "mem[%#04x]", 0x400+uint16(i))
					assert.Equal(t, want, got, "mem[%#04x]", 0x400+uint16(i))
				}
				assert.Equal(t, uint16(0x403), c.I, "I increments by X+1")
			},
		},
		{
			name:   "FX55 LD leaves I unchanged when MemoryIncrement is off",
			op:     0xF255,
			quirks: &Quirks{},
			setup: func(t *testing.T, c *CPU) {
				c.V[0] = 0x11
				c.V[1] = 0x22
				c.V[2] = 0x33
				c.I = 0x400
			},
			check: func(t *testing.T, c *CPU) {
				for i, want := range []byte{0x11, 0x22, 0x33} {
					got, err := c.memory.Get(0x400 + uint16(i))
					require.NoError(t, err, "mem[%#04x]", 0x400+uint16(i))
					assert.Equal(t, want, got, "mem[%#04x]", 0x400+uint16(i))
				}
				assert.Equal(t, uint16(0x400), c.I, "I must not move")
			},
		},
		{
			name: "FX65 LD loads V0-VX from I and increments I when MemoryIncrement is on",
			op:   0xF265,
			setup: func(t *testing.T, c *CPU) {
				c.I = 0x400
				setMem(t, c, 0x400, 0x11)
				setMem(t, c, 0x401, 0x22)
				setMem(t, c, 0x402, 0x33)
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 0, 0x11)
				wantReg(t, c, 1, 0x22)
				wantReg(t, c, 2, 0x33)
				assert.Equal(t, uint16(0x403), c.I, "I increments by X+1")
			},
		},
		{
			name:   "FX65 LD leaves I unchanged when MemoryIncrement is off",
			op:     0xF265,
			quirks: &Quirks{},
			setup: func(t *testing.T, c *CPU) {
				c.I = 0x400
				setMem(t, c, 0x400, 0x11)
				setMem(t, c, 0x401, 0x22)
				setMem(t, c, 0x402, 0x33)
			},
			check: func(t *testing.T, c *CPU) {
				wantReg(t, c, 0, 0x11)
				wantReg(t, c, 1, 0x22)
				wantReg(t, c, 2, 0x33)
				assert.Equal(t, uint16(0x400), c.I, "I must not move")
			},
		},

		// --- unknown ---

		{
			name:    "unknown opcodes return an error",
			op:      0xFFFF,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestCPU(t, tt.quirks, tt.variant)
			if tt.setup != nil {
				tt.setup(t, c)
			}

			err := c.Execute(tt.op)
			if tt.wantErr {
				assert.Error(t, err, "Execute(%#04x) should fail", tt.op)
			} else {
				require.NoError(t, err, "Execute(%#04x)", tt.op)
			}

			if tt.check != nil {
				tt.check(t, c)
			}
		})
	}
}
