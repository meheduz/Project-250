// Package inventory tracks equipment and who has borrowed it.
package inventory

import (
	"context"
	"net/http"
	"strings"
	"time"

	"campusflow/services/api/internal/httpx"
	"campusflow/services/api/internal/notifications"
	"campusflow/services/api/internal/store/dbgen"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool   *pgxpool.Pool
	q      *dbgen.Queries
	notify *notifications.Notifier
}

func NewHandler(pool *pgxpool.Pool, notify *notifications.Notifier) *Handler {
	return &Handler{pool: pool, q: dbgen.New(pool), notify: notify}
}

// Routes lets everyone browse equipment; manager guards changes and loans.
func (h *Handler) Routes(router *gin.RouterGroup, manager gin.HandlerFunc) {
	router.GET("/equipment", h.list)
	router.POST("/equipment", manager, httpx.Create(h.register))
	router.POST("/equipment/:id/state", manager, httpx.Update(h.setState))
	router.POST("/equipment/:id/checkout", manager, httpx.Update(h.checkout))
	router.POST("/loans/:id/return", manager, h.giveBack)
	router.GET("/loans", h.loans)
}

// list hides who has an item from users who are neither the borrower nor a
// manager.
func (h *Handler) list(c *gin.Context) {
	items, err := h.q.ListEquipment(c.Request.Context())
	if err == nil && !httpx.Is(c, httpx.Managers) {
		for i := range items {
			if items[i].BorrowerID != httpx.UserID(c) {
				items[i].BorrowerID, items[i].BorrowerName, items[i].LoanID, items[i].DueAt = "", pgtype.Text{}, pgtype.Int8{}, pgtype.Timestamptz{}
			}
		}
	}
	httpx.Reply(c, http.StatusOK, items, err)
}

type itemInput struct {
	AssetTag string `json:"asset_tag" binding:"required,max=40"`
	Name     string `json:"name" binding:"required,max=120"`
	Category string `json:"category" binding:"required,max=60"`
}

func (h *Handler) register(ctx context.Context, in itemInput) (dbgen.Equipment, error) {
	return h.q.CreateEquipment(ctx, dbgen.CreateEquipmentParams{
		AssetTag: strings.ToUpper(strings.TrimSpace(in.AssetTag)), Name: strings.TrimSpace(in.Name), Category: strings.TrimSpace(in.Category),
	})
}

type stateInput struct {
	State string `json:"state" binding:"required,oneof=available maintenance retired"`
}

func (h *Handler) setState(ctx context.Context, id int64, in stateInput) (dbgen.Equipment, error) {
	item, err := h.q.ChangeEquipmentState(ctx, dbgen.ChangeEquipmentStateParams{ID: id, State: in.State})
	if err == pgx.ErrNoRows {
		err = httpx.Conflict("the item does not exist, is on loan or is retired")
	}
	return item, err
}

type checkoutInput struct {
	BorrowerEmail string    `json:"borrower_email" binding:"required,email"`
	DueAt         time.Time `json:"due_at" binding:"required"`
	Note          string    `json:"note" binding:"max=500"`
}

func (h *Handler) checkout(ctx context.Context, id int64, in checkoutInput) (dbgen.CreateLoanRow, error) {
	var loan dbgen.CreateLoanRow
	var name string
	if !in.DueAt.After(time.Now()) {
		return loan, httpx.Invalid("the due date must be in the future")
	}
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := h.q.WithTx(tx)
		borrower, err := q.GetUserByEmail(ctx, strings.TrimSpace(in.BorrowerEmail))
		if err == pgx.ErrNoRows || (err == nil && !borrower.IsActive) {
			return httpx.Invalid("no active user has that email")
		}
		if err != nil {
			return err
		}
		item, err := q.LockEquipment(ctx, id)
		if err != nil {
			return err
		}
		if item.State != "available" {
			return httpx.Conflict("the item is not available")
		}
		name = item.Name
		if err := q.SetEquipmentState(ctx, dbgen.SetEquipmentStateParams{ID: id, State: "borrowed"}); err != nil {
			return err
		}
		loan, err = q.CreateLoan(ctx, dbgen.CreateLoanParams{
			EquipmentID: id, BorrowerID: borrower.ID.String(), DueAt: pgtype.Timestamptz{Time: in.DueAt, Valid: true}, Note: strings.TrimSpace(in.Note),
		})
		return err
	})
	if err == nil {
		h.notify.Send(ctx, "equipment", "Equipment checked out to you", name+" is due back on "+in.DueAt.UTC().Format("2 Jan 2006")+".", loan.BorrowerID)
	}
	return loan, err
}

func (h *Handler) giveBack(c *gin.Context) {
	id, ok := httpx.ID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	var loan dbgen.ReturnLoanRow
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := h.q.WithTx(tx)
		var err error
		if loan, err = q.ReturnLoan(ctx, id); err == pgx.ErrNoRows {
			return httpx.Conflict("the loan does not exist or was already returned")
		} else if err != nil {
			return err
		}
		return q.SetEquipmentState(ctx, dbgen.SetEquipmentStateParams{ID: loan.EquipmentID, State: "available"})
	})
	httpx.Reply(c, http.StatusOK, loan, err)
}

// loans shows managers every loan and others their own.
func (h *Handler) loans(c *gin.Context) {
	var borrower pgtype.Text
	if !httpx.Is(c, httpx.Managers) {
		borrower = pgtype.Text{String: httpx.UserID(c), Valid: true}
	}
	items, err := h.q.ListLoans(c.Request.Context(), borrower)
	httpx.Reply(c, http.StatusOK, items, err)
}
