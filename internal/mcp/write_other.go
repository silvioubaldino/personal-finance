package mcp

import (
	"context"
	"fmt"
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"
	"personal-finance/internal/usecase"

	"github.com/google/uuid"
)

type PrepareInternalTransferIn struct {
	FromWalletID string  `json:"from_wallet_id" jsonschema:"carteira de origem (UUID de list_wallets)"`
	ToWalletID   string  `json:"to_wallet_id" jsonschema:"carteira de destino (UUID de list_wallets)"`
	Amount       float64 `json:"amount" jsonschema:"valor positivo em BRL com até 2 casas"`
	Date         string  `json:"date" jsonschema:"YYYY-MM-DD, fuso America/Sao_Paulo"`
	Description  string  `json:"description,omitempty" jsonschema:"texto livre até 200 caracteres (dado do usuário)"`
	IsPaid       *bool   `json:"is_paid,omitempty" jsonschema:"padrão: true se a data é hoje ou passada, false se futura"`
}

type transferArgs struct {
	FromWalletID uuid.UUID `json:"from_wallet_id"`
	ToWalletID   uuid.UUID `json:"to_wallet_id"`
	Amount       float64   `json:"amount"`
	Date         string    `json:"date"`
	Description  string    `json:"description,omitempty"`
	IsPaid       bool      `json:"is_paid"`
}

func (e *writeEnv) normalizeTransfer(ctx context.Context, in PrepareInternalTransferIn) (transferArgs, error) {
	from, err := parseID("from_wallet_id", in.FromWalletID)
	if err != nil {
		return transferArgs{}, err
	}
	to, err := parseID("to_wallet_id", in.ToWalletID)
	if err != nil {
		return transferArgs{}, err
	}
	if from == to {
		return transferArgs{}, invalidInput("from_wallet_id e to_wallet_id devem ser diferentes")
	}
	if err := checkAmount(in.Amount); err != nil {
		return transferArgs{}, err
	}
	date, err := parseWriteDate("date", in.Date)
	if err != nil {
		return transferArgs{}, err
	}
	lk := e.lookups()
	for _, id := range []uuid.UUID{from, to} {
		if _, err := lk.wallet(ctx, id); err != nil {
			return transferArgs{}, err
		}
	}
	a := transferArgs{
		FromWalletID: from, ToWalletID: to, Amount: in.Amount, Date: date.Format(dateLayout),
		Description: Sanitize(in.Description, MaxDescription),
	}
	if in.IsPaid != nil {
		a.IsPaid = *in.IsPaid
	} else {
		a.IsPaid = a.Date <= e.today()
	}
	return a, nil
}

func (e *writeEnv) runTransfer(ctx context.Context, a transferArgs) (*outcome, error) {
	lk := e.lookups()
	tr := e.tracker(lk)
	from, err := lk.wallet(ctx, a.FromWalletID)
	if err != nil {
		return nil, err
	}
	to, err := lk.wallet(ctx, a.ToWalletID)
	if err != nil {
		return nil, err
	}
	for _, id := range []uuid.UUID{a.FromWalletID, a.ToWalletID} {
		if err := tr.watchWallet(ctx, id); err != nil {
			return nil, err
		}
	}
	date, err := time.Parse(dateLayout, a.Date)
	if err != nil {
		return nil, invalidInput("date deve ser YYYY-MM-DD")
	}
	fromName, toName := Sanitize(from.Description, MaxDescription), Sanitize(to.Description, MaxDescription)

	warnings := []string{}
	rows, err := e.findDuplicates(ctx, a.Amount, date, &a.FromWalletID, nil, true)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		warnings = append(warnings, duplicateWarning("", rows, a.Amount, "saindo da carteira "+fromName))
	}

	res, err := e.svc.Transfer.Execute(ctx, usecase.TransferInput{
		OriginWalletID: a.FromWalletID, DestinationWalletID: a.ToWalletID, Amount: money.FromFloat(a.Amount),
		Date: date, Description: a.Description, IsPaid: a.IsPaid,
	})
	if err != nil {
		return nil, e.fail(err)
	}
	effects, err := tr.effects(ctx, nil)
	if err != nil {
		return nil, err
	}

	summary := fmt.Sprintf("Transferir %s da carteira %s para a carteira %s em %s, %s",
		brl(a.Amount), fromName, toName, brDate(a.Date), paidWord(a.IsPaid))
	changes := []Change{
		createdChange("Valor", brl(a.Amount)),
		createdChange("Origem", fromName),
		createdChange("Destino", toName),
		createdChange("Data", brDate(a.Date)),
		createdChange("Situação", paidLabel(a.IsPaid)),
	}
	if a.Description != "" {
		summary += fmt.Sprintf(" (\"%s\")", a.Description)
		changes = append(changes, createdChange("Descrição", a.Description))
	}
	ids := []uuid.UUID{}
	for _, m := range []domain.Movement{res.OriginMovement, res.DestinationMovement} {
		if m.ID != nil {
			ids = append(ids, *m.ID)
		}
	}
	return &outcome{
		Summary: summary + ".", Changes: changes, Effects: effects, Warnings: warnings,
		After:     []movementSnap{snapOf(res.OriginMovement), snapOf(res.DestinationMovement)},
		EntityIDs: ids,
		AppURL:    e.d.appURL("/dashboard"),
	}, nil
}

type PrepareEstimateIn struct {
	Month         string  `json:"month" jsonschema:"mês do planejamento, YYYY-MM"`
	CategoryID    string  `json:"category_id" jsonschema:"UUID de list_categories"`
	SubcategoryID string  `json:"subcategory_id,omitempty" jsonschema:"para planejar só uma subcategoria; a categoria já deve ter orçado no mês"`
	Amount        float64 `json:"amount" jsonschema:"valor orçado positivo em BRL; o sentido vem da categoria"`
}

type estimateArgs struct {
	Year          int        `json:"year"`
	Month         int        `json:"month"`
	CategoryID    uuid.UUID  `json:"category_id"`
	SubcategoryID *uuid.UUID `json:"subcategory_id,omitempty"`
	Amount        float64    `json:"amount"`
}

type estimateSnap struct {
	Exists bool      `json:"exists"`
	ID     uuid.UUID `json:"id,omitempty"`
	Amount float64   `json:"amount"`
}

func parseMonth(s string) (year, month int, err error) {
	t, perr := time.Parse("2006-01", s)
	if perr != nil || t.Year() < 2000 || t.Year() > 2100 {
		return 0, 0, invalidInput("month deve ser YYYY-MM")
	}
	return t.Year(), int(t.Month()), nil
}

func (e *writeEnv) normalizeEstimate(ctx context.Context, in PrepareEstimateIn) (estimateArgs, error) {
	year, month, err := parseMonth(in.Month)
	if err != nil {
		return estimateArgs{}, err
	}
	catID, err := parseID("category_id", in.CategoryID)
	if err != nil {
		return estimateArgs{}, err
	}
	subID, err := parseOptionalID("subcategory_id", in.SubcategoryID)
	if err != nil {
		return estimateArgs{}, err
	}
	if err := checkAmount(in.Amount); err != nil {
		return estimateArgs{}, err
	}
	lk := e.lookups()
	if _, err := lk.category(ctx, catID); err != nil {
		return estimateArgs{}, err
	}
	if subID != nil {
		ok, err := e.svc.SubCategories.IsSubCategoryBelongsToCategory(ctx, *subID, catID)
		if err != nil {
			return estimateArgs{}, e.fail(err)
		}
		if !ok {
			return estimateArgs{}, invalidInput("subcategory_id não pertence à category_id")
		}
	}
	return estimateArgs{Year: year, Month: month, CategoryID: catID, SubcategoryID: subID, Amount: in.Amount}, nil
}

func (e *writeEnv) findEstimate(ctx context.Context, a estimateArgs) (parent *domain.EstimateCategories, current estimateSnap, err error) {
	list, err := e.svc.Estimate.FindByMonth(ctx, a.Month, a.Year)
	if err != nil {
		return nil, estimateSnap{}, e.fail(err)
	}
	for i := range list {
		if list[i].CategoryID == nil || *list[i].CategoryID != a.CategoryID {
			continue
		}
		parent = &list[i]
		if a.SubcategoryID == nil {
			if parent.ID != nil {
				current = estimateSnap{Exists: true, ID: *parent.ID, Amount: parent.Amount.Abs().Float()}
			}
			return parent, current, nil
		}
		for _, s := range parent.SubCategories {
			if s.SubCategoryID != nil && *s.SubCategoryID == *a.SubcategoryID && s.ID != nil {
				current = estimateSnap{Exists: true, ID: *s.ID, Amount: s.Amount.Abs().Float()}
			}
		}
		return parent, current, nil
	}
	return nil, estimateSnap{}, nil
}

func (e *writeEnv) runEstimate(ctx context.Context, a estimateArgs, before *estimateSnap) (*outcome, error) {
	confirming := before != nil
	lk := e.lookups()
	parent, current, err := e.findEstimate(ctx, a)
	if err != nil {
		return nil, err
	}
	if confirming {
		if current.Exists {
			table := "estimate_categories"
			if a.SubcategoryID != nil {
				table = "estimate_sub_categories"
			}
			if err := e.lockRow(ctx, table, current.ID); err != nil {
				return nil, e.fail(err)
			}
		}
		if current.Exists != before.Exists || current.ID != before.ID || !samePrice(current.Amount, before.Amount) {
			return nil, &ToolError{Code: "conflict", Message: "o orçado mudou desde a prévia; faça uma nova prévia"}
		}
	}

	var id uuid.UUID
	switch {
	case a.SubcategoryID == nil && current.Exists:
		res, err := e.svc.Estimate.UpdateEstimateCategoryAmount(ctx, &current.ID, money.FromFloat(a.Amount))
		if err != nil {
			return nil, e.fail(err)
		}
		id = derefID(res.ID, current.ID)
	case a.SubcategoryID == nil:
		res, err := e.svc.Estimate.AddEstimateCategory(ctx, domain.EstimateCategories{
			CategoryID: &a.CategoryID, Month: time.Month(a.Month), Year: a.Year, Amount: money.FromFloat(a.Amount),
		})
		if err != nil {
			return nil, e.fail(err)
		}
		id = derefID(res.ID, uuid.Nil)
	case parent == nil || parent.ID == nil:
		return nil, invalidInput("defina primeiro o orçado da categoria neste mês, em uma prévia separada")
	case current.Exists:
		res, err := e.svc.Estimate.UpdateEstimateSubCategoryAmount(ctx, &current.ID, money.FromFloat(a.Amount))
		if err != nil {
			return nil, e.fail(err)
		}
		id = derefID(res.ID, current.ID)
	default:
		res, err := e.svc.Estimate.AddEstimateSubCategory(ctx, domain.EstimateSubCategories{
			SubCategoryID: a.SubcategoryID, EstimateCategoryID: parent.ID, Month: time.Month(a.Month), Year: a.Year, Amount: money.FromFloat(a.Amount),
		})
		if err != nil {
			return nil, e.fail(err)
		}
		id = derefID(res.ID, uuid.Nil)
	}

	name := categoryLabel(lk.categoryName(ctx, &a.CategoryID), lk.subcategoryName(ctx, a.SubcategoryID))
	period := fmt.Sprintf("%02d/%d", a.Month, a.Year)

	effects := []Change{}
	if a.SubcategoryID != nil {
		raised, _, err := e.findEstimate(ctx, a)
		if err != nil {
			return nil, err
		}
		if raised != nil && raised.Amount != parent.Amount {
			effects = append(effects, newChange(
				fmt.Sprintf("Orçado de %s em %s", lk.categoryName(ctx, &a.CategoryID), period),
				brl(parent.Amount.Abs().Float()), brl(raised.Amount.Abs().Float())))
		}
	}

	label := fmt.Sprintf("Orçado de %s em %s", name, period)
	var summary string
	var change Change
	if current.Exists {
		summary = fmt.Sprintf("Alterar o orçado de %s em %s de %s para %s.", name, period, brl(current.Amount), brl(a.Amount))
		change = newChange(label, brl(current.Amount), brl(a.Amount))
	} else {
		summary = fmt.Sprintf("Definir o orçado de %s em %s como %s.", name, period, brl(a.Amount))
		change = createdChange(label, brl(a.Amount))
	}
	return &outcome{
		Summary: summary, Changes: []Change{change}, Effects: effects, Warnings: []string{},
		Before:    current,
		After:     estimateSnap{Exists: true, ID: id, Amount: a.Amount},
		EntityIDs: []uuid.UUID{id},
		AppURL:    e.d.appURL("/estimate"),
	}, nil
}

func derefID(id *uuid.UUID, fallback uuid.UUID) uuid.UUID {
	if id == nil {
		return fallback
	}
	return *id
}
