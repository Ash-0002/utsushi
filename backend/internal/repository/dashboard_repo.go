package repository

import (
	"context"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

// DashboardRepo serves the admin home screen. Each method below is exactly
// one query and none of them loops over a result set issuing more: the
// dashboard is the most frequently loaded admin page and an N+1 here would be
// felt on every visit.
type DashboardRepo struct{ db *db.DB }

func NewDashboardRepo(d *db.DB) *DashboardRepo { return &DashboardRepo{db: d} }

// istZone is the shop's wall clock. "Today's revenue" for a Noida shop means
// today in Noida, and the database stores UTC, so the boundary is computed in
// Asia/Kolkata rather than letting the server's zone decide.
const istZone = "Asia/Kolkata"

// OrdersByStatus returns a count for every status that has at least one
// order. The service fills the absent ones with zero so the widget does not
// change shape as the shop empties.
func (r *DashboardRepo) OrdersByStatus(ctx context.Context) (map[string]int, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT status, count(*) FROM orders GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]int, 7)
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// Revenue returns today's and this week's takings in paise, counting only
// orders whose payment has actually been confirmed. An order sitting at
// pending is not revenue, however much the owner hopes it is.
func (r *DashboardRepo) Revenue(ctx context.Context) (today, week int, err error) {
	const q = `
		SELECT
		  COALESCE(SUM(total_paise) FILTER (
		      WHERE created_at >= date_trunc('day',  now() AT TIME ZONE $1::TEXT) AT TIME ZONE $1::TEXT
		  ), 0),
		  COALESCE(SUM(total_paise) FILTER (
		      WHERE created_at >= date_trunc('week', now() AT TIME ZONE $1::TEXT) AT TIME ZONE $1::TEXT
		  ), 0)
		  FROM orders
		 WHERE payment_status = 'paid'`

	err = r.db.Pool.QueryRow(ctx, q, istZone).Scan(&today, &week)
	return today, week, err
}

// OldestUnfulfilled is the "print this next" widget. The phone number is
// truncated to its last four digits in SQL, so the full number never leaves
// the database for a screen that does not need it.
func (r *DashboardRepo) OldestUnfulfilled(ctx context.Context, limit int) ([]models.QueuedOrder, error) {
	const q = `
		SELECT o.id, o.order_number, o.customer_name, right(o.phone, 4),
		       o.status, o.payment_status, o.total_paise,
		       (SELECT count(*) FROM order_items oi WHERE oi.order_id = o.id),
		       o.created_at
		  FROM orders o
		 WHERE o.status NOT IN ('delivered','cancelled')
		 ORDER BY o.created_at ASC
		 LIMIT $1`

	rows, err := r.db.Pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.QueuedOrder, 0, limit)
	for rows.Next() {
		var o models.QueuedOrder
		if err := rows.Scan(&o.ID, &o.OrderNumber, &o.CustomerName,
			&o.PhoneLast4, &o.Status, &o.PaymentStatus, &o.TotalPaise,
			&o.ItemCount, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LowAvailability lists colours the owner has switched off on live products —
// the reorder-filament list.
func (r *DashboardRepo) LowAvailability(ctx context.Context, limit int) ([]models.LowStockItem, error) {
	const q = `
		SELECT p.id, p.name, p.slug, v.colour_name, v.colour_hex
		  FROM product_variants v
		  JOIN products p ON p.id = v.product_id
		 WHERE v.is_available = FALSE
		   AND p.deleted_at IS NULL
		   AND p.status = 'active'
		 ORDER BY p.name, v.position
		 LIMIT $1`

	rows, err := r.db.Pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.LowStockItem, 0, limit)
	for rows.Next() {
		var it models.LowStockItem
		if err := rows.Scan(&it.ProductID, &it.ProductName, &it.ProductSlug,
			&it.ColourName, &it.ColourHex); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// OrdersBySource counts the last 30 days of orders per source tag, most
// first. Cancelled orders are left out: a junk order the owner cancelled is
// not a sign that a channel works.
func (r *DashboardRepo) OrdersBySource(ctx context.Context) ([]models.SourceCount, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT source, count(*) FROM orders
		 WHERE created_at >= now() - interval '30 days'
		   AND status <> 'cancelled'
		 GROUP BY source ORDER BY count(*) DESC, source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.SourceCount, 0, 8)
	for rows.Next() {
		var sc models.SourceCount
		if err := rows.Scan(&sc.Source, &sc.Count); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}
