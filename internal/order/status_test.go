package order

import "testing"

func TestStatusIsValid(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   bool
	}{
		{
			name:   "placed is valid",
			status: StatusPlaced,
			want:   true,
		},
		{
			name:   "allocated is valid",
			status: StatusAllocated,
			want:   true,
		},
		{
			name:   "shipped is valid",
			status: StatusShipped,
			want:   true,
		},
		{
			name:   "returned is valid",
			status: StatusReturned,
			want:   true,
		},
		{
			name:   "unknown status is invalid",
			status: Status("UNKNOWN"),
			want:   false,
		},
		{
			name:   "empty status is invalid",
			status: Status(""),
			want:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.status.IsValid()

			if got != test.want {
				t.Fatalf(
					"IsValid() = %v, want %v",
					got,
					test.want,
				)
			}
		})
	}
}
