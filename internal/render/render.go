package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	textColor      = color.NRGBA{R: 0xFF, G: 0x6B, B: 0x00, A: 0xFF}
	mutedTextColor = color.NRGBA{R: 0xFF, G: 0x6B, B: 0x00, A: 0xCC}
)

func newCanvas(background []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(background))
	if err != nil {
		return nil, fmt.Errorf("decode background: %w", err)
	}

	canvas := image.NewRGBA(img.Bounds())
	draw.Draw(
		canvas,
		canvas.Bounds(),
		img,
		image.Point{},
		draw.Src,
	)

	return canvas, nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}

	return buf.Bytes(), nil
}

func newFace(data []byte, size float64) (font.Face, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}

	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("create font face: %w", err)
	}

	return face, nil
}

func drawAvatar(dst draw.Image, avatar image.Image, center image.Point, radius int) {
	mask := circle{center: center, radius: radius}
	bounds := mask.Bounds()

	scaled := image.NewRGBA(bounds)
	draw.CatmullRom.Scale(
		scaled,
		bounds,
		avatar,
		avatar.Bounds(),
		draw.Src,
		nil,
	)
	draw.DrawMask(
		dst,
		bounds,
		scaled,
		bounds.Min,
		mask,
		bounds.Min,
		draw.Over,
	)
}

type label struct {
	face  font.Face
	color color.Color
	text  string
}

func drawCentered(dst draw.Image, l label, at image.Point) {
	d := font.Drawer{Dst: dst, Src: image.NewUniform(l.color), Face: l.face}
	d.Dot = fixed.P(at.X-d.MeasureString(l.text).Round()/2, at.Y)
	d.DrawString(l.text)
}

func fit(face font.Face, text string, maxWidth int) string {
	if font.MeasureString(face, text).Round() <= maxWidth {
		return text
	}

	runes := []rune(text)
	for len(runes) > 0 && font.MeasureString(face, string(runes)+"…").Round() > maxWidth {
		runes = runes[:len(runes)-1]
	}

	return string(runes) + "…"
}

type circle struct {
	center image.Point
	radius int
}

func (c circle) ColorModel() color.Model {
	return color.AlphaModel
}

func (c circle) Bounds() image.Rectangle {
	return image.Rect(
		c.center.X-c.radius,
		c.center.Y-c.radius,
		c.center.X+c.radius,
		c.center.Y+c.radius,
	)
}

func (c circle) At(x, y int) color.Color {
	dx := float64(x-c.center.X) + 0.5
	dy := float64(y-c.center.Y) + 0.5

	coverage := float64(c.radius) - math.Hypot(dx, dy) + 0.5

	return color.Alpha{A: uint8(255 * max(0, min(1, coverage)))}
}
