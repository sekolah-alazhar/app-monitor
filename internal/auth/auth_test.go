package auth

import (
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	ok := []string{"MonitorKuat123", "RahasiaServer99", "Pudin#2026Aman"}
	bad := []string{"pendek1A", "tanpabesar123", "TANPAKECIL123", "TanpaAngkaSama"}

	for _, pw := range ok {
		if err := ValidatePassword(pw); err != nil {
			t.Errorf("%q seharusnya valid, dapat: %v", pw, err)
		}
	}
	for _, pw := range bad {
		if err := ValidatePassword(pw); err == nil {
			t.Errorf("%q seharusnya ditolak", pw)
		}
	}
}

func TestHashVerify(t *testing.T) {
	hash, err := Hash("MonitorKuat123")
	if err != nil {
		t.Fatalf("hash gagal: %v", err)
	}
	if hash == "MonitorKuat123" {
		t.Fatal("hash tidak boleh sama dengan plaintext")
	}
	if err := Verify(hash, "MonitorKuat123"); err != nil {
		t.Errorf("password benar ditolak: %v", err)
	}
	if err := Verify(hash, "MonitorKuat124"); err == nil {
		t.Error("password salah diterima")
	}
}

func TestHashRejectsTooLong(t *testing.T) {
	long := strings.Repeat("a", 73)
	if _, err := Hash(long); err == nil {
		t.Error("password >72 byte seharusnya ditolak (bcrypt memotong)")
	}
}

func TestRandomPasswordMeetsPolicy(t *testing.T) {
	for i := 0; i < 20; i++ {
		pw, err := RandomPassword(16)
		if err != nil {
			t.Fatalf("gagal membuat password: %v", err)
		}
		if len(pw) != 16 {
			t.Errorf("panjang %d, mau 16", len(pw))
		}
		if err := ValidatePassword(pw); err != nil {
			t.Errorf("password acak tidak memenuhi kebijakan: %q (%v)", pw, err)
		}
	}
}

func TestConstantTimeEqual(t *testing.T) {
	if !ConstantTimeEqual("abc", "abc") {
		t.Error("string sama seharusnya true")
	}
	if ConstantTimeEqual("abc", "abd") {
		t.Error("string beda seharusnya false")
	}
}
