package usage

import "fmt"

type DomainError struct {
	Kind    ErrorKind
	Message string
}

func (e DomainError) Error() string {
	if e.Message == "" {
		return string(e.Kind)
	}
	return fmt.Sprintf("%s: %s", e.Kind, e.Message)
}

func NewDomainError(kind ErrorKind, message string) error {
	return DomainError{Kind: kind, Message: message}
}

func IsDomainErrorKind(err error, kind ErrorKind) bool {
	var domainErr DomainError
	if !AsDomainError(err, &domainErr) {
		return false
	}
	return domainErr.Kind == kind
}

func AsDomainError(err error, target *DomainError) bool {
	if err == nil || target == nil {
		return false
	}

	value, ok := err.(DomainError)
	if !ok {
		return false
	}

	*target = value
	return true
}
