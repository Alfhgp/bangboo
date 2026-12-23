package race

import (
	"math/rand/v2"
	"slices"
	"strings"
)

const animalsPerRace = MaxRunners

var animals = strings.Fields(`
	🐶 🐱 🐭 🐹 🐰 🦊 🐻 🐼 🐻‍❄️ 🙈 🐵 🐸 🐷 🐮 🦁 🐯 🐨 🐒 🙉 🐔 🐧 🐦 🐤 🐴 🐗
	🐺 🦇 🦉 🦅 🐦‍⬛ 🦆 🪿 🦄 🫎 🐝 🪱 🐛 🦋 🐌 🐞 🐜 🐢 🦂 🕷️ 🦗 🪳 🪲 🪰 🐍 🦎
	🦖 🦕 🐙 🦑 🪼 🦐 🦞 🦭 🦈 🐋 🐬 🐟 🐠 🦀 🐊 🐅 🐆 🦓 🦍 🦧 🦣 🐘 🦛 🐄 🐂
	🐃 🦬 🦘 🦒 🐫 🦏 🫏 🐖 🐎 🐑 🦙 🐐 🦌 🐕 🦃 🐓 🐩 🦤 🦚 🦜 🦩 🐿️ 🐀 🐁 🦥 🦔
`)

func pickAnimals() []string {
	picked := slices.Clone(animals)
	rand.Shuffle(len(picked), func(i, j int) {
		picked[i], picked[j] = picked[j], picked[i]
	})

	return picked[:animalsPerRace]
}
