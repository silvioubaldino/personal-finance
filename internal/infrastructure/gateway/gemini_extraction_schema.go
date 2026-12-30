package gateway

import "google.golang.org/genai"

func extractionConfig(sourceType string) *genai.GenerateContentConfig {
	return &genai.GenerateContentConfig{
		Temperature:      genai.Ptr[float32](0),
		ResponseMIMEType: "application/json",
		ResponseSchema:   extractionSchema(sourceType),
	}
}

func extractionSchema(sourceType string) *genai.Schema {
	text := &genai.Schema{Type: genai.TypeString}
	number := &genai.Schema{Type: genai.TypeNumber}
	integer := &genai.Schema{Type: genai.TypeInteger}
	boolean := &genai.Schema{Type: genai.TypeBoolean}

	movementFields := []string{
		"date", "description", "counterparty", "amount", "amount_text", "type_payment",
		"is_card_payment", "installment_number", "total_installments",
	}
	movement := objectSchema(movementFields, map[string]*genai.Schema{
		"date": text, "description": text, "counterparty": text, "amount": number, "amount_text": text,
		"type_payment": text, "is_card_payment": boolean, "installment_number": integer, "total_installments": integer,
	}, "description", "amount", "amount_text")

	invoiceMovement := *movement
	invoiceMovement.Required = []string{"date", "description", "amount", "amount_text"}

	section := objectSchema([]string{"direction", "declared_total", "movements"}, map[string]*genai.Schema{
		"direction":      {Type: genai.TypeString, Enum: []string{directionIn, directionOut}},
		"declared_total": number,
		"movements":      {Type: genai.TypeArray, Items: movement},
	}, "direction", "movements")

	day := objectSchema([]string{"date", "sections"}, map[string]*genai.Schema{
		"date":     text,
		"sections": {Type: genai.TypeArray, Items: section},
	}, "date", "sections")

	invoiceMeta := objectSchema([]string{"closing_date", "due_date", "total_amount"}, map[string]*genai.Schema{
		"closing_date": text, "due_date": text, "total_amount": number,
	})

	properties := map[string]*genai.Schema{
		"document_type": {Type: genai.TypeString, Enum: []string{"statement", "invoice", "unknown"}},
		"confidence":    number,
	}
	order := []string{"document_type", "confidence"}
	if sourceType != "statement" {
		properties["invoice_meta"] = invoiceMeta
		properties["movements"] = &genai.Schema{Type: genai.TypeArray, Items: &invoiceMovement}
		order = append(order, "invoice_meta", "movements")
	}
	if sourceType != "invoice" {
		properties["days"] = &genai.Schema{Type: genai.TypeArray, Items: day}
		order = append(order, "days")
	}

	return objectSchema(order, properties, "document_type", "confidence")
}

func objectSchema(order []string, properties map[string]*genai.Schema, required ...string) *genai.Schema {
	return &genai.Schema{
		Type:             genai.TypeObject,
		Properties:       properties,
		PropertyOrdering: order,
		Required:         required,
	}
}
