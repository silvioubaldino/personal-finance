package api_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"personal-finance/internal/domain/category/api"
	"personal-finance/internal/domain/category/service"
	"personal-finance/internal/model"
	"personal-finance/internal/plataform/authentication"
)

var (
	mockedTime     = time.Date(2022, 9, 15, 0o7, 30, 0, 0, time.Local)
	categoriesMock = []model.Category{
		{
			ID:          1,
			Description: "Alimentacao",
			UserID:      "userID",
			DateCreate:  mockedTime,
			DateUpdate:  mockedTime,
		},
		{
			ID:          2,
			Description: "Casa",
			UserID:      "userID",
			DateCreate:  mockedTime,
			DateUpdate:  mockedTime,
		},
		{
			ID:          3,
			Description: "Carro",
			UserID:      "userID",
			DateCreate:  mockedTime,
			DateUpdate:  mockedTime,
		},
	}
)

func TestPing(t *testing.T) {
	r := gin.Default()

	svcMock := service.Mock{}
	api.NewCategoryHandlers(r, &svcMock)

	server := httptest.NewServer(r)

	resp, err := http.Get(server.URL + "/ping")
	require.Nil(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHandler_FindAll(t *testing.T) {
	tt := []struct {
		name           string
		inputToken     string
		mockedCategory []model.Category
		mockedErr      error
		expectedBody   string
	}{
		{
			name:           "success",
			inputToken:     "userToken",
			mockedCategory: categoriesMock,
			mockedErr:      nil,
			expectedBody:   `[{"id":1,"description":"Alimentacao"},{"id":2,"description":"Casa"},{"id":3,"description":"Carro"}]`,
		}, {
			name:           "not found",
			inputToken:     "userToken",
			mockedCategory: []model.Category{},
			mockedErr:      errors.New("not found"),
			expectedBody:   `"not found"`,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			svcMock := &service.Mock{}
			svcMock.On("FindAll", "userID").
				Return(tc.mockedCategory, tc.mockedErr)
			r := gin.Default()
			authenticator := authentication.Mock{}
			r.Use(authenticator.Authenticate())

			api.NewCategoryHandlers(r, svcMock)

			req, err := http.NewRequest(http.MethodGet, "/categories", nil)
			require.Nil(t, err)
			req.Header.Set("user_token", tc.inputToken)
			rr := httptest.NewRecorder()

			r.ServeHTTP(rr, req)
			body, readingBodyErr := io.ReadAll(rr.Body)
			require.Nil(t, readingBodyErr)

			require.Equal(t, tc.expectedBody, string(body))
		})
	}
}
