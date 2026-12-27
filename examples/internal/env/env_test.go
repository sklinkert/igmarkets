package env

import (
	"slices"
	"testing"
)

func TestString(t *testing.T) {
	if got := String("IGMARKETS_TEST_UNSET", "fallback"); got != "fallback" {
		t.Errorf("unset: got %q", got)
	}
	t.Setenv("IGMARKETS_TEST_SET", "value")
	if got := String("IGMARKETS_TEST_SET", "fallback"); got != "value" {
		t.Errorf("set: got %q", got)
	}
}

func TestList(t *testing.T) {
	if got := List("IGMARKETS_TEST_UNSET", []string{"x"}); !slices.Equal(got, []string{"x"}) {
		t.Errorf("unset: got %q", got)
	}
	t.Setenv("IGMARKETS_TEST_SET", "a,b")
	if got := List("IGMARKETS_TEST_SET", []string{"x"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("set: got %q", got)
	}
}
