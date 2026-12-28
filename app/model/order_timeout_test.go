package model

import "testing"

func TestValidateTradeTimeoutBounds(t *testing.T) {
	tests := []struct {
		name    string
		seconds int64
		min     int64
		wantErr bool
	}{
		{name: "default", seconds: 0, min: 180},
		{name: "minimum", seconds: 180, min: 180},
		{name: "maximum", seconds: MaxTradeTimeoutSeconds, min: 120},
		{name: "below minimum", seconds: 119, min: 120, wantErr: true},
		{name: "above maximum", seconds: MaxTradeTimeoutSeconds + 1, min: 120, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateTradeTimeout(tt.seconds, tt.min); (err != nil) != tt.wantErr {
				t.Fatalf("ValidateTradeTimeout(%d, %d) error = %v, wantErr=%t", tt.seconds, tt.min, err, tt.wantErr)
			}
		})
	}
}
