package middleware

import "testing"

func TestNullIfEmpty(t *testing.T) {
	if got := nullIfEmpty(""); got != nil {
		t.Fatalf("nullIfEmpty(\"\") = %q, want nil", *got)
	}
	got := nullIfEmpty("bob")
	if got == nil || *got != "bob" {
		t.Fatalf("nullIfEmpty(\"bob\") = %v, want pointer to \"bob\"", got)
	}
}
