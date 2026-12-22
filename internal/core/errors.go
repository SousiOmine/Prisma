package core

import "errors"

// ErrNotFound is matched by errors.Is for missing memos, notebooks and
// libraries. Callers such as the CLI use it instead of matching Japanese
// message text.
var ErrNotFound = errors.New("not found")

// notFoundError keeps the user-facing Japanese message while still matching
// ErrNotFound through errors.Is.
type notFoundError string

func (e notFoundError) Error() string        { return string(e) }
func (e notFoundError) Is(target error) bool { return target == ErrNotFound }
