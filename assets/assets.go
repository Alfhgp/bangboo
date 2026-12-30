package assets

import _ "embed"

var (
	//go:embed images/podium.png
	Podium []byte

	//go:embed images/battleroyale.png
	BattleRoyale []byte

	//go:embed fonts/Inter-Bold.ttf
	InterBold []byte

	//go:embed fonts/Inter-ExtraBold.ttf
	InterExtraBold []byte
)
