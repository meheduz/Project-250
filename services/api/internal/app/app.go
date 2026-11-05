// Package app wires the API's services and routes together.
package app

import (
	"context"
	"fmt"
	"log"
	"os"

	"campusflow/services/api/internal/auth"
	"campusflow/services/api/internal/config"
	"campusflow/services/api/internal/database"
	"campusflow/services/api/internal/facilities"
	httpapi "campusflow/services/api/internal/http"
	"campusflow/services/api/internal/schedules"
	"campusflow/services/api/internal/users"
	"github.com/gin-gonic/gin"
)

// UserAdminRoles may use the user management endpoints. The users service
// applies finer rules on top, such as who may manage whom.
var UserAdminRoles = []string{"super_admin", "department_admin", "hod"}

// New builds the HTTP handler and returns a function that releases its
// resources. With cfg.DatabaseURL set it connects to PostgreSQL and applies
// pending migrations first; otherwise data is kept in memory.
func New(ctx context.Context, cfg config.Config) (*gin.Engine, func(), error) {
	userRepository := users.Repository(users.NewMemoryRepository())
	facilityStore := facilities.Store(facilities.NewMemoryStore())
	closeFn := func() {}
	var scheduleService *schedules.Service

	if cfg.DatabaseURL != "" {
		pool, err := database.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, err
		}
		closeFn = pool.Close
		items, err := database.LoadMigrations(os.DirFS(cfg.MigrationsDir))
		if err != nil {
			closeFn()
			return nil, nil, fmt.Errorf("load migrations from %s: %w", cfg.MigrationsDir, err)
		}
		applied, err := database.Migrate(ctx, pool, items)
		if err != nil {
			closeFn()
			return nil, nil, fmt.Errorf("migrate database: %w", err)
		}
		if len(applied) > 0 {
			log.Printf("applied migrations %v", applied)
		}
		userRepository = users.NewPostgresRepository(pool)
		facilityStore = facilities.NewPostgresStore(pool)
		scheduleService = schedules.NewService(pool)
	} else {
		log.Print("CAMPUSFLOW_DATABASE_URL is not set: keeping data in memory, it will be lost on restart")
	}

	userService := users.NewService(userRepository)
	if cfg.Bootstrap.Email != "" {
		if _, err := userService.EnsureSuperAdmin(ctx, cfg.Bootstrap.Email, cfg.Bootstrap.Name, cfg.Bootstrap.Password); err != nil {
			closeFn()
			return nil, nil, fmt.Errorf("create bootstrap admin: %w", err)
		}
	}

	authService, err := auth.NewService(userService, cfg.JWTSecret)
	if err != nil {
		closeFn()
		return nil, nil, err
	}
	authService.SessionTTL = cfg.SessionTTL

	facilityService := facilities.NewServiceWithStore(facilityStore)

	router := httpapi.NewRouter(httpapi.RouterConfig{
		Register: func(api *gin.RouterGroup) {
			authenticated := api.Group("", httpapi.Authenticate(authService))
			auth.NewHandler(authService).Routes(api, authenticated)
			users.NewHandler(userService).Routes(authenticated.Group("", httpapi.RequireRole(UserAdminRoles...)))
			facilities.NewHandler(facilityService).Routes(authenticated, httpapi.RequireRole(facilities.ManagerRoles...))
			schedulers := authenticated.Group("", httpapi.RequireRole(schedules.SchedulerRoles...))
			if scheduleService != nil {
				schedules.NewHandler(scheduleService).Routes(schedulers)
			} else {
				schedules.UnavailableRoutes(schedulers)
			}
		},
	})
	return router, closeFn, nil
}
