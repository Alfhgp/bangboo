package discord

import (
	"errors"

	"github.com/bwmarrin/discordgo"
)

func IsUnknownMessage(err error) bool {
	return hasErrorCode(err, discordgo.ErrCodeUnknownMessage)
}

func hasErrorCode(err error, code int) bool {
	restErr, ok := errors.AsType[*discordgo.RESTError](err)

	return ok && restErr.Message != nil && restErr.Message.Code == code
}
