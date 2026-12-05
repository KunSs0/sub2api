package service

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	ActivityBalanceTypeActivity = "activity"
	ActivityBalanceTypeOrdinary = "ordinary"
)

var (
	activityGrantCausePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	activityGrantSourcePattern = regexp.MustCompile(`^[A-Za-z0-9._:/-]{1,128}$`)
)

// ActivityBalanceGrantInput identifies one grant, not a mutable balance.
// SourceNo must be stable and unique within Cause, including across users.
type ActivityBalanceGrantInput struct {
	UserID      int64
	Cause       string
	SourceNo    string
	Amount      decimal.Decimal
	BalanceType string
	GrantedAt   time.Time
	ExpiresAt   *time.Time
}

// GrantActivityBalance claims an immutable receipt and applies the credit once.
// The caller supplies the transaction and its normal balance locks, and must
// roll back on error. An exact replay skips the credit; a changed amount,
// beneficiary, balance type, or expiry for the same source is rejected.
func GrantActivityBalance(ctx context.Context, tx *sql.Tx, in ActivityBalanceGrantInput, credit func(context.Context, *sql.Tx, ActivityBalanceGrantInput) error) error {
	if !activityGrantCausePattern.MatchString(in.Cause) || !activityGrantSourcePattern.MatchString(in.SourceNo) ||
		in.UserID < 1 || !in.Amount.IsPositive() || !in.Amount.Equal(in.Amount.Round(8)) || in.GrantedAt.IsZero() || credit == nil {
		return fmt.Errorf("invalid activity balance grant")
	}
	var inserted bool
	if err := tx.QueryRowContext(ctx, `SELECT record_activity_balance_grant($1, $2, $3, $4, $5, $6, $7)`,
		in.UserID, in.Cause, in.SourceNo, in.Amount.String(), in.BalanceType, in.GrantedAt, in.ExpiresAt).Scan(&inserted); err != nil {
		return fmt.Errorf("record activity balance grant: %w", err)
	}
	if !inserted {
		return nil
	}
	return credit(ctx, tx, in)
}

type ActivityBalanceGrant struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	Cause       string     `json:"cause"`
	SourceNo    string     `json:"source_no"`
	Amount      string     `json:"amount"` // exact decimal USD, not rounded to cents
	BalanceType string     `json:"balance_type"`
	GrantedAt   time.Time  `json:"granted_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type ActivityBalanceGrantFilter struct {
	UserID   int64
	Cause    string
	SourceNo string
	Page     int
	PageSize int
}

type ActivityBalanceGrantPage struct {
	Items    []ActivityBalanceGrant `json:"items"`
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}

type ActivityBalanceGrantService struct {
	db *sql.DB
}

func NewActivityBalanceGrantService(db *sql.DB) *ActivityBalanceGrantService {
	return &ActivityBalanceGrantService{db: db}
}

func (s *ActivityBalanceGrantService) List(ctx context.Context, f ActivityBalanceGrantFilter) (ActivityBalanceGrantPage, error) {
	f.Page = max(f.Page, 1)
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	f.PageSize = min(f.PageSize, 100)
	if f.UserID < 0 || int64(f.Page-1) > math.MaxInt64/int64(f.PageSize) ||
		(f.Cause != "" && !activityGrantCausePattern.MatchString(f.Cause)) ||
		(f.SourceNo != "" && !activityGrantSourcePattern.MatchString(f.SourceNo)) {
		return ActivityBalanceGrantPage{}, infraerrors.BadRequest("INVALID_ACTIVITY_BALANCE_GRANT_FILTER", "invalid activity balance grant filter")
	}
	var args []any
	var predicates []string
	bind := func(column string, value any) {
		args = append(args, value)
		predicates = append(predicates, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if f.UserID != 0 {
		bind("user_id", f.UserID)
	}
	if f.Cause != "" {
		bind("cause", f.Cause)
	}
	if f.SourceNo != "" {
		bind("source_no", f.SourceNo)
	}
	from := " FROM activity_balance_grants"
	if len(predicates) != 0 {
		from += " WHERE " + strings.Join(predicates, " AND ")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ActivityBalanceGrantPage{}, err
	}
	defer tx.Rollback()
	out := ActivityBalanceGrantPage{Items: []ActivityBalanceGrant{}, Page: f.Page, PageSize: f.PageSize}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*)"+from, args...).Scan(&out.Total); err != nil {
		return ActivityBalanceGrantPage{}, err
	}
	offset := int64(f.Page-1) * int64(f.PageSize)
	if offset >= out.Total {
		return out, tx.Commit()
	}
	pageSQL := fmt.Sprintf(" ORDER BY granted_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := tx.QueryContext(ctx, `SELECT id, user_id, cause, source_no, amount, balance_type, granted_at, expires_at`+from+pageSQL,
		append(args, f.PageSize, offset)...)
	if err != nil {
		return ActivityBalanceGrantPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item ActivityBalanceGrant
		var amount decimal.Decimal
		if err := rows.Scan(&item.ID, &item.UserID, &item.Cause, &item.SourceNo, &amount, &item.BalanceType, &item.GrantedAt, &item.ExpiresAt); err != nil {
			return ActivityBalanceGrantPage{}, err
		}
		item.Amount = amount.String()
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return ActivityBalanceGrantPage{}, err
	}
	return out, tx.Commit()
}
