package igmarkets

import "testing"

func TestNew(t *testing.T) {
	if New(DemoAPIURL, "", "", "", "") == nil {
		t.Fatal("New returned nil")
	}
}
