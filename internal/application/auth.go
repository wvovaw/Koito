package application

import "github.com/gabehf/koito/internal/application/ports"

type AuthDeps struct {
	Repository ports.AuthRepository
	Clock      ports.Clock
	TxManager  ports.TxManager
}

type AuthService struct {
	Repository ports.AuthRepository
	Clock      ports.Clock
	TxManager  ports.TxManager
}

func NewAuthService(deps AuthDeps) *AuthService {
	return &AuthService{
		Repository: deps.Repository,
		Clock:      deps.Clock,
		TxManager:  deps.TxManager,
	}
}
