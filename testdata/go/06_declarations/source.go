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
const ( // in order of rights
	_ Role = iota
	// RoleReader can read.
	RoleReader
	RoleWriter // can write
	roleRoot

	// RoleAdmin can do anything.
	RoleAdmin       = 99
	roleBanned Role = -1
	// RoleBlocked is a ban by another name.
	RoleBlocked
)

// The steps of a login.
const (
	StepStart = iota
	stepCheck
	StepDone // logged in
)

// The units of a name's size.
const (
	_  = iota
	KB = 1 << (10 * iota)
	MB
)

// The errors of NewUser.
var (
	ErrNoName = errors.New("no name") // the name is empty
	errClosed = errors.New("closed")
)

const defaultRole = RoleReader

// The bounds of a name's length.
var MinName, maxName = nameBounds() // in runes

// The cut-offs of a short and of a long name.
const shortName, LongName = 3, 32

// The name and the token of a guest.
var GuestName, guestToken = "guest", "t0k3n" // fixed

var (
	// Users, sessions and errors counted since start.
	UserCount, sessionCount, ErrorCount int64 // never reset
)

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

// Kind names the kind of record a user is.
func (*User) Kind() string { return "user" }

// Zero is the role of a new user.
func (Role) Zero() Role { return 0 }

// open starts a session for u.
func open(u *User) *session {
	return &session{user: u}
}

func nameBounds() (int, int) { return 1, 64 }
