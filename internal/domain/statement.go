package domain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"personal-finance/internal/domain/money"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

const (
	MaxStatementPages     = 20
	MaxStatementFileBytes = 10 * 1024 * 1024 // 10MB

	UncategorizedCategoryID       = "c1a2b3c4-d5e6-4f7a-8b9c-0d1e2f3a4b5c"
	UncategorizedIncomeCategoryID = "3fad33b7-48da-467f-be49-2e50b1226b82"
)

// Tipos de aviso não-fatal devolvidos pela extração (AYD-004 §Contrato).
const (
	WarningDocumentTypeMismatch   = "document_type_mismatch"
	WarningLowConfidence          = "low_confidence"
	WarningInvoicePaymentExcluded = "invoice_payment_excluded"
	WarningTotalAmountMismatch    = "total_amount_mismatch"
	// WarningFutureInstallmentExcluded sinaliza que ≥ 1 item foi marcado como
	// parcela de competência posterior ao fechamento da fatura importada.
	WarningFutureInstallmentExcluded = "future_installment_excluded"
	// WarningInstallmentMatchFound sinaliza que ≥ 1 item corresponde a uma série
	// de parcelas já registrada no app.
	WarningInstallmentMatchFound    = "installment_match_found"
	WarningAdvancePaymentDetected   = "advance_payment_detected"
	WarningInvoicePaymentMatchFound = "invoice_payment_match_found"
	WarningCreditLimitExceeded      = "credit_limit_exceeded"
	WarningPossibleSignError        = "possible_sign_error"
)

const (
	InvoicePaymentKindSettlement = "settlement"
	InvoicePaymentKindAdvance    = "advance"
)

const (
	InvoicePaymentSettlementGraceDays = 5
	InvoicePaymentAdvanceDedupDays    = 3

	InvoicePaymentMatchConfidenceHigh   = 0.95
	InvoicePaymentMatchConfidenceMedium = 0.7
)

// Motivos pelos quais um item extraído não pertence à fatura (AYD-004
// §"Itens que não pertencem à fatura").
const (
	ExclusionReasonInvoicePayment    = "invoice_payment"
	ExclusionReasonFutureInstallment = "future_installment"
	ExclusionReasonAdvancePayment    = "advance_payment"
)

// InvoiceTotalTolerance é a folga ao comparar a soma dos itens com o total
// declarado na fatura.
const InvoiceTotalTolerance money.Cents = 1

// InstallmentAmountTolerance é a folga ao comparar o valor de um item
// extraído com o da parcela já registrada no app (AYD-004 §"Assinatura do match").
// O banco distribui o arredondamento do parcelamento entre as parcelas, então
// parcelas da mesma compra diferem por centavos — tipicamente R$ 0,01, e no
// máximo alguns centavos quando o resto é espalhado por poucas parcelas. R$ 0,05
// cobre essa variação sem afrouxar a assinatura a ponto de colar duas compras
// distintas de valor parecido: o total de parcelas e a raiz da descrição
// continuam tendo de bater.
const InstallmentAmountTolerance money.Cents = 5

// Níveis de confiança do match de parcela (AYD-004 §"Assinatura do match").
// Alta vem pré-vinculada; média vira sugestão; nenhuma cai no caminho de criação.
const (
	InstallmentMatchConfidenceHigh   = 0.95
	InstallmentMatchConfidenceMedium = 0.7
	InstallmentMatchConfidenceNone   = 0.0
)

// DocumentType diferencia o tipo de documento importado pelo usuário.
type DocumentType string

const (
	DocStatement DocumentType = "statement"
	DocInvoice   DocumentType = "invoice"
	DocUnknown   DocumentType = "unknown"
)

// ExtractWarning é um aviso não-fatal retornado na extração (ex.: divergência de tipo).
type ExtractWarning struct {
	Type          string       `json:"type"`
	MovementIndex *int         `json:"movement_index,omitempty"`
	Expected      string       `json:"expected,omitempty"`
	Detected      string       `json:"detected,omitempty"`
	ExpectedCents *money.Cents `json:"expected_cents,omitempty"`
	DetectedCents *money.Cents `json:"detected_cents,omitempty"`
}

// InvoiceMeta contém os metadados da fatura extraídos pelo modelo de visão.
type InvoiceMeta struct {
	ClosingDate *string      `json:"closing_date,omitempty"`
	DueDate     *string      `json:"due_date,omitempty"`
	TotalAmount *money.Cents `json:"total_amount,omitempty"`
}

// InstallmentMatch é a série de parcelas já registrada no app que corresponde ao
// item extraído. É **sugestão** do servidor; quem decide o vínculo é o cliente,
// devolvendo InstallmentGroupID no confirm-invoice (AYD-004 §"Parcelas já
// registradas no app").
type InstallmentMatch struct {
	InstallmentGroupID uuid.UUID   `json:"installment_group_id"`
	MovementID         uuid.UUID   `json:"movement_id"`
	Description        string      `json:"description"`
	InstallmentNumber  int         `json:"installment_number"`
	TotalInstallments  int         `json:"total_installments"`
	Amount             money.Cents `json:"amount"`
	Confidence         float64     `json:"confidence"`
}

type ExtractedMovement struct {
	Date              string      `json:"date"`
	Description       string      `json:"description"`
	Amount            money.Cents `json:"amount"`
	TypePayment       TypePayment `json:"type_payment,omitempty"`
	RecurrenceID      *uuid.UUID  `json:"recurrence_id,omitempty"`
	CategoryID        *uuid.UUID  `json:"category_id,omitempty"`
	SubCategoryID     *uuid.UUID  `json:"sub_category_id,omitempty"`
	InstallmentNumber *int        `json:"installment_number,omitempty"`
	TotalInstallments *int        `json:"total_installments,omitempty"`
	// Excluded marca um item que não pertence a esta fatura (ex.: o pagamento da
	// fatura anterior). O item permanece na resposta para a UI exibi-lo
	// desmarcado; o confirm-invoice o ignora.
	Excluded        bool   `json:"excluded,omitempty"`
	ExclusionReason string `json:"exclusion_reason,omitempty"`
	// InstallmentMatch é a sugestão do servidor; InstallmentGroupID é a decisão
	// que o cliente devolve no confirm-invoice, efetivando o vínculo. São campos
	// separados de propósito: a UI pode recusar a sugestão sem perder a evidência
	// que a motivou.
	InstallmentMatch   *InstallmentMatch `json:"installment_match,omitempty"`
	InstallmentGroupID *uuid.UUID        `json:"installment_group_id,omitempty"`

	IsCardPayment       bool                 `json:"-"`
	InvoicePaymentMatch *InvoicePaymentMatch `json:"invoice_payment_match,omitempty"`
	InvoicePayment      *InvoicePaymentLink  `json:"invoice_payment,omitempty"`
}

type InvoicePaymentMatch struct {
	InvoiceID       uuid.UUID   `json:"invoice_id"`
	CreditCardID    uuid.UUID   `json:"credit_card_id"`
	CreditCardName  string      `json:"credit_card_name"`
	DueDate         string      `json:"due_date"`
	RemainingAmount money.Cents `json:"remaining_amount"`
	Kind            string      `json:"kind"`
	Confidence      float64     `json:"confidence"`
}

type InvoicePaymentLink struct {
	InvoiceID uuid.UUID `json:"invoice_id"`
	Kind      string    `json:"kind"`
}

type StatementExtractResult struct {
	DocumentType DocumentType        `json:"document_type,omitempty"`
	Confidence   float64             `json:"confidence,omitempty"`
	Warnings     []ExtractWarning    `json:"warnings,omitempty"`
	InvoiceMeta  *InvoiceMeta        `json:"invoice_meta,omitempty"`
	Movements    []ExtractedMovement `json:"movements"`
	Errors       []string            `json:"errors,omitempty"`
}

// InvoiceConfirmInput é o payload para confirmar a importação de itens de fatura.
type InvoiceConfirmInput struct {
	CreditCardID uuid.UUID           `json:"credit_card_id"`
	InvoiceID    *uuid.UUID          `json:"invoice_id,omitempty"`
	Movements    []ExtractedMovement `json:"movements"`
}
type StatementConfirmInput struct {
	Movements []ExtractedMovement `json:"movements"`
	WalletID  uuid.UUID           `json:"wallet_id"`
}

type StatementConfirmResult struct {
	Created                int              `json:"created"`
	Skipped                int              `json:"skipped"`
	AlreadyImported        int              `json:"already_imported"`
	InvoicePaymentsCreated int              `json:"invoice_payments_created"`
	Errors                 []string         `json:"errors,omitempty"`
	Warnings               []ExtractWarning `json:"warnings,omitempty"`
	LimitReached           bool             `json:"-"`
}

type CategorySuggestion struct {
	Description   string     `json:"description"`
	CategoryID    *uuid.UUID `json:"category_id"`
	SubCategoryID *uuid.UUID `json:"subcategory_id"`
	Confidence    float64    `json:"confidence"`
	Source        string     `json:"source"` // "history" | "ai"
}

type StatementClassifyInput struct {
	SourceType DocumentType        `json:"source_type,omitempty"`
	Movements  []ExtractedMovement `json:"movements"`
}

type StatementClassifyResult struct {
	Suggestions []CategorySuggestion `json:"suggestions"`
}

// --- Idempotency Hash ---

var nonAlphanumericRegex = regexp.MustCompile(`[^a-z0-9 ]`)

func NormalizeDescription(desc string) string {
	s := strings.ToLower(strings.TrimSpace(desc))
	s = strings.Join(strings.Fields(s), " ")
	s = nonAlphanumericRegex.ReplaceAllString(s, "")
	if len([]rune(s)) > 50 {
		s = string([]rune(s)[:50])
	}
	return s
}

// ComputeIdempotencyHash calcula o hash de idempotência para um movimento importado.
// scopeKey é o identificador do escopo (walletID ou creditCardID em formato string).
func ComputeIdempotencyHash(userID, scopeKey string, date time.Time, amount money.Cents, description string) string {
	return ComputeIdempotencyHashWithOrdinal(userID, scopeKey, date, amount, description, 1)
}

// O ordinal 1 não entra no hash; linhas idênticas do mesmo documento recebem ordinais distintos.
func ComputeIdempotencyHashWithOrdinal(userID, scopeKey string, date time.Time, amount money.Cents, description string, ordinal int) string {
	dateStr := date.Format("2006-01-02")
	data := fmt.Sprintf("%s|%s|%s|%s|%s", userID, scopeKey, dateStr, amount.Decimal(), IdempotencyDescriptionKey(description))
	if ordinal > 1 {
		data += fmt.Sprintf("|#%d", ordinal)
	}
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%x", hash)
}

// Descrição normalizada e sem espaços: leituras que só variam na pontuação geram o mesmo hash.
func IdempotencyDescriptionKey(description string) string {
	return strings.ReplaceAll(NormalizeDescription(description), " ", "")
}

func IdenticalLineOrdinals(dates []time.Time, amounts []money.Cents, descriptions []string) []int {
	seen := make(map[string]int, len(dates))
	ordinals := make([]int, len(dates))
	for i := range dates {
		key := fmt.Sprintf("%s|%s|%s", dates[i].Format("2006-01-02"), amounts[i].Decimal(), IdempotencyDescriptionKey(descriptions[i]))
		seen[key]++
		ordinals[i] = seen[key]
	}
	return ordinals
}

// IsDocumentTypeMismatch retorna true quando o cliente declarou um sourceType
// e a IA detectou um tipo diferente e confiante — sinaliza divergência de intenção.
func (r StatementExtractResult) IsDocumentTypeMismatch(sourceType string) bool {
	return sourceType != "" &&
		r.DocumentType != "" &&
		r.DocumentType != DocUnknown &&
		string(r.DocumentType) != sourceType
}

// IsLowConfidence retorna true quando o documento é desconhecido ou a confiança
// da IA está abaixo do limiar informado.
func (r StatementExtractResult) IsLowConfidence(threshold float64) bool {
	return r.DocumentType == DocUnknown ||
		(r.Confidence > 0 && r.Confidence < threshold)
}

// HasWarning retorna true quando já existe um aviso do tipo informado.
func (r StatementExtractResult) HasWarning(warningType string) bool {
	for _, w := range r.Warnings {
		if w.Type == warningType {
			return true
		}
	}
	return false
}

// invoicePaymentTokens são as palavras que abrem a linha de pagamento da fatura
// anterior nos formatos dos bancos brasileiros: "PAGAMENTO ON LINE" (Inter),
// "Pagamento recebido" (Nubank), "PAGAMENTO EFETUADO" (Itaú), "PAGTO. POR DEB.
// CONTA" (Bradesco).
var invoicePaymentTokens = map[string]bool{
	"PAGAMENTO":  true,
	"PAGAMENTOS": true,
	"PAGTO":      true,
	"PGTO":       true,
}

// IsInvoicePaymentDescription informa se a descrição é a linha de pagamento da
// fatura **anterior** — que não é despesa desta fatura e é modelada fora dela,
// como um Movement de TypePaymentInvoicePayment (AYD-004 §"Itens que não
// pertencem à fatura").
//
// Casa apenas quando a **primeira palavra** é um token de pagamento, e não em
// qualquer ocorrência no meio do texto: estabelecimentos reais colidiriam
// ("PAGUE MENOS", "PAGSEGURO", "PAGBANK") e uma linha de pagamento sempre abre
// com o termo. Ainda assim é heurística — por isso o item é **marcado, nunca
// removido**, e a UI deixa o usuário reincluí-lo num falso-positivo.
func IsInvoicePaymentDescription(description string) bool {
	words := strings.FieldsFunc(description, func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	if len(words) == 0 {
		return false
	}
	return invoicePaymentTokens[strings.ToUpper(words[0])]
}

// ClassifyInvoicePaymentLines separa, entre as linhas de pagamento de uma fatura
// importada, a quitação da fatura anterior dos adiantamentos desta (AYD-007).
//
// A régua é o valor **efetivamente pago** da fatura anterior, segundo os dados do
// próprio app (a quitação registrada, ou o restante dela se ainda não foi quitada):
// a primeira linha com esse valor é a quitação; as demais são adiantamentos. A data
// não entra: o usuário paga com atraso, em fim de semana ou com retroativo, e o que
// se quer é reproduzir o cartão dele, não validar o calendário.
//
// Sem referência (cartão não informado, fatura anterior inexistente no app), toda
// linha vira quitação — o caso mais comum, e o usuário ajusta na revisão.
func ClassifyInvoicePaymentLines(amounts []money.Cents, previousPaid *money.Cents) []string {
	reasons := make([]string, len(amounts))
	matched := false
	for i, amount := range amounts {
		switch {
		case previousPaid == nil:
			reasons[i] = ExclusionReasonInvoicePayment
		case !matched && InvoiceTotalReconciles(amount, *previousPaid):
			reasons[i] = ExclusionReasonInvoicePayment
			matched = true
		default:
			reasons[i] = ExclusionReasonAdvancePayment
		}
	}
	return reasons
}

func InvoiceTotalReconciles(sum, declared money.Cents) bool {
	return (sum.Abs() - declared.Abs()).Abs() <= InvoiceTotalTolerance
}

var printedValueRegex = regexp.MustCompile(
	`(?:([+−–-]) ?)?(?:(?:R\$|US\$) ?)?(?:([+−–-]) ?)?\d+(?:[.,]\d+)*(?: ?([+−–-]))?(?: ?[CDcd])?$`,
)

func ApplyPrintedSign(amount money.Cents, amountText string, documentType DocumentType) money.Cents {
	if amount == 0 {
		return amount
	}
	switch printedSign(amountText) {
	case "":
		return amount
	case "+":
		return amount.Abs()
	}
	if documentType != DocStatement {
		return amount
	}
	return -amount.Abs()
}

func printedSign(amountText string) string {
	match := printedValueRegex.FindStringSubmatch(strings.Join(strings.Fields(amountText), " "))
	if match == nil {
		return ""
	}
	for _, sign := range []string{match[2], match[1], match[3]} {
		if sign != "" {
			return sign
		}
	}
	return ""
}

func PossibleSignErrorIndex(movements []ExtractedMovement, sum, declared money.Cents) (int, bool) {
	diff := sum + declared.Abs()

	var candidates []int
	for i, m := range movements {
		if !m.Excluded && m.Amount != 0 && diff == 2*m.Amount {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) != 1 {
		return 0, false
	}
	return candidates[0], true
}

// installmentSuffixRegex casa o sufixo de parcela nos formatos que os bancos
// brasileiros usam na descrição do item: "03/12", "3/12", "PARC 3/12",
// "PARC. 03/12", "PARCELA 03/12", "PARCELA 03 DE 12" — com ou sem zero à
// esquerda, no fim da string ou cercado de espaços.
var emptyBracketsRegex = regexp.MustCompile(`\(\s*\)|\[\s*\]`)

var installmentSuffixRegex = regexp.MustCompile(`(?i)\s*(?:\bparc(?:ela)?\b\.?\s*)?\b(\d{1,3})\s*(?:/|\bde\b)\s*(\d{1,3})\b`)

// StripInstallmentSuffix remove o sufixo de parcela da descrição, devolvendo a
// **raiz** — a parte que se mantém estável entre competências. É o insumo do
// matcher de série (AYD-004 §"Assinatura do match"): NormalizeDescription sozinha
// produziria "mercado livre parcela 0312", com o sufixo embutido, que muda todo
// mês e nunca casaria a parcela 3/12 com a 4/12 da mesma compra.
//
// Só remove quando os dois números formam uma parcela plausível (1 ≤ n ≤ total e
// total ≥ 2). Isso evita o falso-positivo de um estabelecimento cujo nome carrega
// números — "POSTO 24/7" tem n > total e permanece intacto.
func StripInstallmentSuffix(desc string) string {
	matches := installmentSuffixRegex.FindAllStringSubmatchIndex(desc, -1)
	if len(matches) == 0 {
		return desc
	}

	var (
		builder  strings.Builder
		lastEnd  int
		stripped bool
	)
	for _, m := range matches {
		number, errNumber := strconv.Atoi(desc[m[2]:m[3]])
		total, errTotal := strconv.Atoi(desc[m[4]:m[5]])
		if errNumber != nil || errTotal != nil || total < 2 || number < 1 || number > total {
			continue
		}
		builder.WriteString(desc[lastEnd:m[0]])
		lastEnd = m[1]
		stripped = true
	}
	if !stripped {
		return desc
	}
	builder.WriteString(desc[lastEnd:])

	// remove o "()" que sobra de "LOJA (Parcela 04 de 06)"
	root := emptyBracketsRegex.ReplaceAllString(builder.String(), " ")
	return strings.Join(strings.Fields(root), " ")
}

// InstallmentMatchConfidence calcula a confiança de que o item extraído da fatura
// é a parcela desta competência de uma série já registrada no app
// (AYD-004 §"Assinatura do match"):
//
//	alta   — mesmo total de parcelas, valor dentro da tolerância e raiz da descrição compatível;
//	média  — total de parcelas e valor batem, mas a raiz divergiu;
//	nenhuma— o resto.
//
// A igualdade do número da parcela não é parte da assinatura: ela identifica
// *qual* parcela da série corresponde a esta competência — sem ela o vínculo
// atualizaria o valor da parcela errada.
func InstallmentMatchConfidence(extracted ExtractedMovement, candidate Movement) float64 {
	if extracted.InstallmentNumber == nil || extracted.TotalInstallments == nil {
		return InstallmentMatchConfidenceNone
	}
	if !candidate.IsInstallmentMovement() || candidate.CreditCardInfo.InstallmentGroupID == nil {
		return InstallmentMatchConfidenceNone
	}
	if *candidate.CreditCardInfo.TotalInstallments != *extracted.TotalInstallments ||
		*candidate.CreditCardInfo.InstallmentNumber != *extracted.InstallmentNumber {
		return InstallmentMatchConfidenceNone
	}
	if (candidate.Amount - extracted.Amount).Abs() > InstallmentAmountTolerance {
		return InstallmentMatchConfidenceNone
	}

	extractedRoot := NormalizeDescription(StripInstallmentSuffix(extracted.Description))
	candidateRoot := NormalizeDescription(StripInstallmentSuffix(candidate.Description))
	if extractedRoot != "" && extractedRoot == candidateRoot {
		return InstallmentMatchConfidenceHigh
	}

	return InstallmentMatchConfidenceMedium
}

// ShiftIntoInvoicePeriod soma meses inteiros a uma data anterior ao período até ela cair nele.
func ShiftIntoInvoicePeriod(date, periodEnd time.Time) time.Time {
	previousEnd := periodEnd.AddDate(0, -1, 0)
	for !date.After(previousEnd) {
		date = date.AddDate(0, 1, 0)
	}
	return date
}

// ResolveTargetInvoicePeriodEnd descobre o fim do período da fatura alvo de um
// conjunto de itens, derivando-o do dia de fechamento do cartão (AYD-004,
// decisão 7). Item com data posterior a esse limite é de competência futura.
//
// A fatura alvo é a **moda** dos períodos dos itens: cada data cai num período
// derivado do fechamento, e o período com mais itens é o da fatura importada.
// Usar a menor ou a maior data seria frágil — vários bancos datam a parcela pela
// data da compra original (jogando o mínimo meses atrás) e a própria fatura lista
// parcelas de competência futura (jogando o máximo meses à frente). Empate
// resolve pelo período mais antigo, para não empurrar a fatura alvo para frente e
// marcar item legítimo como futuro.
func ResolveTargetInvoicePeriodEnd(creditCard CreditCard, dates []time.Time) (time.Time, bool) {
	if creditCard.ClosingDay < 1 || creditCard.ClosingDay > 31 || len(dates) == 0 {
		return time.Time{}, false
	}

	counts := make(map[time.Time]int, len(dates))
	for _, date := range dates {
		counts[BuildInvoice(creditCard, date).PeriodEnd]++
	}

	var (
		target time.Time
		found  bool
	)
	for periodEnd, count := range counts {
		if !found || count > counts[target] || (count == counts[target] && periodEnd.Before(target)) {
			target, found = periodEnd, true
		}
	}

	return target, found
}

// --- Errors ---

var (
	ErrStatementNotAStatement    = New("the uploaded file does not appear to be a bank statement")
	ErrStatementTooManyPages     = fmt.Errorf("PDF exceeds maximum of %d pages", MaxStatementPages)
	ErrStatementFileTooLarge     = fmt.Errorf("file exceeds maximum size of %dMB", MaxStatementFileBytes/(1024*1024))
	ErrStatementExtractionFailed = New("failed to extract movements from the statement")
	ErrStatementPasswordRequired = New("statement pdf is password protected")
	ErrStatementWrongPassword    = New("incorrect password for statement pdf")
)

var cardPaymentPhrases = []string{
	"PAGAMENTO FATURA", "PAGTO FATURA", "PGTO FATURA", "PAG FATURA", "PAG FAT",
	"PAGAMENTO CARTAO", "PAGTO CARTAO", "PGTO CARTAO", "PAG CARTAO",
	"BOLETO CARTAO", "FATURA CARTAO", "PAGAMENTO DE FATURA", "PAGAMENTO DA FATURA",
}

var accentReplacer = strings.NewReplacer(
	"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
	"É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
	"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
	"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
	"Ç", "C",
)

func foldDescription(description string) string {
	upper := accentReplacer.Replace(strings.ToUpper(description))
	upper = nonAlphanumericUpperRegex.ReplaceAllString(upper, " ")
	return strings.Join(strings.Fields(upper), " ")
}

var nonAlphanumericUpperRegex = regexp.MustCompile(`[^A-Z0-9 ]`)

func IsCardPaymentDescription(description string) bool {
	folded := foldDescription(description)
	for _, phrase := range cardPaymentPhrases {
		if strings.Contains(folded, phrase) {
			return true
		}
	}
	return false
}

func descriptionMentionsCard(description, cardName string) bool {
	name := foldDescription(cardName)
	if len(name) < 3 {
		return false
	}
	return strings.Contains(" "+foldDescription(description)+" ", " "+name+" ")
}

func truncateToDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

type OpenInvoiceForPayment struct {
	InvoiceID       uuid.UUID
	CreditCardID    uuid.UUID
	CreditCardName  string
	DueDate         time.Time
	RemainingAmount money.Cents
}

func SuggestInvoicePaymentMatch(line ExtractedMovement, invoices []OpenInvoiceForPayment) *InvoicePaymentMatch {
	if line.Amount >= 0 {
		return nil
	}
	date, err := time.Parse("2006-01-02", line.Date)
	if err != nil {
		return nil
	}
	date = truncateToDay(date)

	namedCards := make(map[uuid.UUID]bool, len(invoices))
	for _, invoice := range invoices {
		if descriptionMentionsCard(line.Description, invoice.CreditCardName) {
			namedCards[invoice.CreditCardID] = true
		}
	}
	if !line.IsCardPayment && !IsCardPaymentDescription(line.Description) && len(namedCards) == 0 {
		return nil
	}

	lineCents := line.Amount.Abs()

	type candidate struct {
		invoice  OpenInvoiceForPayment
		kind     string
		distance time.Duration
		named    bool
	}
	var best *candidate

	for _, invoice := range invoices {
		remainingCents := invoice.RemainingAmount.Abs()
		if invoice.RemainingAmount >= 0 || remainingCents == 0 {
			continue
		}
		due := truncateToDay(invoice.DueDate)

		var kind string
		switch {
		case (lineCents-remainingCents).Abs() <= 1 && !date.After(due.AddDate(0, 0, InvoicePaymentSettlementGraceDays)):
			kind = InvoicePaymentKindSettlement
		case lineCents < remainingCents-1 && !date.After(due):
			kind = InvoicePaymentKindAdvance
		default:
			continue
		}

		distance := due.Sub(date)
		if distance < 0 {
			distance = -distance
		}
		current := candidate{invoice: invoice, kind: kind, distance: distance, named: namedCards[invoice.CreditCardID]}

		switch {
		case best == nil,
			current.named && !best.named,
			current.named == best.named && current.distance < best.distance,
			current.named == best.named && current.distance == best.distance && current.invoice.DueDate.Before(best.invoice.DueDate):
			chosen := current
			best = &chosen
		}
	}

	if best == nil {
		return nil
	}

	confidence := InvoicePaymentMatchConfidenceMedium
	if best.kind == InvoicePaymentKindSettlement {
		confidence = InvoicePaymentMatchConfidenceHigh
	}

	return &InvoicePaymentMatch{
		InvoiceID:       best.invoice.InvoiceID,
		CreditCardID:    best.invoice.CreditCardID,
		CreditCardName:  best.invoice.CreditCardName,
		DueDate:         best.invoice.DueDate.Format("2006-01-02"),
		RemainingAmount: best.invoice.RemainingAmount,
		Kind:            best.kind,
		Confidence:      confidence,
	}
}

func (m InvoicePaymentMatch) IsDecisionHighConfidence() bool {
	return m.Confidence >= InvoicePaymentMatchConfidenceHigh
}

type ImportKind string

const (
	ImportKindInvoice   ImportKind = "invoice"
	ImportKindStatement ImportKind = "statement"
)

type InstallmentKey struct {
	GroupID uuid.UUID
	Number  int
}

type OccurrenceKey struct {
	RecurrentID uuid.UUID
	Year        int
	Month       time.Month
}

func (v InvoiceMeta) MarshalJSON() ([]byte, error) {
	type alias InvoiceMeta
	return json.Marshal(struct {
		alias
		TotalAmount      *money.Reais `json:"total_amount,omitempty"`
		TotalAmountCents *money.Cents `json:"total_amount_cents,omitempty"`
	}{
		alias:            alias(v),
		TotalAmount:      (*money.Reais)(v.TotalAmount),
		TotalAmountCents: v.TotalAmount,
	})
}

func (v *InvoiceMeta) UnmarshalJSON(data []byte) error {
	type alias InvoiceMeta
	aux := struct {
		*alias
		TotalAmount      *money.Reais `json:"total_amount"`
		TotalAmountCents *money.Cents `json:"total_amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	resolvedTotalAmount, err := money.Resolve(aux.TotalAmount, aux.TotalAmountCents)
	if err != nil {
		return fmt.Errorf("total_amount: %w", err)
	}
	if resolvedTotalAmount != nil {
		v.TotalAmount = resolvedTotalAmount
	}
	return nil
}

func (v InstallmentMatch) MarshalJSON() ([]byte, error) {
	type alias InstallmentMatch
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *InstallmentMatch) UnmarshalJSON(data []byte) error {
	type alias InstallmentMatch
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
}

func (v ExtractedMovement) MarshalJSON() ([]byte, error) {
	type alias ExtractedMovement
	return json.Marshal(struct {
		alias
		Amount      money.Reais `json:"amount"`
		AmountCents money.Cents `json:"amount_cents"`
	}{
		alias:       alias(v),
		Amount:      v.Amount.Reais(),
		AmountCents: v.Amount,
	})
}

func (v *ExtractedMovement) UnmarshalJSON(data []byte) error {
	type alias ExtractedMovement
	aux := struct {
		*alias
		Amount      *money.Reais `json:"amount"`
		AmountCents *money.Cents `json:"amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.Amount, "amount", aux.Amount, aux.AmountCents)
}

func (v InvoicePaymentMatch) MarshalJSON() ([]byte, error) {
	type alias InvoicePaymentMatch
	return json.Marshal(struct {
		alias
		RemainingAmount      money.Reais `json:"remaining_amount"`
		RemainingAmountCents money.Cents `json:"remaining_amount_cents"`
	}{
		alias:                alias(v),
		RemainingAmount:      v.RemainingAmount.Reais(),
		RemainingAmountCents: v.RemainingAmount,
	})
}

func (v *InvoicePaymentMatch) UnmarshalJSON(data []byte) error {
	type alias InvoicePaymentMatch
	aux := struct {
		*alias
		RemainingAmount      *money.Reais `json:"remaining_amount"`
		RemainingAmountCents *money.Cents `json:"remaining_amount_cents"`
	}{alias: (*alias)(v)}
	if err := money.Decode(data, &aux, v); err != nil {
		return err
	}
	return money.Assign(&v.RemainingAmount, "remaining_amount", aux.RemainingAmount, aux.RemainingAmountCents)
}
