package bangboo

import (
	"fmt"
	"math/bits"
	"strings"

	"github.com/bwmarrin/discordgo"
)

const (
	SendMessages = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages
	SendEmbeds   = SendMessages | discordgo.PermissionEmbedLinks
	SendFiles    = SendEmbeds | discordgo.PermissionAttachFiles
)

var permissionNames = map[int64]string{
	discordgo.PermissionViewChannel:  "ver o canal",
	discordgo.PermissionSendMessages: "enviar mensagens",
	discordgo.PermissionEmbedLinks:   "inserir links",
	discordgo.PermissionAttachFiles:  "anexar arquivos",
}

func missingPermissions(have, want int64) int64 {
	if have&discordgo.PermissionAdministrator != 0 {
		return 0
	}

	return want &^ have
}

func describePermissions(permissions int64) string {
	names := []string{}

	for permissions != 0 {
		bit := int64(1) << bits.TrailingZeros64(uint64(permissions))
		permissions &^= bit

		name, ok := permissionNames[bit]
		if !ok {
			name = fmt.Sprintf("0x%x", bit)
		}

		names = append(names, name)
	}

	if len(names) == 1 {
		return names[0]
	}

	return strings.Join(names[:len(names)-1], ", ") + " e " + names[len(names)-1]
}
