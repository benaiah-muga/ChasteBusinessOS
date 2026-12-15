package capability

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const memorySearchMaxTerms = 8

type memorySearchRow struct {
	Kind    string
	Source  *string
	Title   *string
	Content string
}

// memorySearchStopWords keeps natural-language questions from matching almost
// every policy because they contain "what", "does", or "the".
var memorySearchStopWords = map[string]struct{}{
	"a": {}, "about": {}, "all": {}, "an": {}, "and": {}, "any": {}, "are": {}, "as": {}, "at": {},
	"be": {}, "been": {}, "but": {}, "by": {}, "can": {}, "could": {}, "did": {}, "do": {}, "does": {},
	"for": {}, "from": {}, "get": {}, "give": {}, "had": {}, "has": {}, "have": {}, "how": {}, "i": {},
	"if": {}, "in": {}, "into": {}, "is": {}, "it": {}, "its": {}, "me": {}, "my": {}, "need": {},
	"no": {}, "not": {}, "of": {}, "on": {}, "or": {}, "our": {}, "please": {}, "say": {}, "show": {},
	"tell": {}, "that": {}, "the": {}, "their": {}, "them": {}, "then": {}, "there": {}, "these": {},
	"they": {}, "this": {}, "to": {}, "us": {}, "want": {}, "was": {}, "we": {}, "were": {}, "what": {},
	"when": {}, "where": {}, "which": {}, "who": {}, "why": {}, "will": {}, "with": {}, "would": {},
	"you": {}, "your": {},
}

func memorySearchTerms(query string) []string {
	fields := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := make(map[string]struct{}, len(fields))
	terms := make([]string, 0, len(fields))
	for _, field := range fields {
		if utf8.RuneCountInString(field) < 2 {
			continue
		}
		if _, stop := memorySearchStopWords[field]; stop {
			continue
		}
		if _, duplicate := seen[field]; duplicate {
			continue
		}
		seen[field] = struct{}{}
		terms = append(terms, field)
		if len(terms) == memorySearchMaxTerms {
			break
		}
	}
	return terms
}

// searchMemories keeps the deterministic text path useful until the embedding
// pipeline is wired. Multi-word questions match documents that contain the
// meaningful terms, ranked by how many terms they contain.
func searchMemories(ctx context.Context, tx pgx.Tx, orgID, query string, limit int64) ([]memorySearchRow, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	terms := memorySearchTerms(query)
	if len(terms) == 0 {
		needle := "%" + strings.NewReplacer("%", "", "_", "").Replace(query) + "%"
		rows, err := tx.Query(ctx, `
			SELECT kind, source, metadata->>'title', content
			FROM memories
			WHERE org_id = $1::uuid AND content ILIKE $2
			ORDER BY created_at DESC
			LIMIT $3`, orgID, needle, limit)
		if err != nil {
			return nil, err
		}
		return scanMemorySearchRows(rows)
	}
	rows, err := tx.Query(ctx, `
		WITH terms AS (SELECT unnest($2::text[]) AS term)
		SELECT m.kind, m.source, m.metadata->>'title', m.content
		FROM memories m
		WHERE m.org_id = $1::uuid
		  AND EXISTS (
		      SELECT 1 FROM terms t
		      WHERE m.content ILIKE '%' || t.term || '%'
		         OR COALESCE(m.metadata->>'title', '') ILIKE '%' || t.term || '%'
		  )
		ORDER BY (
		    SELECT count(*) FROM terms t
		    WHERE m.content ILIKE '%' || t.term || '%'
		       OR COALESCE(m.metadata->>'title', '') ILIKE '%' || t.term || '%'
		) DESC, m.created_at DESC
		LIMIT $3`, orgID, terms, limit)
	if err != nil {
		return nil, err
	}
	return scanMemorySearchRows(rows)
}

func scanMemorySearchRows(rows pgx.Rows) ([]memorySearchRow, error) {
	defer rows.Close()
	results := make([]memorySearchRow, 0)
	for rows.Next() {
		var result memorySearchRow
		if err := rows.Scan(&result.Kind, &result.Source, &result.Title, &result.Content); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, rows.Err()
}
