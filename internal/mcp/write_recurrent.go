package mcp

import (
	"context"
	"fmt"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"

	"github.com/google/uuid"
)

type PrepareRecurrentMovementIn struct {
	Description    string  `json:"description" jsonschema:"texto livre até 200 caracteres (dado do usuário)"`
	Amount         float64 `json:"amount" jsonschema:"valor mensal positivo em BRL com até 2 casas; o sentido vem da categoria"`
	StartDate      string  `json:"start_date" jsonschema:"data da primeira ocorrência, YYYY-MM-DD; repete todo mês nesse dia"`
	CategoryID     string  `json:"category_id" jsonschema:"UUID de list_categories"`
	SubcategoryID  string  `json:"subcategory_id,omitempty" jsonschema:"UUID da subcategoria, que deve pertencer à categoria"`
	WalletID       string  `json:"wallet_id,omitempty" jsonschema:"UUID de list_wallets; sem wallet_id usa a carteira padrão"`
	TypePayment    string  `json:"type_payment,omitempty" jsonschema:"pix, debit_card (padrão), money, ted ou doc"`
	IsPaid         *bool   `json:"is_paid,omitempty" jsonschema:"só da primeira ocorrência; padrão: true se a data é hoje ou passada, false se futura"`
	AllowDuplicate bool    `json:"allow_duplicate,omitempty" jsonschema:"true só se o usuário pediu outra recorrência mesmo já existindo uma igual"`
}

type recurrentArg struct {
	Movement       movementArg        `json:"movement"`
	TypePayment    domain.TypePayment `json:"type_payment"`
	AllowDuplicate bool               `json:"allow_duplicate,omitempty"`
}

var recurrentTypePayments = map[domain.TypePayment]string{
	domain.TypePaymentPix:   "Pix",
	domain.TypePaymentDebit: "Débito",
	domain.TypePaymentMoney: "Dinheiro",
	domain.TypePaymentTED:   "TED",
	domain.TypePaymentDOC:   "DOC",
}

func (e *writeEnv) normalizeRecurrent(ctx context.Context, in PrepareRecurrentMovementIn) (recurrentArg, error) {
	typePayment := domain.TypePayment(in.TypePayment)
	if typePayment == "" {
		typePayment = domain.TypePaymentDebit
	}
	if _, ok := recurrentTypePayments[typePayment]; !ok {
		return recurrentArg{}, invalidInput("type_payment deve ser pix, debit_card, money, ted ou doc; recorrência no cartão de crédito não existe no app")
	}
	if _, err := parseWriteDate("start_date", in.StartDate); err != nil {
		return recurrentArg{}, err
	}
	mv, err := e.normalizeMovement(ctx, e.lookups(), MovementInput{
		Description: in.Description, Amount: in.Amount, Date: in.StartDate, CategoryID: in.CategoryID,
		SubcategoryID: in.SubcategoryID, WalletID: in.WalletID, IsPaid: in.IsPaid,
	})
	if err != nil {
		return recurrentArg{}, err
	}
	return recurrentArg{Movement: mv, TypePayment: typePayment, AllowDuplicate: in.AllowDuplicate}, nil
}

type recurrentMatch struct {
	Description string      `gorm:"column:description"`
	Amount      money.Cents `gorm:"column:amount_cents"`
	Date        string      `gorm:"column:date"`
}

// findSimilarRecurrents devolve as recorrências ainda ativas com a mesma descrição; as de mesmo valor vêm primeiro.
func (e *writeEnv) findSimilarRecurrents(ctx context.Context, a movementArg) ([]recurrentMatch, error) {
	var rows []recurrentMatch
	err := e.svc.Tx.WithContext(ctx).Raw(`
		SELECT description, amount_cents, initial_date::date::text AS date FROM recurrent_movements
		WHERE user_id = ? AND lower(btrim(description)) = lower(?)
		  AND (end_date IS NULL OR end_date >= ?::date)
		ORDER BY ABS(amount_cents) <> ?, initial_date LIMIT 1`,
		e.userID, a.Description, a.Date, int64(money.FromFloat(a.Amount).Abs())).Scan(&rows).Error
	if err != nil {
		return nil, e.fail(err)
	}
	return rows, nil
}

// findLooseMovements devolve os lançamentos avulsos equivalentes do mês inicial em diante.
func (e *writeEnv) findLooseMovements(ctx context.Context, a movementArg) (int64, string, error) {
	var row struct {
		Total int64  `gorm:"column:total"`
		First string `gorm:"column:first"`
	}
	err := e.svc.Tx.WithContext(ctx).Raw(`
		SELECT COUNT(*) AS total, COALESCE(MIN(date)::date::text, '') AS first FROM movements
		WHERE user_id = ? AND recurrent_id IS NULL AND lower(btrim(description)) = lower(?)
		  AND ABS(amount_cents) = ? AND date >= date_trunc('month', ?::date)`,
		e.userID, a.Description, int64(money.FromFloat(a.Amount).Abs()), a.Date).Scan(&row).Error
	if err != nil {
		return 0, "", e.fail(err)
	}
	return row.Total, row.First, nil
}

func (e *writeEnv) recurrentWarnings(ctx context.Context, a recurrentArg, walletName string) ([]string, error) {
	mv := a.Movement
	warnings := []string{}
	if mv.WalletDefaulted {
		warnings = append(warnings, fmt.Sprintf("Carteira não informada: usei a carteira padrão (%s).", walletName))
	}

	similar, err := e.findSimilarRecurrents(ctx, mv)
	if err != nil {
		return nil, err
	}
	if len(similar) > 0 {
		s := similar[0]
		existing := fmt.Sprintf("\"%s\" de %s por mês desde %s",
			Sanitize(s.Description, MaxDescription), brl(s.Amount.Abs().Float()), brDate(s.Date))
		if s.Amount.Abs() == money.FromFloat(mv.Amount).Abs() && !a.AllowDuplicate {
			return nil, invalidInput("já existe a recorrência " + existing +
				"; nada foi preparado. Só use allow_duplicate=true se o usuário quiser outra igual")
		}
		warnings = append(warnings, "Já existe uma recorrência parecida: "+existing+".")
	}

	total, first, err := e.findLooseMovements(ctx, mv)
	if err != nil {
		return nil, err
	}
	if total > 0 {
		warnings = append(warnings, fmt.Sprintf("Há %d lançamento(s) avulso(s) de \"%s\" com o mesmo valor a partir de %s; "+
			"a recorrência pode duplicá-los. Revise no app.", total, mv.Description, brDate(first)))
	}

	if mv.Date[:7] < e.today()[:7] {
		warnings = append(warnings, "A data inicial é de um mês anterior: a recorrência também aparece como pendente nos meses já passados.")
	}
	if mv.Date[8:] > "28" {
		warnings = append(warnings, "O dia "+mv.Date[8:]+" não existe em todos os meses; confira a data nos meses mais curtos.")
	}
	return warnings, nil
}

func (e *writeEnv) runRecurrent(ctx context.Context, a recurrentArg) (*outcome, error) {
	lk := e.lookups()
	tr := e.tracker(lk)
	arg := a.Movement

	cat, err := lk.category(ctx, arg.CategoryID)
	if err != nil {
		return nil, err
	}
	wallet, err := lk.wallet(ctx, *arg.WalletID)
	if err != nil {
		return nil, err
	}
	if err := tr.watchWallet(ctx, *arg.WalletID); err != nil {
		return nil, err
	}
	walletName := Sanitize(wallet.Description, MaxDescription)
	sub := lk.subcategoryName(ctx, arg.SubcategoryID)

	warnings, err := e.recurrentWarnings(ctx, a, walletName)
	if err != nil {
		return nil, err
	}

	mv, err := e.buildMovement(createItem{arg: arg, cat: cat, per: money.FromFloat(arg.Amount)})
	if err != nil {
		return nil, err
	}
	mv.TypePayment = a.TypePayment
	mv.IsRecurrent = true
	created, err := e.svc.Movement.Add(ctx, mv)
	if err != nil {
		return nil, e.fail(err)
	}

	effects, err := tr.effects(ctx, nil)
	if err != nil {
		return nil, err
	}

	category := Sanitize(cat.Description, MaxDescription)
	summary := fmt.Sprintf("Criar %s recorrente mensal de %s \"%s\" (%s) a partir de %s, na carteira %s, %s, primeira ocorrência %s.",
		kindWord(cat.IsIncome), brl(arg.Amount), arg.Description, categoryLabel(category, sub), brDate(arg.Date),
		walletName, recurrentTypePayments[a.TypePayment], paidWord(arg.IsPaid))

	changes := []Change{
		createdChange("Tipo", kindLabel(cat.IsIncome)),
		createdChange("Descrição", arg.Description),
		createdChange("Valor mensal", brl(arg.Amount)),
		createdChange("Data inicial", brDate(arg.Date)),
		createdChange("Categoria", category),
	}
	if sub != "" {
		changes = append(changes, createdChange("Subcategoria", sub))
	}
	changes = append(changes,
		createdChange("Carteira", walletName),
		createdChange("Forma de pagamento", recurrentTypePayments[a.TypePayment]),
		createdChange("Situação da primeira ocorrência", paidLabel(arg.IsPaid)),
		createdChange("Repetição", fmt.Sprintf("Todo dia %s, sem data final", dayOf(arg.Date))),
	)

	var ids []uuid.UUID
	if created.ID != nil {
		ids = []uuid.UUID{*created.ID}
	}
	return &outcome{
		Summary:   summary,
		Changes:   changes,
		Effects:   effects,
		Warnings:  warnings,
		After:     []movementSnap{snapOf(created)},
		EntityIDs: ids,
		AppURL:    e.d.appURL("/dashboard"),
	}, nil
}

func dayOf(iso string) string {
	t, err := time.Parse(dateLayout, iso)
	if err != nil {
		return iso
	}
	return fmt.Sprintf("%d", t.Day())
}
