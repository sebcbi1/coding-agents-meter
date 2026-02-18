package usage

import "testing"

func TestDomainErrorFormatting(t *testing.T) {
	t.Parallel()

	err := DomainError{Kind: ErrorKindParse, Message: "bad input"}
	if err.Error() != "parse_error: bad input" {
		t.Fatalf("unexpected error string: %s", err.Error())
	}

	errNoMessage := DomainError{Kind: ErrorKindConfig}
	if errNoMessage.Error() != "config_error" {
		t.Fatalf("unexpected error string: %s", errNoMessage.Error())
	}
}

func TestDomainErrorHelpers(t *testing.T) {
	t.Parallel()

	err := NewDomainError(ErrorKindTimeout, "deadline")
	if !IsDomainErrorKind(err, ErrorKindTimeout) {
		t.Fatal("expected timeout domain error")
	}

	if IsDomainErrorKind(err, ErrorKindAuth) {
		t.Fatal("did not expect auth domain error")
	}

	var target DomainError
	if !AsDomainError(err, &target) {
		t.Fatal("expected AsDomainError success")
	}

	if target.Kind != ErrorKindTimeout {
		t.Fatalf("expected timeout kind, got %s", target.Kind)
	}
}
