package render

import (
	"image"

	"github.com/alfhgp/bangboo/assets"
)

const (
	scale        = 2
	maxNameWidth = 220 * scale
	PodiumSize   = 3
)

type PodiumPlace struct {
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

func Podium(background []byte, places []PodiumPlace) ([]byte, error) {
	canvas, err := newCanvas(background)
	if err != nil {
		return nil, err
	}

	nameFace, err := newFace(assets.InterExtraBold, 30*scale)
	if err != nil {
		return nil, err
	}

	scoreFace, err := newFace(assets.InterBold, 22*scale)
	if err != nil {
		return nil, err
	}

	for i, place := range places[:min(len(places), len(spots))] {
		spot := spots[i]

		drawAvatar(
			canvas,
			place.Avatar,
			spot.center,
			spot.radius,
		)
		drawCentered(
			canvas,
			label{face: nameFace, color: textColor, text: fit(nameFace, place.Name, maxNameWidth)},
			image.Pt(spot.center.X, spot.nameY),
		)
		drawCentered(
			canvas,
			label{face: scoreFace, color: mutedTextColor, text: place.Score},
			image.Pt(spot.center.X, spot.scoreY),
		)
	}

	return encodePNG(canvas)
}
