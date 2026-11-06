// Package app wires the API's services and routes together.
package app

import (
	"context"
	"fmt"
	"log"
	"os"

	"campusflow/services/api/internal/academic"
	"campusflow/services/api/internal/analytics"
	"campusflow/services/api/internal/audit"
	"campusflow/services/api/internal/auth"
	"campusflow/services/api/internal/config"
	"campusflow/services/api/internal/database"
	"campusflow/services/api/internal/exams"
	"campusflow/services/api/internal/facilities"
	"campusflow/services/api/internal/faculty"
	httpapi "campusflow/services/api/internal/http"
	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/inventory"
	"campusflow/services/api/internal/maintenance"
	"campusflow/services/api/internal/notifications"
	"campusflow/services/api/internal/schedules"
	"campusflow/services/api/internal/users"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserAdminRoles may use the user management endpoints. The users service
// applies finer rules on top, such as who may manage whom.
var UserAdminRoles = []string{"super_admin", "department_admin", "hod"}

// ReportRoles may read the usage reports.
var ReportRoles = []string{"super_admin", "department_admin", "hod", "facility_manager"}

// New builds the HTTP handler and returns a function that releases its
// resources. With cfg.DatabaseURL set it connects to PostgreSQL and applies
// pending migrations first; otherwise data is kept in memory.
func New(ctx context.Context, cfg config.Config) (*gin.Engine, func(), error) {
	userRepository := users.Repository(users.NewMemoryRepository())
	facilityStore := facilities.Store(facilities.NewMemoryStore())
	closeFn := func() {}
	var pool *pgxpool.Pool
	var scheduleService *schedules.Service
	var notifier *notifications.Notifier

	if cfg.DatabaseURL != "" {
		var err error
		pool, err = database.Connect(ctx, cfg.DatabaseURL)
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
		notifier = notifications.NewNotifier(pool)
		scheduleService = schedules.NewService(pool)
		scheduleService.Notify = notifier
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
	if pool != nil {
		authService.Sessions = auth.NewPostgresSessions(pool)
	}

	facilityService := facilities.NewServiceWithStore(facilityStore)

	router := httpapi.NewRouter(httpapi.RouterConfig{
		Register: func(api *gin.RouterGroup) {
			if pool != nil {
				// Before any route, so that every change is logged.
				api.Use(audit.NewHandler(pool).Record())
			}
			authenticated := api.Group("", httpapi.Authenticate(authService))
			admin := httpapi.RequireRole(httpx.Admins...)
			scheduler := httpapi.RequireRole(httpx.Schedulers...)
			manager := httpapi.RequireRole(httpx.Managers...)

			auth.NewHandler(authService).Routes(api, authenticated)
			userHandler := users.NewHandler(userService)
			userHandler.SelfRoutes(authenticated)
			userHandler.Routes(authenticated.Group("", httpapi.RequireRole(UserAdminRoles...)))
			facilityHandler := facilities.NewHandler(facilityService)
			if notifier != nil {
				facilityHandler.OnCancel = func(ctx context.Context, booking facilities.Reservation) {
					notifier.Send(ctx, "reservation", "Your booking was cancelled",
						booking.Purpose+" on "+booking.StartsAt.UTC().Format("2 Jan 2006 15:04 UTC"), booking.ReservedBy)
				}
			}
			facilityHandler.Routes(authenticated, httpapi.RequireRole(facilities.ManagerRoles...))

			schedulers := authenticated.Group("", httpapi.RequireRole(schedules.SchedulerRoles...))
			if pool == nil {
				schedules.UnavailableRoutes(schedulers)
				return
			}
			handler := schedules.NewHandler(scheduleService)
			handler.Routes(schedulers)
			handler.ReviewRoutes(authenticated.Group("", httpapi.RequireRole(schedules.ReviewerRoles...)))
			handler.PublicRoutes(authenticated)

			academic.NewHandler(pool).Routes(authenticated, admin, scheduler)
			faculty.NewHandler(pool).Routes(authenticated, scheduler)
			exams.NewHandler(pool, notifier).Routes(authenticated, scheduler, admin)
			inventory.NewHandler(pool, notifier).Routes(authenticated, manager)
			maintenance.NewHandler(pool, notifier).Routes(authenticated)
			notifications.NewHandler(pool).Routes(authenticated, admin)
			audit.NewHandler(pool).Routes(authenticated.Group("", httpapi.RequireRole("super_admin")))
			analytics.NewHandler(pool).Routes(authenticated.Group("", httpapi.RequireRole(ReportRoles...)))
		},
	})
	return router, closeFn, nil
}
