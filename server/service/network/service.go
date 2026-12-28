package network

type Service struct {
	setup *setupAccess
}

func NewService() *Service {
	return &Service{setup: newSetupAccess()}
}
