package podium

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

	"github.com/alfhgp/bangboo/assets"
)

const (
	scale        = 2
	maxNameWidth = 220 * scale
)

var (
	nameColor  = color.NRGBA{R: 0xFF, G: 0x6B, B: 0x00, A: 0xFF}
	scoreColor = color.NRGBA{R: 0xFF, G: 0x6B, B: 0x00, A: 0xCC}
)

type Place struct {
	Name   string
	Score  string
	Avatar image.Image
}

type spot struct {
	center image.Point
	radius int
	nameY  int
	scoreY int
}

var spots = []spot{
	{center: image.Pt(380*scale, 150*scale), radius: 64 * scale, nameY: 258 * scale, scoreY: 290 * scale},
	{center: image.Pt(128*scale, 230*scale), radius: 54 * scale, nameY: 328 * scale, scoreY: 360 * scale},
	{center: image.Pt(632*scale, 280*scale), radius: 54 * scale, nameY: 378 * scale, scoreY: 410 * scale},
}

func Render(places []Place) ([]byte, error) {
	background, err := png.Decode(bytes.NewReader(assets.Podium))
	if err != nil {
		return nil, fmt.Errorf("podium: decode background: %w", err)
	}

	nameFace, err := newFace(assets.InterExtraBold, 30*scale)
	if err != nil {
		return nil, err
	}

	scoreFace, err := newFace(assets.InterBold, 22*scale)
	if err != nil {
		return nil, err
	}

	canvas := image.NewRGBA(background.Bounds())
	draw.Draw(canvas, canvas.Bounds(), background, image.Point{}, draw.Src)

	for i, place := range places[:min(len(places), len(spots))] {
		spot := spots[i]

		drawAvatar(canvas, place.Avatar, spot)
		drawCentered(canvas, nameFace, nameColor, fit(nameFace, place.Name), spot.center.X, spot.nameY)
		drawCentered(canvas, scoreFace, scoreColor, place.Score, spot.center.X, spot.scoreY)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return nil, fmt.Errorf("podium: encode: %w", err)
	}

	return buf.Bytes(), nil
}

func newFace(data []byte, size float64) (font.Face, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("podium: parse font: %w", err)
	}

	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("podium: create font face: %w", err)
	}

	return face, nil
}

func drawAvatar(dst draw.Image, avatar image.Image, s spot) {
	mask := circle{center: s.center, radius: s.radius}
	bounds := mask.Bounds()

	scaled := image.NewRGBA(bounds)
	draw.CatmullRom.Scale(scaled, bounds, avatar, avatar.Bounds(), draw.Src, nil)
	draw.DrawMask(dst, bounds, scaled, bounds.Min, mask, bounds.Min, draw.Over)
}

func drawCentered(dst draw.Image, face font.Face, c color.Color, text string, x, y int) {
	d := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face}
	d.Dot = fixed.P(x-d.MeasureString(text).Round()/2, y)
	d.DrawString(text)
}

func fit(face font.Face, text string) string {
	if font.MeasureString(face, text).Round() <= maxNameWidth {
		return text
	}

	runes := []rune(text)
	for len(runes) > 0 && font.MeasureString(face, string(runes)+"…").Round() > maxNameWidth {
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
	return image.Rect(c.center.X-c.radius, c.center.Y-c.radius, c.center.X+c.radius, c.center.Y+c.radius)
}

func (c circle) At(x, y int) color.Color {
	dx := float64(x-c.center.X) + 0.5
	dy := float64(y-c.center.Y) + 0.5

	coverage := float64(c.radius) - math.Hypot(dx, dy) + 0.5

	return color.Alpha{A: uint8(255 * max(0, min(1, coverage)))}
}
