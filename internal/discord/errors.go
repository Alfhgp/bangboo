package discord

import (
	"errors"

	"github.com/bwmarrin/discordgo"
)

func IsUnknownMessage(err error) bool {
	var restErr *discordgo.RESTError
	return errors.As(err, &restErr) && restErr.Message != nil && restErr.Message.Code == discordgo.ErrCodeUnknownMessage
}
