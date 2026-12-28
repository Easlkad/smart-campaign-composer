package content

import (
	"strings"
	"testing"
)

func TestMeasureSMS(t *testing.T) {
	tests := []struct {
		name, text string
		want       SMSSize
	}{
		{"160 plain characters", strings.Repeat("a", 160), SMSSize{"GSM-7", 1}},
		{"161 plain characters", strings.Repeat("a", 161), SMSSize{"GSM-7", 2}},
		{"ö and ü are in the GSM alphabet", strings.Repeat("ö", 80) + strings.Repeat("ü", 80), SMSSize{"GSM-7", 1}},
		{"euro sign takes two places", strings.Repeat("a", 159) + "€", SMSSize{"GSM-7", 2}},
		{"70 characters with a ş", strings.Repeat("a", 69) + "ş", SMSSize{"UCS-2", 1}},
		{"71 characters with a ş", strings.Repeat("a", 70) + "ş", SMSSize{"UCS-2", 2}},
		{"160 characters with a ğ", strings.Repeat("a", 159) + "ğ", SMSSize{"UCS-2", 3}},
		{"spanish á is not in the alphabet", "Rebajas más grandes", SMSSize{"UCS-2", 1}},
		{"emoji takes two places", strings.Repeat("a", 69) + "🎉", SMSSize{"UCS-2", 2}},
		{"emoji is not split between parts", strings.Repeat("a", 66) + "🎉" + strings.Repeat("a", 66), SMSSize{"UCS-2", 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MeasureSMS(tt.text); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
