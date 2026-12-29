package usecase

import (
	"personal-finance/internal/domain/money"
	"time"

	"personal-finance/internal/domain"

	"github.com/google/uuid"
)

type invoiceSlot struct {
	invoice  domain.Invoice
	isNew    bool
	received bool
	delta    money.Cents
}

func (s *invoiceSlot) receive(amount money.Cents) {
	s.received = true
	s.delta += amount
}

type invoiceBook struct {
	card  domain.CreditCard
	slots []*invoiceSlot
}

func (b *invoiceBook) add(invoices []domain.Invoice) {
	for _, invoice := range invoices {
		b.slots = append(b.slots, &invoiceSlot{invoice: invoice})
	}
}

func (b *invoiceBook) refresh(invoices []domain.Invoice) {
	for _, invoice := range invoices {
		for _, slot := range b.slots {
			if *slot.invoice.ID == *invoice.ID {
				slot.invoice = invoice
			}
		}
	}
}

func (b *invoiceBook) find(id *uuid.UUID, date time.Time) *invoiceSlot {
	if id != nil {
		for _, slot := range b.slots {
			if *slot.invoice.ID == *id {
				return slot
			}
		}
	}

	day := date.Format(time.DateOnly)
	for _, slot := range b.slots {
		invoice := slot.invoice
		if invoice.CreditCardID == nil || b.card.ID == nil || *invoice.CreditCardID != *b.card.ID {
			continue
		}
		if invoice.PeriodStart.Format(time.DateOnly) <= day && day <= invoice.PeriodEnd.Format(time.DateOnly) {
			return slot
		}
	}

	return nil
}

func (b *invoiceBook) resolve(id *uuid.UUID, date time.Time) *invoiceSlot {
	if slot := b.find(id, date); slot != nil {
		return slot
	}

	invoice := domain.BuildInvoice(b.card, date)
	invoiceID := uuid.New()
	invoice.ID, invoice.CreditCardID = &invoiceID, b.card.ID
	slot := &invoiceSlot{invoice: invoice, isNew: true}
	b.slots = append(b.slots, slot)
	return slot
}

func (b *invoiceBook) changes() ([]domain.Invoice, map[uuid.UUID]money.Cents) {
	var newInvoices []domain.Invoice
	deltas := map[uuid.UUID]money.Cents{}
	for _, slot := range b.slots {
		switch {
		case !slot.received:
		case slot.isNew:
			invoice := slot.invoice
			invoice.Amount += slot.delta
			newInvoices = append(newInvoices, invoice)
		default:
			deltas[*slot.invoice.ID] = slot.delta
		}
	}
	return newInvoices, deltas
}
