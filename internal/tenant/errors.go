package tenant

import "errors"

var ErrNotFound = errors.New("tenant not found")
var ErrInvalidInput = errors.New("invalid tenant input")
