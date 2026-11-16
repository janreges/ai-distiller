// Package declarations holds unexported names next to exported ones, struct
// tags, and grouped consts and vars.
package declarations

import (
	"errors"
	"strings"
)

// Role is a user's role.
type Role int

// The roles; the zero value is no role.
const (
	_ Role = iota
	// RoleReader can read.
	RoleReader
	RoleWriter // can write
	roleRoot

	// RoleAdmin can do anything.
	RoleAdmin = 99
)

// The errors of NewUser.
var (
	ErrNoName = errors.New("no name") // the name is empty
	errClosed = errors.New("closed")
)

const defaultRole = RoleReader

// Base holds the fields every record has.
type Base struct {
	ID int64 `db:"id"`
}

// User is a stored user.
type User struct {
	Base  `json:"base"`
	Name  string `json:"name" validate:"required"`
	Email string `json:"email,omitempty"`
	token string // set by login
}

// session is an unexported type.
type session struct {
	user *User
}

// NewUser returns a user with a trimmed name.
func NewUser(name string) *User {
	return &User{Name: strings.TrimSpace(name)}
}

// valid reports whether the user has a name.
func (u *User) valid() bool { return u.Name != "" }

// open starts a session for u.
func open(u *User) *session {
	return &session{user: u}
}
