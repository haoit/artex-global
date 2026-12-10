package agent

import "regexp"

// Minimal host/token validation helpers that the scan ingestion parsers share
// with upstream's bbot ingestion. Lifted verbatim from upstream
// agent/bbot_ingest.go (bbotTokenRe/bbotHostRe/bbotToken) and
// agent/bbot_ingest_tool.go (bbotMaxLineBytes); the full bbot parser is not
// ported here.

var (
	bbotTokenRe = regexp.MustCompile(`^[A-Za-z0-9_.>-]{1,128}$`)
	bbotHostRe  = regexp.MustCompile(`^[a-z0-9_.-]{1,253}$`)
)

// bbotMaxLineBytes caps one line of a JSONL scanner file, its newline included.
const bbotMaxLineBytes = 64 << 10

func bbotToken(s string) string {
	if bbotTokenRe.MatchString(s) {
		return s
	}
	return ""
}
