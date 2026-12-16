package emulator

type Variant string

const (
	VariantVipChip8  = "vip-chip-8"
	VariantSuperChip = "super-chip"
	VariantXOChip    = "xo-chip"
)

type Quirks struct {
	VFReset         bool // 8XY1-3 zero VF
	ShiftInPlace    bool // 8XY6/8XYE shift VX, ignoring VY
	MemoryIncrement bool // FX55/FX65 advance I by X+1
	Clipping        bool // DXYN clips instead of wrapping
	JumpWithVX      bool // BNNN uses V0 (false = CHIP-48 misreading)
	DisplayWait     bool // drawing waits for vblank (max 60 sprites/sec)
}

type Config struct {
	StackDepth       uint
	HiResCapable     bool // false: disabled, true: enabled using 00FE/00FF opcodes
	Dualplane        bool
	Scrolling        bool // false: 0, true: 4 directions
	TwoBitColorDepth bool
	CustomWaveforms  bool
	PitchControl     bool // false: 0, true: 0-255
	FlagRegisters    bool // // false: no FX75/FX85, true: persistent flag registers
	LongIRegister    bool // false: 12bit, true: 16bit
	ExtendedMemory   bool // false: 4KB, true: 64KB
	ExtendedSprites  bool // false: 8×N (N=1-15), true: 8×N or 16×16
	Quirks           Quirks
}

func GetConfigForVariant(variant Variant) *Config {
	switch variant {
	case VariantVipChip8:
		return &Config{
			StackDepth:       12,
			HiResCapable:     false,
			Dualplane:        false,
			Scrolling:        false,
			TwoBitColorDepth: false,
			CustomWaveforms:  false,
			PitchControl:     false,
			FlagRegisters:    false,
			LongIRegister:    false,
			ExtendedMemory:   false,
			ExtendedSprites:  false,
			Quirks: Quirks{
				VFReset:         true,
				MemoryIncrement: true,
				DisplayWait:     true,
				Clipping:        true,
			},
		}
	case VariantSuperChip:
		return &Config{
			StackDepth:       16,
			HiResCapable:     true,
			Dualplane:        false,
			Scrolling:        true,
			TwoBitColorDepth: false,
			CustomWaveforms:  false,
			PitchControl:     false,
			FlagRegisters:    true,
			LongIRegister:    false,
			ExtendedMemory:   false,
			ExtendedSprites:  true,
			Quirks: Quirks{
				ShiftInPlace: true,
				JumpWithVX:   true,
			},
		}
	case VariantXOChip:
		return &Config{
			StackDepth:       16,
			HiResCapable:     true,
			Dualplane:        true,
			Scrolling:        true,
			TwoBitColorDepth: true,
			CustomWaveforms:  true,
			PitchControl:     true,
			FlagRegisters:    true,
			LongIRegister:    true,
			ExtendedMemory:   true,
			ExtendedSprites:  true,
			Quirks: Quirks{
				ShiftInPlace: true,
				JumpWithVX:   true,
				Clipping:     true,
			},
		}
	}

	return nil
}
