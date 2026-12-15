package push

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExpoClient_SendWithData(t *testing.T) {
	type (
		input struct {
			data any
		}
		expected struct {
			payload string
			result  SendResult
			err     error
		}
	)

	tests := map[string]struct {
		// input
		input input
		// expected
		expected expected
	}{
		"should send the data object with the message": {
			input: input{data: map[string]string{"type": "mcp_connection_created", "connection_id": "c1"}},
			expected: expected{
				payload: `[{"to":"tok-a","title":"t","body":"b","data":{"connection_id":"c1","type":"mcp_connection_created"}}]`,
				result:  SendResult{SuccessCount: 1},
			},
		},
		"should omit data when there is none": {
			input: input{data: nil},
			expected: expected{
				payload: `[{"to":"tok-a","title":"t","body":"b"}]`,
				result:  SendResult{SuccessCount: 1},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			var got string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				got = string(b)
				_, _ = w.Write([]byte(`{"data":[{"status":"ok"}]}`))
			}))
			defer srv.Close()
			client := &ExpoClient{httpClient: srv.Client(), apiURL: srv.URL}

			// Act
			result, err := client.SendWithData(context.Background(), []string{"tok-a"}, "t", "b", tc.input.data)

			// Assert
			assert.ErrorIs(t, err, tc.expected.err)
			assert.Equal(t, tc.expected.payload, got)
			assert.Equal(t, tc.expected.result, result)
		})
	}
}
