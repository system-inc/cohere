// Package authwords declares `auth`, which has two meanings, `authn` and `authz`, which have one, and words that
// open with its letters or hold OAuth, which are none.
package authwords

func verify(auth string) bool { // want `Identifier "auth" should not be abbreviated\. Use "authentication" or "authorization", whichever it means, or a more descriptive name\.`
	authHeader := auth         // want `Identifier "authHeader" should not be abbreviated\. Use "authenticationHeader" or "authorizationHeader", whichever it means\.`
	isAuth := authHeader != "" // want `Identifier "isAuth" abbreviates "Auth"\. Use "isAuthentication" or "isAuthorization", whichever it means\.`
	return isAuth
}

func check(authnToken string, authzPolicy string) bool { // want `"authnToken" should not be abbreviated\. Use "authenticationToken"\.` `"authzPolicy" should not be abbreviated\. Use "authorizationPolicy"\.`
	return authnToken == authzPolicy
}

type Author struct {
	authorName       string
	authority        int
	Authorization    string
	googleOAuthToken string
	oAuthHeader      string
}

type OAuthProvider struct{ Author }
