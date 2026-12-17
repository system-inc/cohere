// Package adminwords declares `admin` and its plural `admins` as a whole name, a suffix and a segment, beside a
// dependency's Admin called and its Options.Admin set, which are the dependency's spellings, and words that open with
// the same letters.
package adminwords

import "directory"

func getAdminUser() string { // want `Identifier "getAdminUser" abbreviates "Admin"\. Use "getAdministratorUser"\.`
	return "reader"
}

func grant(name string) bool {
	admin := directory.Admin(name) // want `Identifier "admin" should not be abbreviated\. Use "administrator" or a more descriptive name\.`
	return directory.Grant(directory.Options{Admin: admin})
}

type roster struct {
	isAdmin         bool     // want `Identifier "isAdmin" should not end with "Admin"\. Use "isAdministrator"\.`
	userAdminPanel  int      // want `Identifier "userAdminPanel" abbreviates "Admin"\. Use "userAdministratorPanel"\.`
	admins          []string // want `Identifier "admins" should not be abbreviated\. Use "administrators" or a more descriptive name\.`
	administrator   string
	isAdministrator bool
	administration  int
	administered    bool
}
