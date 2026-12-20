package monitoring

import "testing"

func TestHeapBytes(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
	}{{"4G", 4 << 30}, {"512m", 512 << 20}, {"42", 42}, {"", 0}, {"-1G", 0}, {"9999999999999999T", 0}} {
		if got := heapBytes(tc.in); got != tc.want {
			t.Errorf("heapBytes(%q)=%d want %d", tc.in, got, tc.want)
		}
	}
}
