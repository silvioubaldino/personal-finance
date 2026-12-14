package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/infrastructure/repository"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
)

// Dependências das tools: interfaces estreitas sobre os usecases/repositórios existentes.
// O MCP é mais um cliente do domínio (AYD-008, "Princípio"): nenhuma regra de negócio própria.
type (
	WalletReader interface {
		FindAll(ctx context.Context) ([]domain.Wallet, error)
	}
	CategoryReader interface {
		FindAll(ctx context.Context) ([]domain.Category, error)
	}
	CreditCardReader interface {
		FindWithOpenInvoices(ctx context.Context) ([]domain.CreditCardWithOpenInvoices, error)
	}
	MovementReader interface {
		FindByPeriod(ctx context.Context, period domain.Period) (domain.PeriodData, error)
	}
	MovementGetter interface {
		FindByID(ctx context.Context, id uuid.UUID) (domain.Movement, error)
	}
	InvoiceReader interface {
		FindDetailedInvoicesByPeriod(ctx context.Context, period domain.Period) ([]domain.DetailedInvoice, error)
		FindByID(ctx context.Context, id uuid.UUID) (domain.Invoice, error)
	}
	SummaryReader interface {
		CalculateSummary(ctx context.Context, period domain.Period) (domain.DashboardSummary, error)
	}
	EstimateReader interface {
		FindSummary(ctx context.Context, month int, year int) (domain.EstimateSummary, error)
	}
	RecurrentReader interface {
		FindAllByUserID(ctx context.Context) ([]domain.RecurrentMovement, error)
	}
	LimitsReader interface {
		GetLimits(ctx context.Context) (usecase.LimitsResponse, error)
	}
)

// Deps agrupa o que as tools de leitura usam. WebAppURL monta os app_url.
type Deps struct {
	WebAppURL   string
	Wallets     WalletReader
	Categories  CategoryReader
	CreditCards CreditCardReader
	Movements   MovementReader
	Movement    MovementGetter
	Invoices    InvoiceReader
	Summary     SummaryReader
	Estimates   EstimateReader
	Recurrents  RecurrentReader
	Limits      LimitsReader
	Now         func() time.Time
}

const (
	defaultLimit  = 50
	maxLimit      = 200
	maxPeriodDays = 731 // 24 meses
	dateLayout    = "2006-01-02"
)

var saoPaulo = mustLoadLocation("America/Sao_Paulo")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.FixedZone("BRT", -3*60*60)
	}
	return loc
}

// ToolError é um erro de negócio da tool (AYD-008 §2): vira isError=true com error.code.
type ToolError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	UpgradeURL string `json:"upgrade_url,omitempty"`
}

func (e *ToolError) Error() string {
	b, _ := json.Marshal(map[string]any{"error": e})
	return string(b)
}

func invalidInput(msg string) error { return &ToolError{Code: "invalid_input", Message: msg} }

// notFound não distingue entidade inexistente de entidade de outro usuário.
func notFound() error { return &ToolError{Code: "not_found", Message: "não encontrado"} }

// mapErr traduz erros do domínio em erros de tool; o resto sobe como falha genérica.
func mapErr(err error) error {
	var te *ToolError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &te):
		return err
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, repository.ErrMovementNotFound),
		errors.Is(err, repository.ErrInvoiceNotFound):
		return notFound()
	case errors.Is(err, domain.ErrInvalidInput):
		return invalidInput("entrada inválida")
	default:
		return &ToolError{Code: "internal_error", Message: "falha ao consultar o Personal Finance; tente de novo"}
	}
}

func parseDate(field, s string) (time.Time, error) {
	t, err := time.ParseInLocation(dateLayout, s, saoPaulo)
	if err != nil {
		return time.Time{}, invalidInput(field + " deve ser YYYY-MM-DD")
	}
	return t, nil
}

// periodOf valida from/to (inclusivos, fuso de São Paulo, ≤ 24 meses).
func periodOf(from, to string) (domain.Period, error) {
	f, err := parseDate("from", from)
	if err != nil {
		return domain.Period{}, err
	}
	t, err := parseDate("to", to)
	if err != nil {
		return domain.Period{}, err
	}
	if t.Before(f) {
		return domain.Period{}, invalidInput("to deve ser igual ou posterior a from")
	}
	if t.Sub(f) > maxPeriodDays*24*time.Hour {
		return domain.Period{}, invalidInput("período máximo de 24 meses")
	}
	return domain.Period{From: f, To: t.Add(24*time.Hour - time.Nanosecond)}, nil
}

func parseID(field, s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, invalidInput(field + " deve ser um UUID")
	}
	return id, nil
}

func parseOptionalID(field, s string) (*uuid.UUID, error) {
	if s == "" {
		return nil, nil
	}
	id, err := parseID(field, s)
	return &id, err
}

// page aplica limit/cursor (cursor = offset opaco em decimal).
func page(total int, limit int, cursor string) (start, end int, next string, err error) {
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return 0, 0, "", invalidInput(fmt.Sprintf("limit deve estar entre 1 e %d", maxLimit))
	}
	if cursor != "" {
		start, err = strconv.Atoi(cursor)
		if err != nil || start < 0 {
			return 0, 0, "", invalidInput("cursor inválido")
		}
	}
	if start > total {
		start = total
	}
	end = min(start+limit, total)
	if end < total {
		next = strconv.Itoa(end)
	}
	return start, end, next, nil
}

func dateStr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.In(saoPaulo).Format(dateLayout)
}

func idStr(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func money(v float64) float64 { return math.Round(v*100) / 100 }

func brl(v float64) string {
	neg := v < 0
	cents := int64(math.Round(math.Abs(v) * 100))
	intPart := strconv.FormatInt(cents/100, 10)
	for i := len(intPart) - 3; i > 0; i -= 3 {
		intPart = intPart[:i] + "." + intPart[i:]
	}
	s := fmt.Sprintf("R$ %s,%02d", intPart, cents%100)
	if neg {
		s = "-" + s
	}
	return s
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now().In(saoPaulo)
	}
	return time.Now().In(saoPaulo)
}

func (d Deps) appURL(path string) string { return d.WebAppURL + path }
