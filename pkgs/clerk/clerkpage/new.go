package clerkpage

import (
	"fmt"
	"net/url"
	"strings"
)

func New(publishableKey, issuer string) (Settings, error) {
	host, err := hostOf(publishableKey)
	if err != nil {
		return Settings{}, err
	}
	issuedBy, err := url.Parse(issuer)
	if err != nil {
		return Settings{}, err
	}
	if issuedBy.Path == "" && issuedBy.Host != host {
		return Settings{}, fmt.Errorf("%w: it is for %s, and the issuer is %s", ErrAnotherInstance, host, issuedBy.Host)
	}
	return Settings{PublishableKey: publishableKey, FrontendURL: strings.TrimSuffix(issuer, "/")}, nil
}
