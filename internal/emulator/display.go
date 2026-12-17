package emulator

import "fmt"

const displayWidth = 128
const displayHeight = 64

type Display struct {
	Pixels [displayHeight][displayWidth]byte
	Hires  bool
	Plane  byte
	cfg    *Config
}

func NewDisplay(cfg *Config) *Display {
	return &Display{
		Pixels: [displayHeight][displayWidth]byte{},
		Hires:  false,
		Plane:  1,
		cfg:    cfg,
	}
}

func (d *Display) width() int {
	if d.Hires {
		return displayWidth
	}

	return displayWidth / 2
}

func (d *Display) height() int {
	if d.Hires {
		return displayHeight
	}

	return displayHeight / 2
}

func (d *Display) checkBounds(x, y int) error {
	if x < 0 || x >= d.width() || y < 0 || y >= d.height() {
		return fmt.Errorf("display: %w", &PixelOutOfBoundsError{X: x, Y: y})
	}

	return nil
}

func (d *Display) Clear() {
	d.Pixels = [64][128]byte{}
}

func (d *Display) Set(x, y int, v byte) error {
	if err := d.checkBounds(x, y); err != nil {
		return err
	}

	if !d.Hires {
		d.Pixels[y*2][x*2] = v
		d.Pixels[y*2][x*2+1] = v
		d.Pixels[y*2+1][x*2] = v
		d.Pixels[y*2+1][x*2+1] = v
	} else {
		d.Pixels[y][x] = v
	}

	return nil
}

func (d *Display) Get(x, y int) (byte, error) {
	if err := d.checkBounds(x, y); err != nil {
		return 0, err
	}

	if !d.Hires {
		return d.Pixels[y*2][x*2], nil
	}

	return d.Pixels[y][x], nil
}

func (d *Display) DrawSprite(x, y int, data []byte, width int) bool {
	collided := false
	w, h := d.width(), d.height()
	x %= w
	y %= h

	bytesPerRow := width / 8
	rows := len(data) / bytesPerRow

	for row := range rows {
		py := y + row
		if py >= h {
			if d.cfg.Quirks.Clipping {
				break
			}

			py %= h
		}

		for col := range width {
			sb := data[row*bytesPerRow+col/8]
			if sb&(0x80>>(col%8)) == 0 {
				continue
			}

			px := x + col
			if px >= w {
				if d.cfg.Quirks.Clipping {
					break
				}

				px %= w
			}

			cur, _ := d.Get(px, py)
			if cur == 1 {
				d.Set(px, py, 0)
				collided = true
			} else {
				d.Set(px, py, 1)
			}
		}
	}

	return collided
}

func (d *Display) ScrollDown(n int) {
	rows := n
	if !d.Hires {
		rows = n * 2
	}

	for y := displayHeight - 1; y >= rows; y-- {
		copy(d.Pixels[y][:], d.Pixels[y-rows][:])
	}
	for y := range rows {
		clear(d.Pixels[y][:])
	}
}

func (d *Display) ScrollUp(n int) {
	rows := n
	if !d.Hires {
		rows = n * 2
	}

	for y := range displayHeight - rows {
		copy(d.Pixels[y][:], d.Pixels[y+rows][:])
	}

	for y := displayHeight - rows; y < displayHeight; y++ {
		clear(d.Pixels[y][:])
	}
}

func (d *Display) ScrollRight(n int) {
	cols := n
	if !d.Hires {
		cols = n * 2
	}

	for y := range displayHeight {
		row := d.Pixels[y][:]
		copy(row[cols:], row[:displayWidth-cols])
		clear(row[:cols])
	}
}

func (d *Display) ScrollLeft(n int) {
	cols := n
	if !d.Hires {
		cols = n * 2
	}

	for y := range displayHeight {
		row := d.Pixels[y][:]
		copy(row, row[cols:])
		clear(row[displayWidth-cols:])
	}
}
