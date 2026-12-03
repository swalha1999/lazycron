package cron

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// stableIDs hands out deterministic ids for crontab lines that carry no
// @id: marker, so the same crontab parses to the same ids every time and
// `lazycron rm <id>` can find a job that `lazycron ls` listed.
type stableIDs struct {
	seen map[string]int // occurrences of each source text so far
}

func newStableIDs() *stableIDs {
	return &stableIDs{seen: map[string]int{}}
}

// next returns the id for the given source text (the trimmed job line, plus
// its name comment when there is one). Identical texts get distinct ids by
// mixing in how many times the text has appeared before.
func (s *stableIDs) next(source string) string {
	occurrence := s.seen[source]
	s.seen[source]++
	sum := sha256.Sum256([]byte(source + "\x00" + strconv.Itoa(occurrence)))
	return hex.EncodeToString(sum[:4])
}
