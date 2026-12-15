package capability

import (
	"reflect"
	"testing"
)

func TestMemorySearchTermsDropStopWordsAndDeduplicate(t *testing.T) {
	got := memorySearchTerms("Where is the LEDGER reconciled? The ledger and the supplier!")
	want := []string{"ledger", "reconciled", "supplier"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("memorySearchTerms = %v, want %v", got, want)
	}
	if got := memorySearchTerms("what is the and of"); len(got) != 0 {
		t.Fatalf("stop-word-only query terms = %v, want none", got)
	}
}

func TestMemorySearchTermsAreBounded(t *testing.T) {
	got := memorySearchTerms("alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo")
	if len(got) != memorySearchMaxTerms {
		t.Fatalf("memorySearchTerms returned %d terms, want %d", len(got), memorySearchMaxTerms)
	}
	if got[0] != "alpha" || got[len(got)-1] != "hotel" {
		t.Fatalf("memorySearchTerms order or bound = %v", got)
	}
}
