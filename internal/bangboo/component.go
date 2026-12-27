package bangboo

type Component struct {
	ID  string
	Run func(c *Context) error
}
