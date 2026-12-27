package bangboo

type Plugin struct {
	Name       string
	Commands   []*Command
	Components []*Component
	Events     []any
}
