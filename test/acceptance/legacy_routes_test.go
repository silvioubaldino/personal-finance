//go:build acceptance

package acceptance

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal-finance/test/acceptance/harness"
	"personal-finance/test/acceptance/world"
)

func TestLegacyRoutes(t *testing.T) {
	const noRoute = "404 page not found"

	tests := map[string]struct {
		routes   []string
		expected bool
	}{
		"should not serve the retired routes": {
			routes: []string{
				"PUT /movements/:id/all-next", "DELETE /movements/:id/all-next", "GET /movements/period",
				"POST /wallets", "GET /wallets/:id", "DELETE /wallets/:id", "POST /wallets/recalculate/:id",
				"POST /categories", "GET /categories/:id", "PUT /categories/:id", "DELETE /categories/:id",
				"POST /subcategories", "PUT /subcategories/:id",
				"GET /estimate", "POST /estimate", "PUT /estimate/:id",
				"POST /sub-estimate", "PUT /sub-estimate/:id", "GET /balance/estimate/period",
			},
			expected: false,
		},
		"should keep the routes older web versions still call": {
			routes: []string{
				"POST /movements/simple", "PUT /movements/:id", "DELETE /movements/:id",
				"POST /movements/:id/pay", "POST /movements/:id/pay/revert",
				"GET /wallets", "PUT /wallets/:id", "GET /categories",
			},
			expected: true,
		},
	}

	for name, tc := range tests {
		for _, route := range tc.routes {
			t.Run(name+"/"+route, func(t *testing.T) {
				// Arrange
				method, path, _ := strings.Cut(route, " ")
				path = strings.ReplaceAll(path, ":id", uuid.NewString())
				id := harness.Identity{UserID: uuid.NewString(), Plan: "plus", Now: world.DefaultToday}

				// Act
				resp, err := env.Client.Do(id, method, path, nil)

				// Assert
				require.NoError(t, err)
				served := resp.Status != http.StatusNotFound || !strings.Contains(string(resp.Body), noRoute)
				assert.Equal(t, tc.expected, served, resp.String())
			})
		}
	}
}
