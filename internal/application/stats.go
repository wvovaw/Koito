package application

import "github.com/gabehf/koito/internal/application/ports"

type StatsDeps struct {
	Repository ports.StatsRepository
	Cache      ports.Cache
	Clock      ports.Clock
}

type StatsService struct {
	Repository ports.StatsRepository
	Cache      ports.Cache
	Clock      ports.Clock
}

func NewStatsService(deps StatsDeps) *StatsService {
	return &StatsService{
		Repository: deps.Repository,
		Cache:      deps.Cache,
		Clock:      deps.Clock,
	}
}
