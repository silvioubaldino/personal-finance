package gateway

import (
	"context"

	"personal-finance/internal/domain"
	"personal-finance/internal/domain/money"
	"personal-finance/pkg/log"
)

const (
	directionIn  = "in"
	directionOut = "out"
)

type geminiStatementDay struct {
	Date     string                   `json:"date"`
	Sections []geminiStatementSection `json:"sections"`
}

type geminiStatementSection struct {
	Direction     string                    `json:"direction"`
	DeclaredTotal *flexibleFloat64          `json:"declared_total,omitempty"`
	Movements     []geminiExtractedMovement `json:"movements"`
}

type sectionMismatch struct {
	date      string
	direction string
	declared  money.Cents
	sum       money.Cents
}

// flattenDays devolve as linhas com a data do grupo. Seção com total impresso é
// uma seção do próprio documento, então é ela que define o sentido da linha.
func flattenDays(days []geminiStatementDay) []geminiExtractedMovement {
	var movements []geminiExtractedMovement
	for _, day := range days {
		for _, section := range day.Sections {
			for _, m := range section.Movements {
				m.Date = day.Date
				if section.DeclaredTotal != nil {
					m.direction = section.Direction
				}
				movements = append(movements, m)
			}
		}
	}
	return movements
}

func (m geminiExtractedMovement) resolveAmount(docType domain.DocumentType) money.Cents {
	amount := money.FromFloat(float64(m.Amount))
	switch m.direction {
	case directionIn:
		return amount.Abs()
	case directionOut:
		return -amount.Abs()
	}
	return domain.ApplyPrintedSign(amount, string(m.AmountText), docType)
}

// checkSectionTotals soma por dia e seção antes de comparar: um dia partido pela
// virada de página pode vir em dois grupos com um único total impresso.
func checkSectionTotals(days []geminiStatementDay) []sectionMismatch {
	type key struct{ date, direction string }

	var order []key
	sums := map[key]money.Cents{}
	declared := map[key]money.Cents{}
	for _, day := range days {
		for _, section := range day.Sections {
			k := key{day.Date, section.Direction}
			for _, m := range section.Movements {
				sums[k] += money.FromFloat(float64(m.Amount)).Abs()
			}
			if section.DeclaredTotal == nil {
				continue
			}
			if _, seen := declared[k]; !seen {
				order = append(order, k)
			}
			declared[k] = money.FromFloat(float64(*section.DeclaredTotal)).Abs()
		}
	}

	var mismatches []sectionMismatch
	for _, k := range order {
		if sums[k] != declared[k] {
			mismatches = append(mismatches, sectionMismatch{
				date: k.date, direction: k.direction, declared: declared[k], sum: sums[k],
			})
		}
	}
	return mismatches
}

// readWithRecheck repete a leitura uma vez quando as somas não batem e fica com
// a que tiver menos seções divergentes.
func readWithRecheck(ctx context.Context, read func() (string, error)) (domain.StatementExtractResult, error) {
	text, err := read()
	if err != nil {
		return domain.StatementExtractResult{}, err
	}
	result, mismatches, err := parseReading(text)
	if err != nil || len(mismatches) == 0 {
		return result, err
	}
	logSectionMismatches(ctx, "first_read", mismatches)

	text, err = read()
	if err != nil {
		log.WarnContext(ctx, "extract: releitura do extrato falhou", log.Err(err))
		return result, nil
	}
	second, secondMismatches, err := parseReading(text)
	if err != nil {
		log.WarnContext(ctx, "extract: releitura do extrato ilegível", log.Err(err))
		return result, nil
	}
	logSectionMismatches(ctx, "second_read", secondMismatches)

	if len(secondMismatches) < len(mismatches) {
		return second, nil
	}
	return result, nil
}

func logSectionMismatches(ctx context.Context, attempt string, mismatches []sectionMismatch) {
	for _, m := range mismatches {
		log.WarnContext(ctx, "extract: soma da seção diverge do total do extrato",
			log.String("attempt", attempt),
			log.String("date", m.date),
			log.String("direction", m.direction),
			log.Float64("declared_total", m.declared.Float()),
			log.Float64("computed_sum", m.sum.Float()),
		)
	}
}
