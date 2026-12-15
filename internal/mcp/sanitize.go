package mcp

import "personal-finance/internal/mcp/safetext"

const MaxDescription = 200

func Sanitize(s string, max int) string { return safetext.Clean(s, max) }
