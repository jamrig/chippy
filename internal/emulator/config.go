package emulator

type Variant string

const (
	VariantVipChip8  = "vip-chip-8"
	VariantSuperChip = "super-chip"
	VariantXOChip    = "xo-chip"
)

type Config struct {
	HiResMode        bool // false: 64 x 32, true: 64 x 32 or 128 x 64
	Dualplane        bool
	Scrolling        bool // false: 0, true: 4 directions
	TwoBitColorDepth bool
	CustomWaveforms  bool
	PitchControl     bool // false: 0, true: 0-255
	FlagRegisters    bool // false: 0 registers, 16 registers
	LongIRegister    bool // false: 12bit, true: 14bit
	ExtendedMemory   bool // false: 4KB, true: 64KB
	ExtendedSprites  bool // false: 8×N (N=1-15), true: 8×N or 16×16
}

func GetConfigForVariant(variant Variant) *Config {
	switch variant {
	case VariantVipChip8:
		return &Config{
			HiResMode:        false,
			Dualplane:        false,
			Scrolling:        false,
			TwoBitColorDepth: false,
			CustomWaveforms:  false,
			PitchControl:     false,
			FlagRegisters:    false,
			LongIRegister:    false,
			ExtendedMemory:   false,
			ExtendedSprites:  false,
		}
	case VariantSuperChip:
		return &Config{
			HiResMode:        true,
			Dualplane:        false,
			Scrolling:        true,
			TwoBitColorDepth: false,
			CustomWaveforms:  false,
			PitchControl:     false,
			FlagRegisters:    true,
			LongIRegister:    false,
			ExtendedMemory:   false,
			ExtendedSprites:  true,
		}
	case VariantXOChip:
		return &Config{
			HiResMode:        true,
			Dualplane:        true,
			Scrolling:        true,
			TwoBitColorDepth: true,
			CustomWaveforms:  true,
			PitchControl:     true,
			FlagRegisters:    true,
			LongIRegister:    true,
			ExtendedMemory:   true,
			ExtendedSprites:  true,
		}
	}

	return nil
}
