package main

import (
	"bytes"
	"fmt"
	"image/color"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/jamrig/chippy/internal/emulator"
)

type ROM string

const (
	ROMChip8Logo = "./roms/1-chip8-logo.ch8"
	ROMIBMLogo   = "./roms/2-ibm-logo.ch8"
	ROMCorax     = "./roms/3-corax+.ch8"
	ROMFlags     = "./roms/4-flags.ch8"
	ROMQuirks    = "./roms/5-quirks.ch8"
	ROMKeypad    = "./roms/6-keypad.ch8"
	ROMBeep      = "./roms/7-beep.ch8"
	ROMScrolling = "./roms/8-scrolling.ch8"
)

const (
	sampleRate = 44100
	beepFreq   = 440
)

var activeROM = ROMBeep

var keyMap = map[ebiten.Key]byte{
	ebiten.KeyDigit1: 0x1, ebiten.KeyDigit2: 0x2, ebiten.KeyDigit3: 0x3, ebiten.KeyDigit4: 0xC,
	ebiten.KeyQ: 0x4, ebiten.KeyW: 0x5, ebiten.KeyE: 0x6, ebiten.KeyR: 0xD,
	ebiten.KeyA: 0x7, ebiten.KeyS: 0x8, ebiten.KeyD: 0x9, ebiten.KeyF: 0xE,
	ebiten.KeyZ: 0xA, ebiten.KeyX: 0x0, ebiten.KeyC: 0xB, ebiten.KeyV: 0xF,
}

type Game struct {
	emu      *emulator.Emulator
	buzzer   *Buzzer
	prevKeys [16]bool
}

func (g *Game) handleInput() {
	for key, chip8Key := range keyMap {
		down := ebiten.IsKeyPressed(key)
		if down != g.prevKeys[chip8Key] {
			g.emu.SetKey(chip8Key, down)
			g.prevKeys[chip8Key] = down
		}
	}
}

func beepPCM() []byte {
	half := sampleRate / (2 * beepFreq)
	buf := make([]byte, 0, sampleRate*2)

	for i := 0; i < sampleRate; i++ {
		v := int16(-8192)

		if (i/half)%2 == 0 {
			v = 8191
		}

		buf = append(buf, byte(v), byte(v>>8))
	}
	return buf
}

func (g *Game) Update() error {
	g.handleInput()
	g.emu.RunCycles(10)
	g.emu.TickTimers()
	g.buzzer.Update(g.emu.ST())
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	on := color.RGBA{R: 0xFF, G: 0xCC, B: 0x00, A: 0xFF}
	off := color.RGBA{R: 0x11, G: 0x0B, B: 0x00, A: 0xFF}

	for y := range 64 {
		for x := range 128 {
			if g.emu.Display()[y][x] != 0 {
				screen.Set(x, y, on)
			} else {
				screen.Set(x, y, off)
			}
		}
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return 128, 64
}

func main() {
	emu := emulator.NewEmulator(emulator.VariantVipChip8)
	buzzer := newBuzzer()

	rom, err := os.ReadFile(activeROM)
	if err != nil {
		panic(fmt.Errorf("reading ROM: %w", err))
	}

	emu.LoadROM(rom)

	ebiten.SetWindowSize(1280, 640)
	ebiten.SetWindowTitle("chippy")

	if err := ebiten.RunGame(&Game{emu: emu, buzzer: buzzer}); err != nil {
		log.Fatal(err)
	}
}

type Buzzer struct {
	player *audio.Player
}

func newBuzzer() *Buzzer {
	ctx := audio.NewContext(sampleRate)
	src := audio.NewInfiniteLoop(bytes.NewReader(beepPCM()), int64(sampleRate*2))
	player, _ := ctx.NewPlayer(src)
	player.SetVolume(0.2)
	return &Buzzer{player: player}
}

func (b *Buzzer) Update(st byte) {
	if st > 0 {
		if !b.player.IsPlaying() {
			b.player.Play()
		}
	} else {
		b.player.Pause()
	}
}
