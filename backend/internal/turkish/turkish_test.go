package turkish

import "testing"

func TestEqualFold(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"İstanbul", "istanbul", true},
		{"DİYARBAKIR", "Diyarbakır", true},
		{"Istanbul", "İstanbul", false},
		{"Ankara", "Adana", false},
	}
	for _, tt := range tests {
		if got := EqualFold(tt.a, tt.b); got != tt.want {
			t.Errorf("EqualFold(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}
