// Package declarations holds unexported names next to exported ones.
package declarations

import "strings"

// User is a stored user.
type User struct {
	Name  string
	Email string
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
