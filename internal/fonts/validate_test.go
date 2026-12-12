package fonts

import "testing"

func TestValidateRejectsGarbage(t *testing.T) {
	if err := Validate([]byte("this is not a font at all"), ".ttf"); err == nil {
		t.Error("garbage TTF must be rejected")
	}
	if err := Validate([]byte("wOFF"+string(make([]byte, 40))), ".woff"); err == nil {
		t.Error("empty-table WOFF must be rejected")
	}
	if err := Validate([]byte("NOTAFONT"), ".woff2"); err == nil {
		t.Error("bad WOFF2 magic must be rejected")
	}
	if err := Validate([]byte("wOF2xxxx"), ".woff2"); err != nil {
		t.Errorf("valid WOFF2 magic should pass magic check: %v", err)
	}
	if err := Validate([]byte("x"), ".exe"); err == nil {
		t.Error("unsupported ext must be rejected")
	}
}