package discord

import (
	"errors"

	"github.com/bwmarrin/discordgo"
)

func IsUnknownMessage(err error) bool {
	restErr, ok := errors.AsType[*discordgo.RESTError](err)

	return ok && restErr.Message != nil && restErr.Message.Code == discordgo.ErrCodeUnknownMessage
}
