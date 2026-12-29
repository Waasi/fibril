package clerk_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2/jwt"

	"github.com/waasi/fibril/pkgs/clerk"
	"github.com/waasi/fibril/pkgs/clerk/clerktest"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/models/auth"
)

var errOffline = errors.New("offline")

type member struct {
	ID      models.ID
	ClerkID string
	Email   string
}

type members struct {
	mutex  sync.Mutex
	stored map[string]member
	err    error
	stuck  error
}

type fixture struct {
	*testing.T
	fake     *clerktest.Clerk
	members  *members
	provider clerk.Provider[member]
}

func (members *members) IDOf(user member) models.ID { return user.ID }

func (members *members) FindByClerkID(_ context.Context, clerkID string) (member, error) {
	members.mutex.Lock()
	defer members.mutex.Unlock()
	if members.err != nil {
		return member{}, members.err
	}
	found, isKnown := members.stored[clerkID]
	if !isKnown {
		return member{}, models.ErrNotFound
	}
	return found, nil
}

func (members *members) SaveClerkUser(_ context.Context, clerkID, email string) (member, error) {
	members.mutex.Lock()
	defer members.mutex.Unlock()
	if members.err != nil {
		return member{}, members.err
	}
	user, isKnown := members.stored[clerkID]
	if !isKnown {
		user = member{ID: models.ID("local-" + clerkID), ClerkID: clerkID}
	}
	user.Email = email
	members.stored[clerkID] = user
	return user, nil
}

func (members *members) DeleteByClerkID(_ context.Context, clerkID string) error {
	members.mutex.Lock()
	defer members.mutex.Unlock()
	if members.err != nil {
		return members.err
	}
	if _, isKnown := members.stored[clerkID]; !isKnown {
		return models.ErrNotFound
	}
	if members.stuck != nil {
		return members.stuck
	}
	delete(members.stored, clerkID)
	return nil
}

func (members *members) all() map[string]member {
	members.mutex.Lock()
	defer members.mutex.Unlock()
	return maps.Clone(members.stored)
}

func newFixture(t *testing.T, changes ...func(*clerk.Settings)) fixture {
	t.Helper()
	fake := clerktest.New()
	fake.SaveUser("user_ada", "ada@example.com")
	people := &members{stored: map[string]member{}}
	settings := fake.Settings()
	for _, change := range changes {
		change(&settings)
	}
	provider, err := clerk.New(people, settings)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{t, fake, people, provider}
}

func (fixture fixture) bearer(token string) (auth.Identity[member], error) {
	return fixture.provider.Authenticate(fixture.Context(), auth.Credentials{Bearer: token})
}

func (fixture fixture) cookie(token string) (auth.Identity[member], error) {
	return fixture.provider.Authenticate(fixture.Context(), auth.Credentials{Cookies: map[string]string{clerk.SessionCookie: token}})
}

func (fixture fixture) receive(webhook clerktest.Webhook) error {
	return fixture.provider.Receive(fixture.Context(), webhook.Header.Get, webhook.Body)
}

func TestSessionTokensSignPeopleIn(t *testing.T) {
	for _, bits := range []int{2048, 3072} {
		fixture := newFixture(t)
		fixture.fake.AddKey(t, "ins_second", bits)
		token := clerktest.NewToken("user_ada")
		signed := fixture.fake.Sign(t, token)
		for kind, send := range map[auth.Kind]func(string) (auth.Identity[member], error){auth.APISession: fixture.bearer, auth.PageSession: fixture.cookie} {
			identity, err := send(signed)
			session := identity.Session
			if err != nil || identity.User.Email != "ada@example.com" || session.UserID != identity.User.ID || session.FamilyID != "sess_user_ada" || session.ID == "" || session.Kind != kind || !session.IsActive(time.Now()) || session.CreatedAt.Unix() != token.IssuedAt.Unix() {
				t.Errorf("%d bits, %s: got %+v, %v", bits, kind, identity, err)
			}
		}
		if stored := fixture.members.all(); len(stored) != 1 {
			t.Errorf("stored %+v", stored)
		}
	}
}

func TestWrongTokensSignNobodyIn(t *testing.T) {
	fixture := newFixture(t)
	other := clerktest.New()
	other.AddKey(t, clerktest.FirstKey, 2048)
	refused := map[string]func(*clerktest.Token){
		"expired":         func(token *clerktest.Token) { token.ExpiresAt = time.Now().Add(-time.Minute) },
		"another issuer":  func(token *clerktest.Token) { token.Issuer = "https://clerk.other.test" },
		"unlisted page":   func(token *clerktest.Token) { token.Party = "https://evil.test" },
		"no page":         func(token *clerktest.Token) { token.Party = "" },
		"pending":         func(token *clerktest.Token) { token.Status = "pending" },
		"a JWT template":  func(token *clerktest.Token) { token.Category = "cl_B7d4PD222AAA" },
		"an OAuth token":  func(token *clerktest.Token) { token.Type = "at+jwt" },
		"no user":         func(token *clerktest.Token) { token.UserID = "" },
		"no session":      func(token *clerktest.Token) { token.SessionID = "" },
		"no expiry":       func(token *clerktest.Token) { token.ExpiresAt = time.Time{} },
		"no issue time":   func(token *clerktest.Token) { token.IssuedAt = time.Time{} },
		"an unknown user": func(token *clerktest.Token) { token.UserID = "user_nobody" },
	}
	tokens := map[string]string{"empty": "", "garbage": "a.b.c", "another instance": other.Sign(t, clerktest.NewToken("user_ada"))}
	for name, change := range refused {
		token := clerktest.NewToken("user_ada")
		change(&token)
		tokens[name] = fixture.fake.Sign(t, token)
	}
	signed := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
	tokens["changed"] = signed[:len(signed)-8] + "AAAAAAAA"
	tokens["unsigned"] = "eyJhbGciOiJub25lIn0." + strings.Split(signed, ".")[1] + "."
	for name, token := range tokens {
		if identity, err := fixture.bearer(token); !errors.Is(err, models.ErrNotFound) {
			t.Errorf("%s in the header: got %+v, %v", name, identity, err)
		}
		if identity, err := fixture.cookie(token); !errors.Is(err, models.ErrNotFound) {
			t.Errorf("%s in the cookie: got %+v, %v", name, identity, err)
		}
	}
	if stored := fixture.members.all(); len(stored) != 0 {
		t.Errorf("stored %+v", stored)
	}
}

func TestTokensWithoutAPageNeedTheSetting(t *testing.T) {
	fixture := newFixture(t, func(settings *clerk.Settings) { settings.AcceptsMissingParty = true })
	token := clerktest.NewToken("user_ada")
	token.Party = ""
	if _, err := fixture.bearer(fixture.fake.Sign(t, token)); err != nil {
		t.Errorf("no page: got %v", err)
	}
	token.Party = "https://evil.test"
	if _, err := fixture.bearer(fixture.fake.Sign(t, token)); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("an unlisted page: got %v", err)
	}
}

func TestTokensWithoutACategoryAreAccepted(t *testing.T) {
	fixture := newFixture(t)
	token := clerktest.NewToken("user_ada")
	if token.Category != jwt.SessionTokenCategory {
		t.Errorf("tokens for tests have the category %q", token.Category)
	}
	token.Category = ""
	if _, err := fixture.bearer(fixture.fake.Sign(t, token)); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestAProxyCanBeTheIssuer(t *testing.T) {
	const proxy = "https://example.test/__clerk"
	fixture := newFixture(t, func(settings *clerk.Settings) { settings.Issuer = proxy })
	token := clerktest.NewToken("user_ada")
	if _, err := fixture.bearer(fixture.fake.Sign(t, token)); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("the instance's own issuer: got %v", err)
	}
	token.Issuer = proxy
	if _, err := fixture.bearer(fixture.fake.Sign(t, token)); err != nil {
		t.Errorf("the proxy: got %v", err)
	}
}

func TestTheCookieIsOnlyReadWhenAsked(t *testing.T) {
	fixture := newFixture(t)
	signed := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
	both := auth.Credentials{Bearer: "wrong", Cookies: map[string]string{clerk.SessionCookie: signed}}
	if _, err := fixture.provider.Authenticate(t.Context(), both); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("a wrong bearer token fell back to the cookie: %v", err)
	}
	headerOnly := newFixture(t, func(settings *clerk.Settings) { settings.ReadsCookie = false })
	if _, err := headerOnly.cookie(headerOnly.fake.Sign(t, clerktest.NewToken("user_ada"))); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("the cookie was read: %v", err)
	}
}

func TestTheClockMayDifferALittle(t *testing.T) {
	fixture := newFixture(t)
	token := clerktest.NewToken("user_ada")
	token.ExpiresAt = time.Now().Add(-2 * time.Second)
	if identity, err := fixture.bearer(fixture.fake.Sign(t, token)); err != nil || !identity.Session.IsActive(time.Now()) {
		t.Errorf("got %+v, %v", identity, err)
	}
}

func TestKeysAreFetchedOnlyForNewOnes(t *testing.T) {
	fixture := newFixture(t)
	first := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
	var requests sync.WaitGroup
	for range 20 {
		requests.Go(func() {
			if _, err := fixture.bearer(first); err != nil {
				t.Error(err)
			}
		})
	}
	requests.Wait()
	if reads := fixture.fake.KeyReads(); reads != 1 {
		t.Errorf("%d reads for one key", reads)
	}
	stranger := clerktest.New()
	stranger.AddKey(t, "ins_forged", 2048)
	for range 5 {
		if _, err := fixture.bearer(stranger.Sign(t, clerktest.NewToken("user_ada"))); !errors.Is(err, models.ErrNotFound) {
			t.Errorf("a forged key: got %v", err)
		}
	}
	if reads := fixture.fake.KeyReads(); reads != 1 {
		t.Errorf("%d reads after forged tokens", reads)
	}
}

func TestFailuresToReachClerkAreNotSignedOut(t *testing.T) {
	fixture := newFixture(t)
	signed := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
	fixture.fake.Intercept(func(string) error { return errOffline })
	for range 2 {
		if _, err := fixture.bearer(signed); !errors.Is(err, errOffline) || errors.Is(err, models.ErrNotFound) {
			t.Errorf("no keys: got %v", err)
		}
	}
	if reads := fixture.fake.KeyReads(); reads != 1 {
		t.Errorf("%d reads while Clerk is offline", reads)
	}
	online := newFixture(t)
	online.members.err = errOffline
	if _, err := online.bearer(online.fake.Sign(t, clerktest.NewToken("user_ada"))); !errors.Is(err, errOffline) {
		t.Errorf("no store: got %v", err)
	}
}

func TestAUserDeletedDuringTheFirstRequestStaysDeleted(t *testing.T) {
	fixture := newFixture(t)
	signed := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
	fixture.deleteAfterTheFirstRead()
	if _, err := fixture.bearer(signed); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("got %v", err)
	}
	if stored := fixture.members.all(); len(stored) != 0 {
		t.Errorf("stored %+v", stored)
	}
}

func (fixture fixture) deleteAfterTheFirstRead() {
	var once sync.Once
	fixture.fake.Intercept(func(path string) error {
		if strings.HasSuffix(path, "user_ada") {
			once.Do(func() { fixture.fake.DeleteUser("user_ada") })
		}
		return nil
	})
}

func TestAFailedRemovalIsNotHidden(t *testing.T) {
	fixture := newFixture(t)
	signed := fixture.fake.Sign(t, clerktest.NewToken("user_ada"))
	fixture.members.stuck = errOffline
	fixture.deleteAfterTheFirstRead()
	if _, err := fixture.bearer(signed); !errors.Is(err, errOffline) || errors.Is(err, models.ErrNotFound) {
		t.Errorf("a request: got %v", err)
	}
	hooked := newFixture(t)
	created := hooked.fake.Event(t, "user.created", "user_ada")
	hooked.members.stuck = errOffline
	hooked.deleteAfterTheFirstRead()
	if err := hooked.receive(created); !errors.Is(err, errOffline) || errors.Is(err, models.ErrNotFound) {
		t.Errorf("a webhook: got %v", err)
	}
	hooked.members.stuck = nil
	if err := hooked.receive(created); err != nil || len(hooked.members.all()) != 0 {
		t.Errorf("the webhook sent again: got %+v, %v", hooked.members.all(), err)
	}
}

func TestAnEmailChangedDuringTheFirstRequestIsStored(t *testing.T) {
	fixture := newFixture(t)
	var once sync.Once
	fixture.fake.Intercept(func(path string) error {
		if strings.HasSuffix(path, "user_ada") {
			once.Do(func() { fixture.fake.SaveUser("user_ada", "countess@example.com") })
		}
		return nil
	})
	identity, err := fixture.bearer(fixture.fake.Sign(t, clerktest.NewToken("user_ada")))
	if err != nil || identity.User.Email != "countess@example.com" {
		t.Errorf("got %+v, %v", identity, err)
	}
}

func TestWebhooksKeepUsersCurrent(t *testing.T) {
	fixture := newFixture(t)
	if err := fixture.receive(fixture.fake.Event(t, "user.created", "user_ada")); err != nil || fixture.members.all()["user_ada"].Email != "ada@example.com" {
		t.Fatalf("created: got %+v, %v", fixture.members.all(), err)
	}
	fixture.fake.SaveUser("user_ada", "countess@example.com")
	updated := fixture.fake.Event(t, "user.updated", "user_ada")
	for range 2 {
		if err := fixture.receive(updated); err != nil || fixture.members.all()["user_ada"].Email != "countess@example.com" {
			t.Errorf("updated: got %+v, %v", fixture.members.all(), err)
		}
	}
	fixture.fake.SaveUnverifiedUser("user_ada", "admin@example.com")
	if err := fixture.receive(updated); err != nil || fixture.members.all()["user_ada"].Email != "" {
		t.Errorf("an unverified email: got %+v, %v", fixture.members.all(), err)
	}
	if err := fixture.receive(fixture.fake.Event(t, "session.created", "sess_ada")); err != nil || len(fixture.members.all()) != 1 {
		t.Errorf("another event: got %+v, %v", fixture.members.all(), err)
	}
	deleted := fixture.fake.Event(t, "user.deleted", "user_ada")
	for range 2 {
		if err := fixture.receive(deleted); err != nil || len(fixture.members.all()) != 0 {
			t.Errorf("deleted: got %+v, %v", fixture.members.all(), err)
		}
	}
}

func TestAnUpdateOfAUserClerkDoesNotKnowChangesNothing(t *testing.T) {
	fixture := newFixture(t)
	if err := fixture.receive(fixture.fake.Event(t, "user.created", "user_ada")); err != nil {
		t.Fatal(err)
	}
	fixture.fake.DeleteUser("user_ada")
	if err := fixture.receive(fixture.fake.Event(t, "user.updated", "user_ada")); err != nil || len(fixture.members.all()) != 1 {
		t.Errorf("got %+v, %v", fixture.members.all(), err)
	}
}

func TestWebhooksThatFailAreSentAgain(t *testing.T) {
	fixture := newFixture(t)
	event := fixture.fake.Event(t, "user.created", "user_ada")
	fixture.fake.Intercept(func(string) error { return errOffline })
	if err := fixture.receive(event); !errors.Is(err, errOffline) || errors.Is(err, auth.ErrInvalidWebhook) {
		t.Errorf("got %v", err)
	}
	fixture.members.err = errOffline
	if err := fixture.receive(fixture.fake.Event(t, "user.deleted", "user_ada")); !errors.Is(err, errOffline) {
		t.Errorf("got %v", err)
	}
}

func TestOnlySignedAndRecentWebhooksAreRead(t *testing.T) {
	fixture := newFixture(t)
	body := fixture.fake.Event(t, "user.created", "user_ada").Body
	unsigned := clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now(), body)
	unsigned.Header.Del("Svix-Signature")
	changed := clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now(), body)
	changed.Body = []byte(strings.Replace(string(body), "ada", "eve", 1))
	noUser := fixture.fake.Event(t, "user.deleted", "")
	noVersion := clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now(), body)
	noVersion.Header.Set("Svix-Signature", strings.TrimPrefix(noVersion.Header.Get("Svix-Signature"), "v1,"))
	refused := map[string]clerktest.Webhook{
		"unsigned":       unsigned,
		"no version":     noVersion,
		"changed":        changed,
		"another secret": clerktest.SignEvent(t, "whsec_b3RoZXI=", time.Now(), body),
		"old":            clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now().Add(-6*time.Minute), body),
		"from later":     clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now().Add(6*time.Minute), body),
		"not JSON":       clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now(), []byte("hello")),
		"no user":        noUser,
	}
	for name, webhook := range refused {
		if err := fixture.receive(webhook); !errors.Is(err, auth.ErrInvalidWebhook) || len(fixture.members.all()) != 0 {
			t.Errorf("%s: got %+v, %v", name, fixture.members.all(), err)
		}
	}
	several := clerktest.SignEvent(t, clerktest.WebhookSecret, time.Now(), body)
	several.Header.Set("Svix-Signature", "v1,b3RoZXI= v2,b3RoZXI= "+several.Header.Get("Svix-Signature"))
	if err := fixture.receive(several); err != nil || len(fixture.members.all()) != 1 {
		t.Errorf("several signatures: got %v", err)
	}
	off := newFixture(t, func(settings *clerk.Settings) { settings.WebhookSecret = "" })
	if err := off.receive(clerktest.SignEvent(t, "whsec_", time.Now(), body)); !errors.Is(err, clerk.ErrWebhooksOff) {
		t.Errorf("no secret: got %v", err)
	}
}

func TestWrongSettingsAreNamed(t *testing.T) {
	wrong := map[string][]func(*clerk.Settings){
		"Issuer": {
			func(settings *clerk.Settings) { settings.Issuer = "" },
			func(settings *clerk.Settings) { settings.Issuer = "http://clerk.example.test" },
			func(settings *clerk.Settings) { settings.Issuer = "https://ada:secret@clerk.example.test" },
			func(settings *clerk.Settings) { settings.Issuer = "https://clerk.example.test/?a=b" },
			func(settings *clerk.Settings) { settings.Issuer = "https://clerk.example.test/#a" },
		},
		"SecretKey": {
			func(settings *clerk.Settings) { settings.SecretKey = "" },
			func(settings *clerk.Settings) { settings.SecretKey = "pk_test_private" },
			func(settings *clerk.Settings) { settings.SecretKey = "sk_live_private" },
		},
		"PublishableKey": {
			func(settings *clerk.Settings) { settings.PublishableKey = "" },
			func(settings *clerk.Settings) { settings.PublishableKey = "pk_test_nope" },
			func(settings *clerk.Settings) { settings.Issuer = "https://other.example.test/" },
		},
		"WebhookSecret": {
			func(settings *clerk.Settings) { settings.WebhookSecret = "whsec_" },
			func(settings *clerk.Settings) { settings.WebhookSecret = "c2VjcmV0" },
		},
		"AuthorizedParties": {
			func(settings *clerk.Settings) { settings.AuthorizedParties = nil },
			func(settings *clerk.Settings) { settings.AuthorizedParties = []string{"https://example.com/app"} },
		},
	}
	for name, changes := range wrong {
		for index, change := range changes {
			settings := clerktest.New().Settings()
			change(&settings)
			_, err := clerk.New(&members{}, settings)
			if invalid, _ := errors.AsType[clerk.InvalidSetting](err); invalid.Name != name || !strings.HasPrefix(err.Error(), name+": ") || strings.Contains(err.Error(), "private") {
				t.Errorf("%s %d: got %v", name, index, err)
			}
		}
	}
	newFixture(t, func(settings *clerk.Settings) { settings.AuthorizedParties, settings.AcceptsMissingParty = nil, true })
	newFixture(t, func(settings *clerk.Settings) { settings.PublishableKey, settings.ReadsCookie = "", false })
	page := newFixture(t).provider.Page()
	if page.PublishableKey != clerktest.PublishableKey || page.FrontendURL != clerktest.Issuer {
		t.Errorf("the pages get %+v", page)
	}
	slash := newFixture(t, func(settings *clerk.Settings) { settings.Issuer += "/" })
	if _, err := slash.bearer(slash.fake.Sign(t, clerktest.NewToken("user_ada"))); err != nil {
		t.Errorf("an issuer with a slash: got %v", err)
	}
}
