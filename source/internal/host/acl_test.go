package host

import "testing"

func TestBroadPrincipals(t *testing.T) {
	sddl := "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)(A;OICI;0x1301bf;;;AU)(A;;FA;;;WD)(D;;FA;;;BU)"
	got := BroadPrincipals(sddl)
	want := []string{"Users", "Authenticated Users", "Everyone"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if got := BroadPrincipals("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"); len(got) != 0 {
		t.Fatalf("private ACL flagged: %v", got)
	}
}
