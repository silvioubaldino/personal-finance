package gateway

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genai"
)

// Avaliação manual contra o modelo real, com um extrato fictício no layout Nubank
// que tem dias partidos pela virada de página. Só roda com GEMINI_EVAL_MODEL e
// GEMINI_API_KEY definidas.
func TestEvalStatementPageBreak(t *testing.T) {
	model := os.Getenv("GEMINI_EVAL_MODEL")
	if model == "" {
		t.Skip("GEMINI_EVAL_MODEL not set")
	}

	// Arrange
	ctx := context.Background()
	pdf, err := os.ReadFile("testdata/nubank-page-break.pdf")
	require.NoError(t, err)
	want, err := os.ReadFile("testdata/nubank-page-break.txt")
	require.NoError(t, err)
	client, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: os.Getenv("GEMINI_API_KEY"), Backend: genai.BackendGeminiAPI})
	require.NoError(t, err)
	contents := []*genai.Content{genai.NewContentFromParts([]*genai.Part{
		genai.NewPartFromText(statementExtractionPrompt),
		{InlineData: &genai.Blob{MIMEType: "application/pdf", Data: pdf}},
	}, "user")}

	// Act
	result, err := readWithRecheck(ctx, func() (string, error) {
		resp, err := client.Models.GenerateContent(ctx, model, contents, extractionConfig("statement"))
		if err != nil {
			return "", err
		}
		return resp.Text(), nil
	})

	// Assert
	require.NoError(t, err)
	got := make([]string, 0, len(result.Movements))
	for _, m := range result.Movements {
		got = append(got, fmt.Sprintf("%s %d", m.Date, m.Amount))
	}
	sort.Strings(got)
	assert.Equal(t, strings.TrimSpace(string(want)), strings.Join(got, "\n"))
}
