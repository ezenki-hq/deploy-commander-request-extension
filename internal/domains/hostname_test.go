package domains

import "testing"

func TestNormalizeCanonicalHostname(t *testing.T) {
	got, err := Normalize(" EXAMPLE.COM. ")
	if err != nil || got != "example.com" {
		t.Fatalf("Normalize = %q, %v", got, err)
	}
	got, err = Normalize("bücher.example")
	if err != nil || got != "xn--bcher-kva.example" {
		t.Fatalf("IDNA Normalize = %q, %v", got, err)
	}
}

func TestNormalizeRejectsURLAndIP(t *testing.T) {
	for _, host := range []string{"https://example.com", "example.com:443", "127.0.0.1", "bad..name", "-bad.example"} {
		if _, err := Normalize(host); err == nil {
			t.Errorf("Normalize(%q) accepted", host)
		}
	}
}
