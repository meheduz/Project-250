// Package app wires the API's services and routes together.
package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"campusflow/services/api/internal/academic"
	"campusflow/services/api/internal/analytics"
	"campusflow/services/api/internal/audit"
	"campusflow/services/api/internal/auth"
	"campusflow/services/api/internal/calendar"
	"campusflow/services/api/internal/config"
	"campusflow/services/api/internal/database"
	"campusflow/services/api/internal/exams"
	"campusflow/services/api/internal/facilities"
	"campusflow/services/api/internal/faculty"
	httpapi "campusflow/services/api/internal/http"
	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/imports"
	"campusflow/services/api/internal/inventory"
	"campusflow/services/api/internal/maintenance"
	"campusflow/services/api/internal/notifications"
	"campusflow/services/api/internal/routine"
	"campusflow/services/api/internal/schedules"
	"campusflow/services/api/internal/sso"
	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/api/internal/users"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserAdminRoles may use the user management endpoints. The users service
// applies finer rules on top, such as who may manage whom.
var UserAdminRoles = []string{"super_admin", "department_admin", "hod"}

// ReportRoles may read the usage reports.
var ReportRoles = []string{"super_admin", "department_admin", "hod", "facility_manager"}

// Migrate applies the pending migrations in dir.
func Migrate(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	items, err := database.LoadMigrations(os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("load migrations from %s: %w", dir, err)
	}
	applied, err := database.Migrate(ctx, pool, items)
	if err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	if len(applied) > 0 {
		log.Printf("applied migrations %v", applied)
	}
	return nil
}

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
		if cfg.SkipMigrations {
			if err := database.RequireCurrent(ctx, pool, os.DirFS(cfg.MigrationsDir)); err != nil {
				closeFn()
				return nil, nil, err
			}
		} else if err := Migrate(ctx, pool, cfg.MigrationsDir); err != nil {
			closeFn()
			return nil, nil, err
		}
		userRepository = users.NewPostgresRepository(pool)
		postgresFacilities := facilities.NewPostgresStore(pool)
		postgresFacilities.Location = cfg.Location
		facilityStore = postgresFacilities
		notifier = notifications.NewNotifier(pool)
		scheduleService = schedules.NewService(pool)
		scheduleService.Notify = notifier
		scheduleService.Location = cfg.Location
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

	var ready func(context.Context) error
	if pool != nil {
		ready = pool.Ping
	}
	router := httpapi.NewRouter(httpapi.RouterConfig{
		Ready:          ready,
		TrustedProxies: cfg.TrustedProxies,
		ProxySecret:    cfg.ProxySecret,
		Register: func(api *gin.RouterGroup) {
			if pool != nil {
				// Before any route, so that every change is logged.
				api.Use(audit.NewHandler(pool).Record())
			}
			authenticated := api.Group("", httpapi.Authenticate(authService))
			admin := httpapi.RequireRole(httpx.Admins...)
			scheduler := httpapi.RequireRole(httpx.Schedulers...)
			manager := httpapi.RequireRole(httpx.Managers...)

			// LoginBurst attempts at once per client, then one every 6 seconds.
			burst := cfg.LoginBurst
			if burst <= 0 {
				burst = 10
			}
			loginLimit := httpapi.NewIPLimiter(6*time.Second, burst, nil)
			auth.NewHandler(authService).Routes(api, authenticated, loginLimit.Middleware())
			sso.NewHandler(sso.New(cfg.SSO), userService, authService).Routes(api, loginLimit.Middleware())
			userHandler := users.NewHandler(userService)
			userHandler.SelfRoutes(authenticated)
			userHandler.Routes(authenticated.Group("", httpapi.RequireRole(UserAdminRoles...)))
			facilityHandler := facilities.NewHandler(facilityService)
			if notifier != nil {
				facilityHandler.OnCancel = func(ctx context.Context, booking facilities.Reservation) {
					notifier.Send(ctx, "reservation", "Your booking was cancelled",
						booking.Purpose+" on "+booking.StartsAt.UTC().Format("2 Jan 2006 15:04 UTC"), booking.ReservedBy)
				}
				facilityHandler.OnDecision = func(ctx context.Context, booking facilities.Reservation, approved bool, reason string) {
					when := booking.StartsAt.UTC().Format("2 Jan 2006 15:04 UTC")
					if approved {
						notifier.Send(ctx, "reservation", "Your booking was approved", booking.Purpose+" on "+when, booking.ReservedBy)
						return
					}
					message := booking.Purpose + " on " + when
					if reason != "" {
						message += ". Reason: " + reason
					}
					notifier.Send(ctx, "reservation", "Your booking request was declined", message, booking.ReservedBy)
				}
			}
			facilityHandler.Routes(authenticated, httpapi.RequireRole(facilities.ManagerRoles...))

			schedulers := authenticated.Group("", httpapi.RequireRole(schedules.SchedulerRoles...))
			if pool == nil {
				schedules.UnavailableRoutes(schedulers)
				schedules.UnavailableReviewRoutes(authenticated.Group("", httpapi.RequireRole(schedules.ApproverRoles...)), authenticated.Group("", httpapi.RequireRole(schedules.ReviewerRoles...)))
				schedules.UnavailablePublicRoutes(authenticated)
				return
			}
			handler := schedules.NewHandler(scheduleService)
			handler.Routes(schedulers)
			handler.ReviewRoutes(authenticated.Group("", httpapi.RequireRole(schedules.ApproverRoles...)), authenticated.Group("", httpapi.RequireRole(schedules.ReviewerRoles...)))
			handler.PublicRoutes(authenticated)

			academic.NewHandler(pool).Routes(authenticated, admin, scheduler)
			routine.NewHandler(routine.NewService(dbgen.New(pool))).Routes(authenticated)
			// Calendar apps refresh feeds often; 60 at once, then one a second.
			feedLimit := httpapi.NewIPLimiter(time.Second, 60, nil)
			calendar.NewHandler(pool, cfg.Location).Routes(authenticated, api, feedLimit.Middleware())
			imports.NewHandler(pool).Routes(authenticated, httpapi.RequireRole(slices.Concat(httpx.Schedulers, []string{"facility_manager"})...))
			faculty.NewHandler(pool).Routes(authenticated, scheduler)
			exams.NewHandler(pool, notifier, cfg.Location).Routes(authenticated, scheduler, admin)
			inventory.NewHandler(pool, notifier).Routes(authenticated, manager)
			maintenance.NewHandler(pool, notifier).Routes(authenticated)
			notifications.NewHandler(pool).Routes(authenticated, admin)
			audit.NewHandler(pool).Routes(authenticated.Group("", httpapi.RequireRole("super_admin")))
			analytics.NewHandler(pool).Routes(authenticated.Group("", httpapi.RequireRole(ReportRoles...)))
		},
	})
	return router, closeFn, nil
}
