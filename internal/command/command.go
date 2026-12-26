package command

import (
	"database/sql"

	"github.com/bwmarrin/discordgo"
)

type Handler func(s *discordgo.Session, i *discordgo.InteractionCreate) error

type Listener func(s *discordgo.Session, m *discordgo.MessageCreate)

type Command struct {
	Name           string
	Description    string
	Options        []*discordgo.ApplicationCommandOption
	BotPermissions int64
	Run            Handler
}

type Component struct {
	ID  string
	Run Handler
}

func Register(router *Router, db *sql.DB) {
	registerPing(router)
	registerRace(router, db)
	registerBattleRoyale(router, db)
}
