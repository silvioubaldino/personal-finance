package oauth

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"personal-finance/internal/mcp/safetext"
	"personal-finance/internal/plataform/authentication"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	activityDefaultLimit = 20
	activityMaxLimit     = 100
	maxSummaryRunes      = 2000
	maxLabelRunes        = 100
	maxValueRunes        = 300
)

type activityRow struct {
	ID          uuid.UUID `gorm:"column:id"`
	Tool        string    `gorm:"column:tool"`
	Summary     string    `gorm:"column:summary"`
	Changes     string    `gorm:"column:changes"`
	AppURL      string    `gorm:"column:app_url"`
	CommittedAt time.Time `gorm:"column:committed_at"`
}

type activityChange struct {
	Label  string  `json:"label"`
	Before *string `json:"before"`
	After  *string `json:"after"`
}

func encodeCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeCursor(s string) (time.Time, uuid.UUID, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	at, id, found := strings.Cut(string(raw), "|")
	if !found {
		return time.Time{}, uuid.Nil, false
	}
	ts, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	return ts, uid, true
}

func parseActivityLimit(raw string) (int, bool) {
	if raw == "" {
		return activityDefaultLimit, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, false
	}
	return min(n, activityMaxLimit), true
}

func cleanChanges(raw string) []activityChange {
	var in []activityChange
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return []activityChange{}
	}
	out := make([]activityChange, 0, len(in))
	for _, ch := range in {
		clean := activityChange{Label: safetext.Clean(ch.Label, maxLabelRunes)}
		if ch.Before != nil {
			v := safetext.Clean(*ch.Before, maxValueRunes)
			clean.Before = &v
		}
		if ch.After != nil {
			v := safetext.Clean(*ch.After, maxValueRunes)
			clean.After = &v
		}
		out = append(out, clean)
	}
	return out
}

func (s *Server) connectionActivity(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeAPIError(c, http.StatusNotFound, "conexão não encontrada")
		return
	}
	limit, ok := parseActivityLimit(c.Query("limit"))
	if !ok {
		writeAPIError(c, http.StatusBadRequest, "limit inválido")
		return
	}
	db := s.db.WithContext(ctx)
	userID := authentication.UserIDFromContext(ctx)

	var owned int64
	if err := db.Raw(`SELECT COUNT(*) FROM oauth_connections WHERE id = ? AND user_id = ?`, id, userID).Scan(&owned).Error; err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}
	if owned == 0 {
		writeAPIError(c, http.StatusNotFound, "conexão não encontrada")
		return
	}

	query := `SELECT id, tool, summary, changes::text AS changes, app_url, committed_at
		FROM mcp_writes WHERE connection_id = ? AND user_id = ? AND status = 'committed'`
	args := []any{id, userID}
	if raw := c.Query("cursor"); raw != "" {
		at, cid, valid := decodeCursor(raw)
		if !valid {
			writeAPIError(c, http.StatusBadRequest, "cursor inválido")
			return
		}
		query += ` AND (committed_at, id) < (?, ?)`
		args = append(args, at, cid)
	}
	query += ` ORDER BY committed_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)

	var rows []activityRow
	if err := db.Raw(query, args...).Scan(&rows).Error; err != nil {
		writeAPIError(c, http.StatusInternalServerError, "erro interno")
		return
	}

	var next any
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.CommittedAt, last.ID)
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id":           r.ID,
			"tool":         r.Tool,
			"summary":      safetext.Clean(r.Summary, maxSummaryRunes),
			"changes":      cleanChanges(r.Changes),
			"app_url":      r.AppURL,
			"committed_at": r.CommittedAt.UTC().Format(time.RFC3339),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": next})
}
