package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go-todo/internal/store"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Each run owns an isolated schema. No existing application tables are touched.
func testApp(t *testing.T) *App {
	t.Helper()
	a, _ := testAppWithDSN(t)
	return a
}

func testAppWithDSN(t *testing.T) (*App, string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx := context.Background()
	conn, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	schema := "test_" + randomToken()[:16]
	_, err = conn.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := conn.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
		assert.NoError(t, err)
		assert.NoError(t, conn.Close())
	})
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	params := u.Query()
	params.Set("search_path", schema)
	u.RawQuery = params.Encode()
	isolated, err := sql.Open("pgx", u.String())
	require.NoError(t, err)
	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.UpContext(ctx, isolated, "../../db/migrations"))
	// Round trip the migrations on the isolated, empty schema.
	require.NoError(t, goose.DownToContext(ctx, isolated, "../../db/migrations", 0))
	require.NoError(t, goose.UpContext(ctx, isolated, "../../db/migrations"))
	require.NoError(t, isolated.Close())
	a, err := Open(ctx, u.String(), false)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, a.Close()) })
	require.NoError(t, a.Bootstrap(ctx, "admin@example.test", "test-password-123"))
	return a, u.String()
}

type browser struct {
	t       *testing.T
	handler http.Handler
	cookies map[string]*http.Cookie
}

func newBrowser(t *testing.T, a *App) *browser {
	return &browser{t: t, handler: a.Echo(), cookies: map[string]*http.Cookie{}}
}
func (b *browser) request(method, path string, form url.Values) *httptest.ResponseRecorder {
	b.t.Helper()
	if form == nil {
		form = url.Values{}
	}
	if method == "POST" {
		if c := b.cookies["csrf"]; c != nil {
			form.Set("csrf", c.Value)
		}
	}
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range b.cookies {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	b.handler.ServeHTTP(w, r)
	for _, cookie := range w.Result().Cookies() {
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
		} else {
			b.cookies[cookie.Name] = cookie
		}
	}
	return w
}
func (b *browser) login(email string) {
	b.t.Helper()
	require.Equal(b.t, 200, b.request("GET", "/auth/sign_in", nil).Code)
	w := b.request("POST", "/auth/sign_in", url.Values{"email": {email}, "password": {"test-password-123"}})
	require.Equal(b.t, 303, w.Code, w.Body.String())
	require.Equal(b.t, "/", w.Header().Get("Location"))
}

func TestConsoleWithPostgres(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	b := newBrowser(t, a)
	assert.Equal(t, 303, b.request("GET", "/", nil).Code)
	w := b.request("POST", "/console/products", nil)
	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/auth/sign_in", w.Header().Get("Location"))
	b.login("admin@example.test")
	assert.Equal(t, 200, b.request("HEAD", "/auth/sign_in", nil).Code)
	assert.Equal(t, 200, b.request("GET", "/", nil).Code)
	for _, path := range []string{"/console/products", "/console/products/new", "/console/admins", "/console/admins/new", "/faq", "/up"} {
		assert.Equal(t, 200, b.request("GET", path, nil).Code, path)
	}
	w = b.request("POST", "/console/products", url.Values{"name": {"<script>alert(1)</script> 椅子"}, "status": {"on_sale"}, "tax_rate": {"10"}})
	require.Equal(t, 303, w.Code, w.Body.String())
	productPath := w.Header().Get("Location")
	w = b.request("GET", productPath, nil)
	assert.Equal(t, 200, w.Code)
	assert.NotContains(t, w.Body.String(), "<script>alert(1)</script>")
	assert.Contains(t, w.Body.String(), "&lt;script&gt;")
	assert.Equal(t, 200, b.request("GET", productPath+"/edit", nil).Code)
	assert.Equal(t, 200, b.request("GET", productPath+"/skus/new", nil).Code)
	w = b.request("POST", productPath, nil)
	assert.Equal(t, 422, w.Code)
	w = b.request("POST", productPath, url.Values{"name": {"更新した椅子"}, "status": {"draft"}, "tax_rate": {"8"}})
	assert.Equal(t, 303, w.Code)
	skuForm := url.Values{"code": {" chair-01 "}, "size": {" M "}, "color": {" 青 "}, "price_yen": {"12000"}, "stock_quantity": {"3"}}
	w = b.request("POST", productPath+"/skus", skuForm)
	require.Equal(t, 303, w.Code, w.Body.String())
	w = b.request("POST", productPath+"/skus", skuForm)
	assert.Equal(t, 422, w.Code, "duplicate SKU code")
	skuForm.Set("code", "CHAIR-02")
	w = b.request("POST", productPath+"/skus", skuForm)
	assert.Equal(t, 422, w.Code, "duplicate normalized variant")
	products, err := a.queries.ListProducts(ctx, store.ListProductsParams{Search: "更新"})
	require.NoError(t, err)
	require.Len(t, products, 1)
	skus, err := a.queries.ListSKUs(ctx, products[0].ID)
	require.NoError(t, err)
	require.Len(t, skus, 1)
	assert.Equal(t, "CHAIR-01", skus[0].Code)
	skuPath := fmt.Sprintf("%s/skus/%d", productPath, skus[0].ID)
	assert.Equal(t, 200, b.request("GET", skuPath+"/edit", nil).Code)
	skuForm.Set("code", "CHAIR-01")
	skuForm.Set("stock_quantity", "7")
	assert.Equal(t, 303, b.request("POST", skuPath, skuForm).Code)
	// A SKU must belong to the product in the path.
	other, err := a.queries.CreateProduct(ctx, store.CreateProductParams{Name: "別商品", Status: "draft", TaxRate: 10})
	require.NoError(t, err)
	assert.Equal(t, 404, b.request("POST", fmt.Sprintf("/console/products/%d/skus/%d/delete", other, skus[0].ID), nil).Code)
	assert.Equal(t, 303, b.request("POST", skuPath+"/delete", nil).Code)
	assert.Equal(t, 303, b.request("POST", productPath+"/delete", nil).Code)
	assert.Equal(t, 404, b.request("GET", productPath, nil).Code)

	// New admins always start as operators, even if the form is tampered with.
	w = b.request("POST", "/console/admins", url.Values{"email": {"operator@example.test"}, "password": {"test-password-123"}, "password_confirmation": {"test-password-123"}, "role": {"super_admin"}})
	require.Equal(t, 303, w.Code, w.Body.String())
	adminPath := w.Header().Get("Location")
	operator, err := a.queries.FindLoginAdmin(ctx, "operator@example.test")
	require.NoError(t, err)
	assert.Equal(t, "operator", operator.Role)
	assert.Equal(t, 200, b.request("GET", adminPath, nil).Code)
	assert.Equal(t, 200, b.request("GET", adminPath+"/edit", nil).Code)
	op := newBrowser(t, a)
	op.login(operator.Email)
	for _, path := range []string{"/console/admins/new", adminPath + "/edit"} {
		assert.Equal(t, 403, op.request("GET", path, nil).Code)
	}
	assert.Equal(t, 403, op.request("POST", adminPath+"/delete", nil).Code)
	assert.Equal(t, 200, op.request("GET", "/console/products", nil).Code)
	current, err := a.queries.FindLoginAdmin(ctx, "admin@example.test")
	require.NoError(t, err)
	assert.Equal(t, 422, b.request("POST", fmt.Sprintf("/console/admins/%d/delete", current.ID), nil).Code)
	// Bootstrap does not create a second super admin or reset credentials.
	require.NoError(t, a.Bootstrap(ctx, "second@example.test", "test-password-456"))
	_, err = a.queries.FindLoginAdmin(ctx, "second@example.test")
	assert.ErrorIs(t, err, sql.ErrNoRows)
	assert.Equal(t, 303, b.request("POST", adminPath+"/delete", nil).Code)
	assert.Equal(t, 303, op.request("GET", "/", nil).Code, "discarded admin loses access immediately")
	// Failed account saves leave no history, while a successful role change
	// records the database roles before and after the transaction.
	w = b.request("POST", "/console/admins", url.Values{"email": {"reviewer@example.test"}, "password": {"test-password-123"}, "password_confirmation": {"test-password-123"}})
	require.Equal(t, 303, w.Code, w.Body.String())
	reviewerPath := w.Header().Get("Location")
	reviewer, err := a.queries.FindLoginAdmin(ctx, "reviewer@example.test")
	require.NoError(t, err)
	w = b.request("POST", reviewerPath, url.Values{"email": {current.Email}, "role": {"super_admin"}})
	require.Equal(t, 422, w.Code, w.Body.String())
	w = b.request("POST", reviewerPath, url.Values{"email": {reviewer.Email}, "role": {"super_admin"}})
	require.Equal(t, 303, w.Code, w.Body.String())

	rows, err := a.db.QueryContext(ctx, `SELECT actor_admin_id, action, target_type,
		target_id, coalesce(previous_role, ''), coalesce(new_role, ''), occurred_at IS NOT NULL
		FROM audit_events ORDER BY id`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	type event struct {
		action, target, before, after string
		id                            int64
	}
	var events []event
	for rows.Next() {
		var item event
		var actor int64
		var hasTime bool
		require.NoError(t, rows.Scan(&actor, &item.action, &item.target, &item.id, &item.before, &item.after, &hasTime))
		assert.Equal(t, current.ID, actor)
		assert.True(t, hasTime)
		events = append(events, item)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []event{
		{action: "update", target: "product", id: products[0].ID},
		{action: "update", target: "sku", id: skus[0].ID},
		{action: "delete", target: "sku", id: skus[0].ID},
		{action: "delete", target: "product", id: products[0].ID},
		{action: "create", target: "admin", id: operator.ID},
		{action: "delete", target: "admin", id: operator.ID},
		{action: "create", target: "admin", id: reviewer.ID},
		{action: "update", target: "admin", id: reviewer.ID, before: "operator", after: "super_admin"},
	}, events)
	assert.Equal(t, 303, b.request("POST", "/auth/sign_out", nil).Code)
	assert.Equal(t, 303, b.request("GET", "/", nil).Code)
}

func TestAuditProductDeletionAndRollback(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	b := newBrowser(t, a)
	b.login("admin@example.test")
	productID, err := a.queries.CreateProduct(ctx, store.CreateProductParams{Name: "椅子", Status: "draft", TaxRate: 10})
	require.NoError(t, err)
	for _, code := range []string{"CHAIR-01", "CHAIR-02"} {
		require.NoError(t, a.queries.CreateSKU(ctx, store.CreateSKUParams{ProductID: productID, Code: code, Size: code, PriceYen: 100}))
	}
	skus, err := a.queries.ListSKUs(ctx, productID)
	require.NoError(t, err)
	require.Len(t, skus, 2)
	path := fmt.Sprintf("/console/products/%d", productID)

	// A failure to record history must also undo the change itself.
	_, err = a.db.ExecContext(ctx, "ALTER TABLE audit_events ADD CONSTRAINT reject_products CHECK (target_type <> 'product')")
	require.NoError(t, err)
	assert.Equal(t, 500, b.request("POST", path+"/delete", nil).Code)
	assert.Equal(t, 500, b.request("POST", path, url.Values{"name": {"机"}, "status": {"draft"}, "tax_rate": {"10"}}).Code)
	product, err := a.queries.FindProduct(ctx, productID)
	require.NoError(t, err)
	assert.Equal(t, "椅子", product.Name)
	remaining, err := a.queries.ListSKUs(ctx, productID)
	require.NoError(t, err)
	assert.Len(t, remaining, 2)
	var count int
	require.NoError(t, a.db.QueryRowContext(ctx, "SELECT count(*) FROM audit_events").Scan(&count))
	assert.Zero(t, count)

	// SKUs removed together with their product are recorded individually.
	_, err = a.db.ExecContext(ctx, "ALTER TABLE audit_events DROP CONSTRAINT reject_products")
	require.NoError(t, err)
	require.Equal(t, 303, b.request("POST", path+"/delete", nil).Code)
	rows, err := a.db.QueryContext(ctx, "SELECT action || ' ' || target_type || ' ' || target_id FROM audit_events")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var events []string
	for rows.Next() {
		var event string
		require.NoError(t, rows.Scan(&event))
		events = append(events, event)
	}
	require.NoError(t, rows.Err())
	assert.ElementsMatch(t, []string{
		fmt.Sprintf("delete sku %d", skus[0].ID),
		fmt.Sprintf("delete sku %d", skus[1].ID),
		fmt.Sprintf("delete product %d", productID),
	}, events)
}

func TestLoginCSRFAndRateLimit(t *testing.T) {
	a := testApp(t)
	b := newBrowser(t, a)
	b.request("GET", "/auth/sign_in", nil)
	for i := 0; i < 5; i++ {
		assert.Equal(t, 422, b.request("POST", "/auth/sign_in", url.Values{"email": {"missing@example.test"}, "password": {"wrong"}}).Code)
	}
	assert.Equal(t, 429, b.request("POST", "/auth/sign_in", url.Values{"email": {"missing@example.test"}, "password": {"wrong"}}).Code)
	r := httptest.NewRequest("POST", "/auth/sign_in", strings.NewReader("csrf=wrong"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(b.cookies["csrf"])
	w := httptest.NewRecorder()
	b.handler.ServeHTTP(w, r)
	assert.Equal(t, 403, w.Code)
	r = httptest.NewRequest("POST", "/auth/sign_in", strings.NewReader(url.Values{"csrf": {b.cookies["csrf"].Value}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://untrusted.example")
	r.AddCookie(b.cookies["csrf"])
	w = httptest.NewRecorder()
	b.handler.ServeHTTP(w, r)
	assert.Equal(t, 403, w.Code)
}

func TestSessionCleanupWithoutLogin(t *testing.T) {
	a := testApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	admin, err := a.queries.FindLoginAdmin(ctx, "admin@example.test")
	require.NoError(t, err)
	_, err = a.db.ExecContext(ctx, "INSERT INTO sessions (token_hash, admin_id, expires_at) VALUES ('expired', $1, now() - interval '1 day')", admin.ID)
	require.NoError(t, err)
	require.NoError(t, a.queries.CreateSession(ctx, store.CreateSessionParams{TokenHash: "active", AdminID: admin.ID}))

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.RunAuthCleanup(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	require.Eventually(t, func() bool {
		var exists bool
		err := a.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash = 'expired')").Scan(&exists)
		return err == nil && !exists
	}, 5*time.Second, 10*time.Millisecond)
	_, err = a.queries.FindSessionAdmin(ctx, "active")
	require.NoError(t, err)
}

func TestLoginLimitBoundsDistinctIdentities(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	// Expired identities must not count toward the bound.
	_, err := a.db.ExecContext(ctx, `INSERT INTO login_attempts (identity_hash, attempts, expires_at)
		SELECT 'active-' || n, 1, now() + interval '10 minutes' FROM generate_series(1, 9999) AS n
		UNION ALL SELECT 'expired-' || n, 1, now() - interval '1 minute' FROM generate_series(1, 100) AS n`)
	require.NoError(t, err)
	b := newBrowser(t, a)
	require.Equal(t, http.StatusOK, b.request("GET", "/auth/sign_in", nil).Code)
	attempt := func(email string) int {
		t.Helper()
		return b.request("POST", "/auth/sign_in", url.Values{"email": {email}, "password": {"wrong"}}).Code
	}

	assert.Equal(t, http.StatusUnprocessableEntity, attempt("first@example.test"), "the last free slot is usable")
	assert.Equal(t, http.StatusTooManyRequests, attempt("second@example.test"), "new identities are refused at the bound")
	assert.Equal(t, http.StatusUnprocessableEntity, attempt("first@example.test"), "tracked identities keep their attempts")
	var count int
	require.NoError(t, a.db.QueryRowContext(ctx, "SELECT count(*) FROM login_attempts WHERE identity_hash = $1", tokenHash("second@example.test")).Scan(&count))
	assert.Zero(t, count)

	_, err = a.db.ExecContext(ctx, "UPDATE login_attempts SET expires_at = now() - interval '1 second' WHERE identity_hash = 'active-1'")
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnprocessableEntity, attempt("second@example.test"), "an expired identity frees a slot")
}

func TestLoginLimitAcrossInstances(t *testing.T) {
	a, dsn := testAppWithDSN(t)
	ctx := t.Context()
	peer, err := Open(ctx, dsn, false)
	require.NoError(t, err)
	browsers := []*browser{newBrowser(t, a), newBrowser(t, peer)}
	for _, b := range browsers {
		require.Equal(t, http.StatusOK, b.request("GET", "/auth/sign_in", nil).Code)
	}
	for i := range 5 {
		res := browsers[i%len(browsers)].request("POST", "/auth/sign_in", url.Values{
			"email": {" ADMIN@example.test "}, "password": {"wrong"},
		})
		require.Equal(t, http.StatusUnprocessableEntity, res.Code)
	}
	check := func(b *browser) {
		t.Helper()
		res := b.request("POST", "/auth/sign_in", url.Values{
			"email": {"admin@example.test"}, "password": {"test-password-123"},
		})
		require.Equal(t, http.StatusTooManyRequests, res.Code)
	}
	for _, b := range browsers {
		check(b)
	}
	require.NoError(t, peer.Close())

	restarted, err := Open(ctx, dsn, false)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, restarted.Close()) })
	b := newBrowser(t, restarted)
	require.Equal(t, http.StatusOK, b.request("GET", "/auth/sign_in", nil).Code)
	check(b)

	_, err = a.db.ExecContext(ctx, "UPDATE login_attempts SET expires_at = now() - interval '1 second'")
	require.NoError(t, err)
	b.login("admin@example.test")
	var count int
	require.NoError(t, a.db.QueryRowContext(ctx, "SELECT count(*) FROM login_attempts").Scan(&count))
	assert.Zero(t, count)
}

// Credentials can change after login has verified them but before it creates the
// session. The session must not outlive that change.
func TestLoginRechecksCredentials(t *testing.T) {
	for _, tc := range []struct{ name, change string }{
		{"password change", "UPDATE admins SET password_hash = 'replaced' WHERE id = $1"},
		{"account deletion", "UPDATE admins SET deleted_at = now() WHERE id = $1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp(t)
			ctx := t.Context()
			admin, err := a.queries.FindLoginAdmin(ctx, "admin@example.test")
			require.NoError(t, err)
			b := newBrowser(t, a)
			require.Equal(t, http.StatusOK, b.request("GET", "/auth/sign_in", nil).Code)

			// Login still reads the old row, then waits for this uncommitted change.
			tx, err := a.db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			var pid int
			require.NoError(t, tx.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid))
			_, err = tx.ExecContext(ctx, tc.change, admin.ID)
			require.NoError(t, err)

			result := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				result <- b.request("POST", "/auth/sign_in", url.Values{"email": {admin.Email}, "password": {"test-password-123"}})
			}()
			require.Eventually(t, func() bool {
				var waiting bool
				err := a.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))", pid).Scan(&waiting)
				return err == nil && waiting
			}, 10*time.Second, 10*time.Millisecond, "login must wait for the pending change")
			require.NoError(t, tx.Commit())

			assert.Equal(t, http.StatusUnprocessableEntity, (<-result).Code)
			var sessions int
			require.NoError(t, a.db.QueryRowContext(ctx, "SELECT count(*) FROM sessions").Scan(&sessions))
			assert.Zero(t, sessions)
		})
	}
}
