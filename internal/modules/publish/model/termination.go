package model

import (
	"unicode/utf8"
)

type Cancellation struct {
	ExpectedRevision uint64 `json:"expected_revision,string"`
	Reason           string `json:"reason"`
}

func (c Cancellation) Valid() bool {
	return c.ExpectedRevision > 0 && utf8.RuneCountInString(c.Reason) <= 200
}
