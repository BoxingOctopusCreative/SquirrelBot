package domain

import "errors"

// Kind says who has to act on a failure, so a caller can pick a response, such as an
// HTTP status, without matching the message. The message is still what people read.
type Kind int

const (
	KindUnknown  Kind = iota
	KindInvalid       // the request or the server's settings need changing
	KindInternal      // SquirrelBot's own storage failed
	KindUpstream      // Discord refused or failed
)

type kindError struct {
	kind Kind
	msg  string
}

func (e *kindError) Error() string { return e.msg }

// Invalid is a failure the person can fix by changing what they asked for.
func Invalid(msg string) error { return &kindError{kind: KindInvalid, msg: msg} }

// Internal is a failure in SquirrelBot's own storage.
func Internal(msg string) error { return &kindError{kind: KindInternal, msg: msg} }

// Upstream is a failure on Discord's side, or one Discord reported.
func Upstream(msg string) error { return &kindError{kind: KindUpstream, msg: msg} }

// KindOf reports the kind of err, or KindUnknown when it has none.
func KindOf(err error) Kind {
	var k *kindError
	if errors.As(err, &k) {
		return k.kind
	}
	return KindUnknown
}
