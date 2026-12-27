package emoji

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
)

type Emoji struct {
	Name     string
	ID       string
	Animated bool
}

var (
	Perm   = Emoji{Name: "perm", ID: "1586001753902416024"}
	Info   = Emoji{Name: "info", ID: "1586001854419177482"}
	Flag   = Emoji{Name: "flag", ID: "1586001880277065869"}
	Cross  = Emoji{Name: "cross", ID: "1586001688639180860"}
	Check  = Emoji{Name: "check", ID: "1586001650173218920"}
	Alert  = Emoji{Name: "alert", ID: "1586001828955426896"}
	Swords = Emoji{Name: "swords", ID: "1586029347381186761"}
	Sword  = Emoji{Name: "sword", ID: "1586030123365179532"}
	Crown  = Emoji{Name: "crown", ID: "1586143829617021129"}
	Elim   = Emoji{Name: "elim", ID: "1586143856968204329"}
	Podium = Emoji{Name: "podium", ID: "1586796441509044344"}
	Trophy = Emoji{Name: "trophy", ID: "1586827929357123586"}
	Win    = Emoji{Name: "win", ID: "1586828375761223801"}
)

func (e Emoji) String() string {
	if e.Animated {
		return fmt.Sprintf("<a:%s:%s>", e.Name, e.ID)
	}

	return fmt.Sprintf("<:%s:%s>", e.Name, e.ID)
}

func (e Emoji) Component() *discordgo.ComponentEmoji {
	return &discordgo.ComponentEmoji{Name: e.Name, ID: e.ID, Animated: e.Animated}
}
