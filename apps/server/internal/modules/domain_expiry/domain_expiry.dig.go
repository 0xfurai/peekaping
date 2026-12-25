package domain_expiry

import (
	"peekaping/internal/config"
	"peekaping/internal/modules/events"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/utils"

	"go.uber.org/dig"
	"go.uber.org/zap"
)

func RegisterDependencies(container *dig.Container) error {
	return utils.Provide(container, NewSQLRepository, provideLookup, provideService)
}

func provideLookup(cfg *config.Config) Lookup {
	return NewRDAP(cfg.RDAPBootstrapURL)
}

func provideService(repository Repository, monitors MonitorSource, registry *executor.ExecutorRegistry, lookup Lookup, eventBus events.EventBus, logger *zap.SugaredLogger) Service {
	return NewService(repository, monitors, registry, lookup, eventBus, logger)
}
