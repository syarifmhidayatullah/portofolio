package service

import "strings"

// techNames maps common spellings to one canonical name, so the same tech
// doesn't show up twice in the project filter ("Postgres" vs "PostgreSQL").
var techNames = map[string]string{
	"postgres":      "PostgreSQL",
	"postgresql":    "PostgreSQL",
	"grpc":          "gRPC",
	"golang":        "Go",
	"google pubsub": "Google Pub/Sub",
	"pubsub":        "Google Pub/Sub",
}

// normalizeTechs trims, canonicalizes and de-duplicates tech names.
func normalizeTechs(raw []string) []string {
	var result []string
	seen := map[string]bool{}
	for _, t := range raw {
		t = strings.TrimSpace(t)
		if name, ok := techNames[strings.ToLower(t)]; ok {
			t = name
		}
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		result = append(result, t)
	}
	return result
}
