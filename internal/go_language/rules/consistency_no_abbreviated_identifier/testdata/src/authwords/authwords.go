// Package authwords declares `auth`, which means authentication or authorization, beside `authn` and `authz`, which
// each mean one, and beside words that open with the same letters or hold OAuth, the protocol's own name.
package authwords

// `auth` as the whole name, a prefix and a segment names both meanings and offers no rename.
func verify(auth string) bool { // want `Identifier "auth" should not be abbreviated\. Use "authentication" or "authorization", whichever it means, or a more descriptive name\.`
	authHeader := "Bearer " + auth // want `Identifier "authHeader" should not be abbreviated\. Use "authenticationHeader" or "authorizationHeader", whichever it means\.`
	authToken := authHeader[7:]    // want `Identifier "authToken" should not be abbreviated\. Use "authenticationToken" or "authorizationToken", whichever it means\.`
	isAuth := authToken != ""      // want `Identifier "isAuth" abbreviates "Auth"\. Use "isAuthentication" or "isAuthorization", whichever it means\.`
	return isAuth
}

type route struct {
	requireAuth bool // want `Identifier "requireAuth" abbreviates "Auth"\. Use "requireAuthentication" or "requireAuthorization", whichever it means\.`
}

// `authn` and `authz` each mean one word, so each offers its one spelling as a rename.
func check(authnToken string, authzPolicy string) bool { // want `Identifier "authnToken" should not be abbreviated\. Use "authenticationToken"\.` `Identifier "authzPolicy" should not be abbreviated\. Use "authorizationPolicy"\.`
	return authnToken != "" && authzPolicy != ""
}

// Full words that open with `auth`'s letters, and OAuth, inside a name and as its first word, are no abbreviation.
type Author struct {
	authorName          string
	authority           int
	Authorization       string
	authenticated       bool
	authenticationToken string
	googleOAuthToken    string
	oAuthHeader         string
	isOAuth             bool
}

type OAuthProvider struct{ name string }

func authenticate(author Author, provider OAuthProvider) bool {
	return author.authenticated && provider.name != "" && route{}.requireAuth
}
