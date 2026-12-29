package discord

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"net/http"

	"github.com/bwmarrin/discordgo"
)

const avatarSize = "256"

type Profile struct {
	Name   string
	Avatar image.Image
}

func FetchProfile(ctx context.Context, s *discordgo.Session, guildID, userID string) (Profile, error) {
	name, avatarURL, err := identity(ctx, s, guildID, userID)
	if err != nil {
		return Profile{}, err
	}

	avatar, err := fetchAvatar(ctx, s, avatarURL)
	if err != nil {
		return Profile{}, err
	}

	return Profile{Name: name, Avatar: avatar}, nil
}

func identity(ctx context.Context, s *discordgo.Session, guildID, userID string) (string, string, error) {
	member, err := s.GuildMember(guildID, userID, discordgo.WithContext(ctx))
	if err == nil {
		return member.DisplayName(), member.AvatarURL(avatarSize), nil
	}

	if !hasErrorCode(err, discordgo.ErrCodeUnknownMember) {
		return "", "", fmt.Errorf("fetch member: %w", err)
	}

	user, err := s.User(userID, discordgo.WithContext(ctx))
	if err != nil {
		return "", "", fmt.Errorf("fetch user: %w", err)
	}

	return user.DisplayName(), user.AvatarURL(avatarSize), nil
}

func fetchAvatar(ctx context.Context, s *discordgo.Session, url string) (image.Image, error) {
	body, err := s.RequestWithBucketID(
		http.MethodGet,
		url,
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
