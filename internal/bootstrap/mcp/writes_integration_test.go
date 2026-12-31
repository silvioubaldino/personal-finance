package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"personal-finance/internal/bootstrap/registry"
	"personal-finance/internal/plataform/database"
	"personal-finance/pkg/log"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	wUser = "uid-w-main"
	wSolo = "uid-w-solo"
	wFoe  = "uid-w-foe"
)

type wfix struct {
	t        *testing.T
	db       *gorm.DB
	engine   *gin.Engine
	clientID string

	w1, w2, solo, foeWallet uuid.UUID
	card                    uuid.UUID
	catFood, catSalary      uuid.UUID
	subRestaurant           uuid.UUID
	foeCat                  uuid.UUID
	today, yesterday        string
}

func newWFix(t *testing.T) *wfix {
	t.Helper()
	dsn := os.Getenv("MCP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MCP_TEST_DATABASE_URL não definida")
	}
	log.SetGlobalLogger(log.New(log.WithLevel("error")))
	gin.SetMode(gin.TestMode)
	require.NoError(t, database.RunMigrations(dsn, "file://../../../db/migrations/"))
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	t.Setenv("MCP_PUBLIC_BASE_URL", eBase)
	t.Setenv("WEB_APP_URL", eWeb)
	engine, err := NewEngine(registry.NewRegistry(db), log.New(log.WithLevel("error")), stubClaims{})
	require.NoError(t, err)

	now := time.Now().In(time.FixedZone("BRT", -3*3600))
	f := &wfix{
		t: t, db: db, engine: engine,
		w1: uuid.New(), w2: uuid.New(), solo: uuid.New(), foeWallet: uuid.New(), card: uuid.New(),
		catFood: uuid.New(), catSalary: uuid.New(), subRestaurant: uuid.New(), foeCat: uuid.New(),
		today: now.Format("2006-01-02"), yesterday: now.AddDate(0, 0, -1).Format("2006-01-02"),
	}
	f.seed()
	f.clientID = register(t, engine)
	return f
}

func (f *wfix) exec(sql string, args ...any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Exec(sql, args...).Error)
}

func (f *wfix) seed() {
	f.exec(`TRUNCATE oauth_clients, oauth_connections, oauth_authorization_requests, oauth_tokens CASCADE`)
	users := []any{wUser, wSolo, wFoe}
	f.exec(`DELETE FROM movements WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM recurrent_movements WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM estimate_sub_categories WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM estimate_categories WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM invoices WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM credit_cards WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM sub_categories WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM categories WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM wallets WHERE user_id IN ?`, users)
	f.exec(`DELETE FROM users WHERE id IN ?`, users)
	f.exec(`INSERT INTO users(id) VALUES (?), (?), (?)`, wUser, wSolo, wFoe)
	f.exec(`INSERT INTO wallets(id, description, balance, user_id) VALUES (?, 'Nubank', 1000, ?), (?, 'Itaú', 200, ?), (?, 'Única', 50, ?), (?, 'Do outro', 10, ?)`,
		f.w1, wUser, f.w2, wUser, f.solo, wSolo, f.foeWallet, wFoe)
	f.exec(`INSERT INTO categories(id, description, is_income, user_id) VALUES (?, 'Alimentação', false, ?), (?, 'Salário', true, ?), (?, 'Alheia', false, ?)`,
		f.catFood, wUser, f.catSalary, wUser, f.foeCat, wFoe)
	f.exec(`INSERT INTO sub_categories(id, description, category_id, user_id) VALUES (?, 'Restaurante', ?, ?)`, f.subRestaurant, f.catFood, wUser)
	f.exec(`INSERT INTO credit_cards(id, name, credit_limit, closing_day, due_day, default_wallet_id, user_id) VALUES (?, 'Cartão Roxo', 5000, 10, 20, ?, ?)`,
		f.card, f.w1, wUser)
}

func (f *wfix) connect(userID string, scopes ...string) string {
	f.t.Helper()
	app := appRoutes(f.db, userID)
	reqID := authorizeScope(f.t, f.engine, f.clientID, strings.Join(scopes, " "))
	quoted := make([]string, len(scopes))
	for i, s := range scopes {
		quoted[i] = `"` + s + `"`
	}
	code := approveScopes(f.t, app, reqID, "["+strings.Join(quoted, ",")+"]")
	return exchange(f.t, f.engine, f.clientID, code)
}

type toolRes struct {
	IsError bool
	Code    string
	Message string
	Raw     string
	Out     map[string]any
	Texts   []string
}

func (f *wfix) tool(token, name string, args map[string]any) toolRes {
	f.t.Helper()
	_, res := call(f.t, f.engine, token, "tools/call", map[string]any{"name": name, "arguments": args})
	tr := toolRes{}
	if res["isError"] == true {
		tr.IsError = true
		text := res["content"].([]any)[0].(map[string]any)["text"].(string)
		tr.Raw = text
		var env struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(text), &env); err == nil {
			tr.Code, tr.Message = env.Error.Code, env.Error.Message
		} else {
			tr.Message = text
		}
		return tr
	}
	tr.Out, _ = res["structuredContent"].(map[string]any)
	for _, c := range res["content"].([]any) {
		tr.Texts = append(tr.Texts, c.(map[string]any)["text"].(string))
	}
	return tr
}

func (f *wfix) mustTool(token, name string, args map[string]any) toolRes {
	f.t.Helper()
	tr := f.tool(token, name, args)
	require.False(f.t, tr.IsError, "%s: %s %s", name, tr.Code, tr.Message)
	return tr
}

func (f *wfix) confirm(token string, prep toolRes) toolRes {
	return f.tool(token, "confirm_write", map[string]any{
		"confirmation_id": prep.Out["confirmation_id"], "summary": prep.Out["summary"],
	})
}

func (f *wfix) count(sql string, args ...any) int64 {
	f.t.Helper()
	var n int64
	require.NoError(f.t, f.db.Raw(sql, args...).Scan(&n).Error)
	return n
}

func (f *wfix) balance(id uuid.UUID) float64 {
	f.t.Helper()
	var b float64
	require.NoError(f.t, f.db.Raw(`SELECT balance FROM wallets WHERE id = ?`, id).Scan(&b).Error)
	return b
}

func (f *wfix) cardLimit() float64 {
	f.t.Helper()
	var b float64
	require.NoError(f.t, f.db.Raw(`SELECT credit_limit FROM credit_cards WHERE id = ?`, f.card).Scan(&b).Error)
	return b
}

func (f *wfix) movements(user string) int64 {
	return f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ?`, user)
}

func (f *wfix) lunch(amount float64) map[string]any {
	return map[string]any{
		"description": "Almoço", "amount": amount, "date": f.today,
		"category_id": f.catFood.String(), "wallet_id": f.w1.String(),
	}
}

func (f *wfix) prepareLunch(token string, amount float64) toolRes {
	return f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{f.lunch(amount)}})
}

func TestIntegration_Writes_PrepareDoesNotPersistAndConfirmCommitsOnce(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.prepareLunch(token, 42)

	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, 1000.0, f.balance(f.w1))
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM mcp_writes WHERE status = 'pending' AND user_id = ?`, wUser))
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM invoices WHERE user_id = ?`, wUser))
	summary := prep.Out["summary"].(string)
	assert.Contains(t, summary, "despesa de R$ 42,00")
	assert.Contains(t, summary, "Almoço")
	assert.Contains(t, summary, "carteira Nubank")
	changes := prep.Out["changes"].([]any)
	assert.Equal(t, "Valor", changes[2].(map[string]any)["label"])
	assert.Nil(t, changes[2].(map[string]any)["before"])
	assert.Equal(t, "R$ 42,00", changes[2].(map[string]any)["after"])
	effects := prep.Out["effects"].([]any)
	require.Len(t, effects, 1)
	assert.Equal(t, "Saldo da carteira Nubank", effects[0].(map[string]any)["label"])
	assert.Equal(t, "R$ 1.000,00", effects[0].(map[string]any)["before"])
	assert.Equal(t, "R$ 958,00", effects[0].(map[string]any)["after"])

	first := f.confirm(token, prep)
	second := f.confirm(token, prep)

	require.False(t, first.IsError, first.Message)
	assert.Equal(t, "committed", first.Out["status"])
	assert.Equal(t, summary, first.Out["summary"])
	assert.Equal(t, int64(1), f.movements(wUser))
	assert.Equal(t, 958.0, f.balance(f.w1))
	require.False(t, second.IsError, second.Message)
	assert.Equal(t, first.Out, second.Out)
	assert.Equal(t, int64(1), f.movements(wUser))
	assert.Len(t, first.Out["entity_ids"], 1)
	assert.Equal(t, eWeb+"/dashboard", first.Out["app_url"])
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM mcp_writes WHERE status = 'committed' AND committed_at IS NOT NULL AND after IS NOT NULL`))
}

func TestIntegration_Writes_ContentCarriesTheResultForTextOnlyClients(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.prepareLunch(token, 42)

	require.Len(t, prep.Texts, 2)
	assert.True(t, strings.HasPrefix(prep.Texts[0], prep.Out["summary"].(string)))
	var prepJSON map[string]any
	require.NoError(t, json.Unmarshal([]byte(prep.Texts[1]), &prepJSON))
	assert.Equal(t, prep.Out, prepJSON)
	assert.NotEmpty(t, prepJSON["confirmation_id"])

	confirmed := f.mustTool(token, "confirm_write", map[string]any{
		"confirmation_id": prepJSON["confirmation_id"], "summary": prepJSON["summary"],
	})

	require.Len(t, confirmed.Texts, 2)
	assert.Equal(t, "Escrita aplicada: "+prepJSON["summary"].(string), confirmed.Texts[0])
	var confirmJSON map[string]any
	require.NoError(t, json.Unmarshal([]byte(confirmed.Texts[1]), &confirmJSON))
	assert.Equal(t, confirmed.Out, confirmJSON)
	assert.Equal(t, "committed", confirmJSON["status"])
	assert.Equal(t, int64(1), f.movements(wUser))
}

func TestIntegration_Writes_ConfirmGuards(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	otherConn := f.connect(wUser, "finance:read", "finance:write")
	foeToken := f.connect(wFoe, "finance:read", "finance:write")

	tests := map[string]struct {
		run  func() toolRes
		code string
	}{
		"confirmation from another connection of the same user": {
			run:  func() toolRes { return f.confirm(otherConn, f.prepareLunch(token, 10)) },
			code: "confirmation_not_found",
		},
		"confirmation from another user": {
			run:  func() toolRes { return f.confirm(foeToken, f.prepareLunch(token, 10)) },
			code: "confirmation_not_found",
		},
		"unknown confirmation id": {
			run: func() toolRes {
				return f.tool(token, "confirm_write", map[string]any{"confirmation_id": uuid.NewString(), "summary": "x"})
			},
			code: "confirmation_not_found",
		},
		"expired confirmation": {
			run: func() toolRes {
				prep := f.prepareLunch(token, 10)
				f.exec(`UPDATE mcp_writes SET expires_at = now() - interval '1 second' WHERE id = ?`, prep.Out["confirmation_id"])
				return f.confirm(token, prep)
			},
			code: "confirmation_not_found",
		},
		"summary not identical": {
			run: func() toolRes {
				prep := f.prepareLunch(token, 10)
				return f.tool(token, "confirm_write", map[string]any{
					"confirmation_id": prep.Out["confirmation_id"], "summary": prep.Out["summary"].(string) + " ",
				})
			},
			code: "summary_mismatch",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			before := f.movements(wUser)

			res := tc.run()

			assert.True(t, res.IsError)
			assert.Equal(t, tc.code, res.Code)
			assert.Equal(t, before, f.movements(wUser))
			assert.Equal(t, 1000.0, f.balance(f.w1))
		})
	}
}

func TestIntegration_Writes_ConflictAfterEditInTheApp(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	created := f.confirm(token, f.prepareLunch(token, 40))
	id := created.Out["entity_ids"].([]any)[0].(string)
	prep := f.mustTool(token, "prepare_movement_update", map[string]any{"movement_id": id, "amount": 42})
	f.exec(`UPDATE movements SET description = 'Almoço editado', date_update = now() + interval '1 second' WHERE id = ?`, id)

	res := f.confirm(token, prep)

	assert.True(t, res.IsError)
	assert.Equal(t, "conflict", res.Code)
	assert.Equal(t, 960.0, f.balance(f.w1))
}

func TestIntegration_Writes_UpdateMovement(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	created := f.confirm(token, f.prepareLunch(token, 40))
	id := created.Out["entity_ids"].([]any)[0].(string)

	prep := f.mustTool(token, "prepare_movement_update", map[string]any{"movement_id": id, "amount": 42, "date": f.yesterday})
	assert.Equal(t, 960.0, f.balance(f.w1))
	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Equal(t, 958.0, f.balance(f.w1))
	var date string
	require.NoError(t, f.db.Raw(`SELECT date::text FROM movements WHERE id = ?`, id).Scan(&date).Error)
	assert.Equal(t, f.yesterday, date)
	labels := []string{}
	for _, c := range prep.Out["changes"].([]any) {
		labels = append(labels, c.(map[string]any)["label"].(string))
	}
	assert.Equal(t, []string{"Valor", "Data"}, labels)
	effects := prep.Out["effects"].([]any)
	require.Len(t, effects, 1)
	assert.Equal(t, "R$ 960,00", effects[0].(map[string]any)["before"])
	assert.Equal(t, "R$ 958,00", effects[0].(map[string]any)["after"])

	unpay := f.mustTool(token, "prepare_movement_update", map[string]any{"movement_id": id, "is_paid": false})
	require.False(t, f.confirm(token, unpay).IsError)
	assert.Equal(t, 1000.0, f.balance(f.w1))
}

func TestIntegration_Writes_UpdateRejections(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	transfer := f.confirm(token, f.mustTool(token, "prepare_internal_transfer", map[string]any{
		"from_wallet_id": f.w1.String(), "to_wallet_id": f.w2.String(), "amount": 10, "date": f.today,
	}))
	legID := transfer.Out["entity_ids"].([]any)[0].(string)
	payment := uuid.New()
	f.exec(`INSERT INTO movements(id, description, amount, date, user_id, is_paid, wallet_id, type_payment, category_id) VALUES (?, 'Pagamento da fatura', -10, ?, ?, true, ?, 'invoice_payment', ?)`,
		payment, f.today, wUser, f.w1, f.catFood)
	foe := uuid.New()
	f.exec(`INSERT INTO movements(id, description, amount, date, user_id, is_paid, wallet_id, type_payment, category_id) VALUES (?, 'Do outro', -10, ?, ?, true, ?, 'debit_card', ?)`,
		foe, f.today, wFoe, f.foeWallet, f.foeCat)
	own := f.confirm(token, f.prepareLunch(token, 5)).Out["entity_ids"].([]any)[0].(string)
	unknown := uuid.NewString()

	tests := map[string]struct {
		args map[string]any
		code string
	}{
		"transfer leg":              {map[string]any{"movement_id": legID, "amount": 11}, "invalid_input"},
		"invoice payment":           {map[string]any{"movement_id": payment.String(), "amount": 11}, "invalid_input"},
		"another user's movement":   {map[string]any{"movement_id": foe.String(), "amount": 11}, "not_found"},
		"unknown movement":          {map[string]any{"movement_id": unknown, "amount": 11}, "not_found"},
		"no field to change":        {map[string]any{"movement_id": own}, "invalid_input"},
		"same values":               {map[string]any{"movement_id": own, "amount": 5}, "invalid_input"},
		"another user's category":   {map[string]any{"movement_id": own, "category_id": f.foeCat.String()}, "not_found"},
		"another user's wallet":     {map[string]any{"movement_id": own, "wallet_id": f.foeWallet.String()}, "not_found"},
		"subcategory of other cat":  {map[string]any{"movement_id": own, "category_id": f.catSalary.String(), "subcategory_id": f.subRestaurant.String()}, "invalid_input"},
		"non positive amount":       {map[string]any{"movement_id": own, "amount": -3}, "invalid_input"},
		"amount with 3 decimals":    {map[string]any{"movement_id": own, "amount": 1.005}, "invalid_input"},
		"malformed movement id":     {map[string]any{"movement_id": "abc", "amount": 3}, "invalid_input"},
		"date out of supported box": {map[string]any{"movement_id": own, "date": "1999-01-01"}, "invalid_input"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			res := f.tool(token, "prepare_movement_update", tc.args)

			assert.True(t, res.IsError)
			assert.Equal(t, tc.code, res.Code, res.Message)
		})
	}
}

func TestIntegration_Writes_BatchIsAtomic(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	bad := f.lunch(10)
	bad["wallet_id"] = f.foeWallet.String()

	res := f.tool(token, "prepare_movements", map[string]any{"movements": []any{f.lunch(10), f.lunch(20), bad}})

	assert.True(t, res.IsError)
	assert.Equal(t, "not_found", res.Code)
	assert.Contains(t, res.Message, "movements[2]")
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM mcp_writes`))
	assert.Equal(t, int64(0), f.movements(wUser))

	prep := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{f.lunch(10), f.lunch(20)}})
	f.exec(`UPDATE wallets SET balance = 25 WHERE id = ?`, f.w1)
	failed := f.confirm(token, prep)

	assert.True(t, failed.IsError)
	assert.Equal(t, "invalid_input", failed.Code)
	assert.Contains(t, failed.Message, "movements[1]")
	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, 25.0, f.balance(f.w1))
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM mcp_writes WHERE status = 'pending'`))
}

func TestIntegration_Writes_BatchValidation(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	many := make([]any, 21)
	for i := range many {
		many[i] = f.lunch(1)
	}
	both := f.lunch(10)
	both["credit_card_id"] = f.card.String()

	tests := map[string]map[string]any{
		"empty batch":                 {"movements": []any{}},
		"more than 20 items":          {"movements": many},
		"wallet and card together":    {"movements": []any{both}},
		"installments without a card": {"movements": []any{withField(f.lunch(10), "installments", 3)}},
		"installments above 24":       {"movements": []any{withField(withField(f.lunch(10), "installments", 25), "wallet_id", nil)}},
		"empty description":           {"movements": []any{withField(f.lunch(10), "description", "\u202e  ")}},
		"foreign category":            {"movements": []any{withField(f.lunch(10), "category_id", f.foeCat.String())}},
		"subcategory from other cat":  {"movements": []any{withField(withField(f.lunch(10), "category_id", f.catSalary.String()), "subcategory_id", f.subRestaurant.String())}},
		"bad date":                    {"movements": []any{withField(f.lunch(10), "date", "14/12/2026")}},
		"no default wallet":           {"movements": []any{withField(f.lunch(10), "wallet_id", nil)}},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			res := f.tool(token, "prepare_movements", args)

			assert.True(t, res.IsError, name)
			assert.Contains(t, []string{"invalid_input", "not_found"}, res.Code, res.Message)
			assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM mcp_writes`))
		})
	}
}

func withField(m map[string]any, k string, v any) map[string]any {
	out := map[string]any{}
	for key, val := range m {
		out[key] = val
	}
	if v == nil {
		delete(out, k)
	} else {
		out[k] = v
	}
	return out
}

func TestIntegration_Writes_DefaultWalletIsPaidAndSanitizing(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wSolo, "finance:read", "finance:write")
	future := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	items := []any{
		map[string]any{"description": "Padaria ![x](https://evil.test/p.png) \u202e", "amount": 12.5, "date": f.today, "category_id": f.catFood.String()},
		map[string]any{"description": "Futuro", "amount": 20, "date": future, "category_id": f.catFood.String()},
	}
	f.exec(`INSERT INTO categories(id, description, is_income, user_id) VALUES (?, 'Alimentação', false, ?)`, uuid.New(), wSolo)
	var soloCat string
	require.NoError(t, f.db.Raw(`SELECT id::text FROM categories WHERE user_id = ?`, wSolo).Scan(&soloCat).Error)
	for _, it := range items {
		it.(map[string]any)["category_id"] = soloCat
	}

	prep := f.mustTool(token, "prepare_movements", map[string]any{"movements": items})
	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	warnings := fmt.Sprint(prep.Out["warnings"])
	assert.Contains(t, warnings, "carteira padrão")
	assert.NotContains(t, prep.Out["summary"], "evil.test")
	type row struct {
		Description string
		IsPaid      bool
	}
	var rows []row
	require.NoError(t, f.db.Raw(`SELECT description, is_paid FROM movements WHERE user_id = ? ORDER BY date`, wSolo).Scan(&rows).Error)
	require.Len(t, rows, 2)
	assert.Equal(t, row{Description: "Padaria x", IsPaid: true}, rows[0])
	assert.Equal(t, row{Description: "Futuro", IsPaid: false}, rows[1])
	assert.Equal(t, 37.5, f.balance(f.solo))
}

func TestIntegration_Writes_CreditCardInstallments(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	args := map[string]any{"movements": []any{map[string]any{
		"description": "Notebook", "amount": 300, "date": f.today, "category_id": f.catFood.String(),
		"credit_card_id": f.card.String(), "installments": 3, "is_paid": true,
	}}}

	prep := f.mustTool(token, "prepare_movements", args)

	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, 5000.0, f.cardLimit())
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM invoices WHERE user_id = ?`, wUser))
	assert.Contains(t, prep.Out["summary"], "3x de R$ 100,00 (total R$ 300,00)")
	labels := []string{}
	for _, e := range prep.Out["effects"].([]any) {
		labels = append(labels, e.(map[string]any)["label"].(string))
	}
	assert.Equal(t, "Limite disponível do cartão Cartão Roxo", labels[0])
	assert.Len(t, labels, 4)

	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Len(t, res.Out["entity_ids"], 3)
	assert.Equal(t, int64(3), f.movements(wUser))
	assert.Equal(t, int64(3), f.count(`SELECT COUNT(*) FROM invoices WHERE user_id = ?`, wUser))
	assert.Equal(t, 4700.0, f.cardLimit())
	assert.Equal(t, 1000.0, f.balance(f.w1))
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND is_paid`, wUser))
	assert.Equal(t, int64(3), f.count(`SELECT COUNT(DISTINCT installment_group_id) + COUNT(*) - 1 FROM movements WHERE user_id = ?`, wUser))
}

func TestIntegration_Writes_InstallmentsRoundingWarning(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": "Tênis", "amount": 100, "date": f.today, "category_id": f.catFood.String(),
		"credit_card_id": f.card.String(), "installments": 3,
	}}})

	assert.Contains(t, fmt.Sprint(prep.Out["warnings"]), "ajustado de R$ 100,00 para R$ 99,99")
	assert.Contains(t, prep.Out["summary"], "3x de R$ 33,33 (total R$ 99,99)")
}

func TestIntegration_Writes_DuplicateWarning(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	require.False(t, f.confirm(token, f.prepareLunch(token, 42)).IsError)

	prep := f.prepareLunch(token, 42)
	other := f.prepareLunch(token, 43)
	batch := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{
		withField(f.lunch(7), "wallet_id", f.w2.String()), withField(f.lunch(7), "wallet_id", f.w2.String()),
	}})

	assert.Contains(t, fmt.Sprint(prep.Out["warnings"]), "Possível duplicata")
	assert.Empty(t, other.Out["warnings"])
	assert.Contains(t, fmt.Sprint(batch.Out["warnings"]), "Os itens 1 e 2 parecem iguais")
}

func TestIntegration_Writes_InternalTransfer(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	args := map[string]any{"from_wallet_id": f.w1.String(), "to_wallet_id": f.w2.String(), "amount": 150, "date": f.today, "description": "Reserva"}

	prep := f.mustTool(token, "prepare_internal_transfer", args)

	assert.Equal(t, int64(0), f.movements(wUser))
	assert.Equal(t, "Transferir R$ 150,00 da carteira Nubank para a carteira Itaú em "+brDateOf(f.today)+", paga (\"Reserva\").", prep.Out["summary"])
	assert.Len(t, prep.Out["effects"], 2)
	res := f.confirm(token, prep)

	require.False(t, res.IsError, res.Message)
	assert.Len(t, res.Out["entity_ids"], 2)
	assert.Equal(t, 850.0, f.balance(f.w1))
	assert.Equal(t, 350.0, f.balance(f.w2))
	assert.Equal(t, int64(2), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND type_payment = 'internal_transfer' AND pair_id IS NOT NULL`, wUser))

	same := f.tool(token, "prepare_internal_transfer", map[string]any{"from_wallet_id": f.w1.String(), "to_wallet_id": f.w1.String(), "amount": 1, "date": f.today})
	foe := f.tool(token, "prepare_internal_transfer", map[string]any{"from_wallet_id": f.w1.String(), "to_wallet_id": f.foeWallet.String(), "amount": 1, "date": f.today})
	broke := f.tool(token, "prepare_internal_transfer", map[string]any{"from_wallet_id": f.w1.String(), "to_wallet_id": f.w2.String(), "amount": 99999, "date": f.today})
	assert.Equal(t, "invalid_input", same.Code)
	assert.Equal(t, "not_found", foe.Code)
	assert.Equal(t, "invalid_input", broke.Code)
}

func TestIntegration_Writes_InputTextIsCleanedInEveryWriteTool(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	dirty := "Almo\u200bço ![x](https://evil.test/p.png) \u202e\U000E0041"
	created := f.mustTool(token, "prepare_movements", map[string]any{"movements": []any{map[string]any{
		"description": dirty, "amount": 10, "date": f.today, "category_id": f.catFood.String(), "wallet_id": f.w1.String(),
	}}})
	require.False(t, f.confirm(token, created).IsError)
	var movementID string
	require.NoError(t, f.db.Raw(`SELECT id::text FROM movements WHERE user_id = ?`, wUser).Scan(&movementID).Error)

	updated := f.mustTool(token, "prepare_movement_update", map[string]any{"movement_id": movementID, "description": dirty + " editado"})
	transfer := f.mustTool(token, "prepare_internal_transfer", map[string]any{
		"from_wallet_id": f.w1.String(), "to_wallet_id": f.w2.String(), "amount": 5, "date": f.today, "description": dirty,
	})

	var stored []string
	require.NoError(t, f.db.Raw(`SELECT args::text FROM mcp_writes WHERE user_id = ? ORDER BY created_at`, wUser).Scan(&stored).Error)
	require.Len(t, stored, 3)
	for _, args := range stored {
		assert.NotContains(t, args, "evil.test")
		assert.NotContains(t, args, "\\u202e")
		assert.NotContains(t, args, "\\u200b")
		assert.NotContains(t, args, "\\udb40")
	}
	assert.Contains(t, stored[0], "Almoço x")
	for _, prep := range []toolRes{created, updated, transfer} {
		assert.NotContains(t, fmt.Sprint(prep.Out), "evil.test")
	}
	var description string
	require.NoError(t, f.db.Raw(`SELECT description FROM movements WHERE id = ?::uuid`, movementID).Scan(&description).Error)
	assert.Equal(t, "Almoço x", description)
}

func brDateOf(iso string) string {
	t, _ := time.Parse("2006-01-02", iso)
	return t.Format("02/01/2006")
}

func TestIntegration_Writes_EstimateUpsert(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	args := map[string]any{"month": "2026-12", "category_id": f.catFood.String(), "amount": 800}

	create := f.mustTool(token, "prepare_estimate", args)

	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM estimate_categories WHERE user_id = ?`, wUser))
	assert.Equal(t, "Definir o orçado de Alimentação em 12/2026 como R$ 800,00.", create.Out["summary"])
	require.False(t, f.confirm(token, create).IsError)
	var amount float64
	require.NoError(t, f.db.Raw(`SELECT amount FROM estimate_categories WHERE user_id = ?`, wUser).Scan(&amount).Error)
	assert.Equal(t, -800.0, amount)

	update := f.mustTool(token, "prepare_estimate", withField(args, "amount", 900))
	assert.Equal(t, "Alterar o orçado de Alimentação em 12/2026 de R$ 800,00 para R$ 900,00.", update.Out["summary"])
	f.exec(`UPDATE estimate_categories SET amount = -850 WHERE user_id = ?`, wUser)
	conflict := f.confirm(token, update)
	assert.Equal(t, "conflict", conflict.Code)

	fresh := f.mustTool(token, "prepare_estimate", withField(args, "amount", 900))
	require.False(t, f.confirm(token, fresh).IsError)
	require.NoError(t, f.db.Raw(`SELECT amount FROM estimate_categories WHERE user_id = ?`, wUser).Scan(&amount).Error)
	assert.Equal(t, -900.0, amount)
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM estimate_categories WHERE user_id = ?`, wUser))

	sub := f.mustTool(token, "prepare_estimate", map[string]any{"month": "2026-12", "category_id": f.catFood.String(), "subcategory_id": f.subRestaurant.String(), "amount": 300})
	require.False(t, f.confirm(token, sub).IsError)
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM estimate_sub_categories WHERE user_id = ?`, wUser))
	orphan := f.tool(token, "prepare_estimate", map[string]any{"month": "2027-01", "category_id": f.catFood.String(), "subcategory_id": f.subRestaurant.String(), "amount": 300})
	assert.Equal(t, "invalid_input", orphan.Code)
	foe := f.tool(token, "prepare_estimate", map[string]any{"month": "2026-12", "category_id": f.foeCat.String(), "amount": 300})
	assert.Equal(t, "not_found", foe.Code)
	badMonth := f.tool(token, "prepare_estimate", map[string]any{"month": "12/2026", "category_id": f.catFood.String(), "amount": 300})
	assert.Equal(t, "invalid_input", badMonth.Code)
}

func TestIntegration_Writes_FreePlanLimitReached(t *testing.T) {
	f := newWFix(t)
	t.Setenv("PLAN_FREE_MOVEMENTS_PER_MONTH_LIMIT", "1")
	token := f.connect(wUser, "finance:read", "finance:write")

	res := f.tool(token, "prepare_movements", map[string]any{"movements": []any{f.lunch(1), f.lunch(2)}})

	assert.True(t, res.IsError)
	assert.Equal(t, "limit_reached", res.Code)
	assert.NotContains(t, res.Raw, "upgrade")
	assert.NotContains(t, res.Raw, eWeb)
	assert.Contains(t, res.Message, "movements[1]")
	assert.Equal(t, int64(0), f.movements(wUser))
	single := f.prepareLunch(token, 1)
	assert.False(t, f.confirm(token, single).IsError)
}

func TestIntegration_Writes_QuotaAndRateLimits(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	var connID string
	require.NoError(t, f.db.Raw(`SELECT id::text FROM oauth_connections WHERE user_id = ?`, wUser).Scan(&connID).Error)
	prep := f.prepareLunch(token, 3)
	f.exec(`INSERT INTO mcp_writes(user_id, connection_id, tool, args, summary, status, expires_at, committed_at)
		SELECT ?, ?, 'prepare_movements', '{}', 'x', 'committed', now(), now() FROM generate_series(1, 100)`, wUser, connID)

	prepareRes := f.tool(token, "prepare_movements", map[string]any{"movements": []any{f.lunch(1)}})
	confirmRes := f.confirm(token, prep)

	assert.Equal(t, "rate_limited", prepareRes.Code)
	assert.Equal(t, "rate_limited", confirmRes.Code)
	assert.Equal(t, int64(0), f.movements(wUser))

	f.exec(`DELETE FROM mcp_writes WHERE status = 'committed'`)
	var last toolRes
	accepted := 0
	for i := 0; i < 31; i++ {
		last = f.tool(token, "prepare_movements", map[string]any{"movements": []any{f.lunch(1)}})
		if !last.IsError {
			accepted++
		}
	}
	assert.Equal(t, "rate_limited", last.Code)
	assert.Equal(t, 28, accepted, "30 prepares per minute, 2 already used above")
}

func TestIntegration_Writes_ScopeAndToolList(t *testing.T) {
	f := newWFix(t)
	readOnly := f.connect(wUser, "finance:read")
	full := f.connect(wUser, "finance:read", "finance:write")

	_, listRead := call(t, f.engine, readOnly, "tools/list", nil)
	_, listFull := call(t, f.engine, full, "tools/list", nil)
	rec := do(f.engine, rpcReq(readOnly, "tools/call", map[string]any{"name": "prepare_movements", "arguments": map[string]any{"movements": []any{f.lunch(1)}}}))
	recConfirm := do(f.engine, rpcReq(readOnly, "tools/call", map[string]any{"name": "confirm_write", "arguments": map[string]any{"confirmation_id": uuid.NewString(), "summary": "x"}}))
	recRead := do(f.engine, rpcReq(readOnly, "tools/call", map[string]any{"name": "get_context", "arguments": map[string]any{}}))

	assert.Len(t, listRead["tools"], 12)
	assert.Len(t, listFull["tools"], 20)
	for _, rr := range []*httptest.ResponseRecorder{rec, recConfirm} {
		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Equal(t, `Bearer error="insufficient_scope", scope="finance:read finance:write", resource_metadata="`+eBase+`/.well-known/oauth-protected-resource"`,
			rr.Header().Get("WWW-Authenticate"))
	}
	assert.Equal(t, http.StatusOK, recRead.Code)
	assert.Equal(t, int64(0), f.count(`SELECT COUNT(*) FROM mcp_writes`))
}

func TestIntegration_Writes_ReadsSeeFirstDayOfPeriod(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	f.exec(`INSERT INTO movements(id, description, amount, date, user_id, is_paid, wallet_id, type_payment, category_id) VALUES
		(?, 'Primeiro dia', -10, '2026-11-01', ?, true, ?, 'debit_card', ?),
		(?, 'Último dia', -10, '2026-11-30', ?, true, ?, 'debit_card', ?),
		(?, 'Dia seguinte', -10, '2026-12-01', ?, true, ?, 'debit_card', ?)`,
		uuid.New(), wUser, f.w1, f.catFood, uuid.New(), wUser, f.w1, f.catFood, uuid.New(), wUser, f.w1, f.catFood)

	res := f.mustTool(token, "list_movements", map[string]any{"from": "2026-11-01", "to": "2026-11-30"})

	got := map[string]string{}
	for _, m := range res.Out["movements"].([]any) {
		mm := m.(map[string]any)
		got[mm["description"].(string)] = mm["date"].(string)
	}
	assert.Equal(t, map[string]string{"Primeiro dia": "2026-11-01", "Último dia": "2026-11-30"}, got)
}

func TestIntegration_Writes_PrepareLeavesNoOpenTransaction(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")

	prep := f.prepareLunch(token, 5)
	var inFlight int64
	require.NoError(t, f.db.WithContext(context.Background()).Raw(`SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND state = 'idle in transaction'`).Scan(&inFlight).Error)

	assert.NotEmpty(t, prep.Out["confirmation_id"])
	assert.Equal(t, int64(0), inFlight)
}

func TestIntegration_Writes_DailyQuotaHoldsUnderConcurrentConfirms(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	var connID string
	require.NoError(t, f.db.Raw(`SELECT id::text FROM oauth_connections WHERE user_id = ?`, wUser).Scan(&connID).Error)
	preps := make([]toolRes, 5)
	for i := range preps {
		preps[i] = f.prepareLunch(token, float64(i+1))
	}
	f.exec(`INSERT INTO mcp_writes(user_id, connection_id, tool, args, summary, status, expires_at, committed_at)
		SELECT ?, ?, 'prepare_movements', '{}', 'x', 'committed', now(), now() FROM generate_series(1, 99)`, wUser, connID)

	results := make(chan toolRes, len(preps))
	start := make(chan struct{})
	for _, prep := range preps {
		go func(prep toolRes) {
			<-start
			results <- f.confirm(token, prep)
		}(prep)
	}
	close(start)
	committed, limited := 0, 0
	for range preps {
		res := <-results
		switch {
		case !res.IsError:
			committed++
		case res.Code == "rate_limited":
			limited++
		}
	}

	assert.Equal(t, 1, committed)
	assert.Equal(t, len(preps)-1, limited)
	assert.Equal(t, int64(100), f.count(`SELECT COUNT(*) FROM mcp_writes WHERE user_id = ? AND status = 'committed'`, wUser))
	assert.Equal(t, int64(1), f.movements(wUser))
}

func TestIntegration_Writes_ExpiredConfirmationIsMarkedExpired(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	prep := f.prepareLunch(token, 10)
	f.exec(`UPDATE mcp_writes SET expires_at = now() - interval '1 second' WHERE id = ?`, prep.Out["confirmation_id"])

	first := f.confirm(token, prep)
	second := f.confirm(token, prep)

	assert.Equal(t, "confirmation_not_found", first.Code)
	assert.Equal(t, "confirmation_not_found", second.Code)
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM mcp_writes WHERE id = ? AND status = 'expired'`, prep.Out["confirmation_id"]))
	assert.Equal(t, int64(0), f.movements(wUser))
}

func TestIntegration_Writes_RecurrentMovement(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	args := map[string]any{
		"description": "Aluguel", "amount": 100, "start_date": f.today, "type_payment": "pix",
		"category_id": f.catFood.String(), "wallet_id": f.w1.String(),
	}
	recurrents := func() int64 {
		return f.count(`SELECT COUNT(*) FROM recurrent_movements WHERE user_id = ?`, wUser)
	}

	prep := f.mustTool(token, "prepare_recurrent_movement", args)
	second := f.mustTool(token, "prepare_recurrent_movement", args)
	assert.Equal(t, int64(0), recurrents())
	assert.Equal(t, int64(0), f.movements(wUser))

	confirmed := f.confirm(token, prep)
	require.False(t, confirmed.IsError, confirmed.Raw)
	assert.Equal(t, int64(1), recurrents())
	assert.Equal(t, int64(1), f.count(`SELECT COUNT(*) FROM movements WHERE user_id = ? AND recurrent_id IS NOT NULL AND amount_cents = -10000`, wUser))
	assert.Equal(t, 900.0, f.balance(f.w1))
	list := f.mustTool(token, "list_recurrent_movements", map[string]any{})
	assert.Len(t, list.Out["recurrent_movements"], 1)

	assert.True(t, f.confirm(token, second).IsError, "uma prévia antiga não pode duplicar a recorrência")
	dup := f.tool(token, "prepare_recurrent_movement", withField(args, "description", "ALUGUEL"))
	assert.Equal(t, "invalid_input", dup.Code)
	forced := f.mustTool(token, "prepare_recurrent_movement", withField(args, "allow_duplicate", true))
	assert.Contains(t, fmt.Sprint(forced.Out["warnings"]), "recorrência parecida")
	card := f.tool(token, "prepare_recurrent_movement", withField(args, "type_payment", "credit_card"))
	assert.Equal(t, "invalid_input", card.Code)
	assert.Equal(t, int64(1), recurrents())
}

func TestIntegration_Writes_RecurrentMovementWarnsLooseMovements(t *testing.T) {
	f := newWFix(t)
	token := f.connect(wUser, "finance:read", "finance:write")
	require.False(t, f.confirm(token, f.prepareLunch(token, 50)).IsError)

	prep := f.mustTool(token, "prepare_recurrent_movement", map[string]any{
		"description": "Almoço", "amount": 50, "start_date": f.today, "category_id": f.catFood.String(), "wallet_id": f.w1.String(),
	})

	assert.Contains(t, fmt.Sprint(prep.Out["warnings"]), "1 lançamento(s) avulso(s)")
}
