package discord

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"net/http"

	"github.com/bwmarrin/discordgo"
)

func FetchAvatar(
	ctx context.Context,
	s *discordgo.Session,
	member *discordgo.Member,
	size string,
) (image.Image, error) {
	body, err := s.RequestWithBucketID(
		http.MethodGet,
		member.AvatarURL(size),
		nil,
		discordgo.EndpointCDN,
		discordgo.WithContext(ctx),
	)
	if err != nil {
		return nil, fmt.Errorf("fetch avatar: %w", err)
	}

	avatar, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("decode avatar: %w", err)
	}

	return avatar, nil
}
