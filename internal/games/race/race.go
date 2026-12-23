package race

const (
	MinRunners  = 2
	MaxRunners  = 20
	MaxDistance = 10
)

type Race struct {
	HostID     string
	MaxRunners int
	Goal       int
	Animals    []string
}

func New(hostID string, maxRunners, goal int) *Race {
	return &Race{
		HostID:     hostID,
		MaxRunners: maxRunners,
		Goal:       goal,
		Animals:    pickAnimals(),
	}
}
