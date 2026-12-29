package password_test

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/waasi/fibril/pkgs/models/auth"
	"github.com/waasi/fibril/pkgs/password"
)

var cheapest = map[string]password.Cost{
	password.Argon2id: cheap,
	password.Bcrypt:   {Passes: 4},
	password.PBKDF2:   {Passes: 1},
}

func (fixture fixture) hashOf(email string) string {
	fixture.t.Helper()
	user, userErr := fixture.members.FindByEmail(fixture.t.Context(), email)
	hash, hashErr := fixture.stores.Passwords.Find(fixture.t.Context(), user.ID)
	if err := errors.Join(userErr, hashErr); err != nil {
		fixture.t.Fatal(err)
	}
	return hash
}

func (fixture fixture) saveHash(email, hash string) {
	fixture.t.Helper()
	user, userErr := fixture.members.FindByEmail(fixture.t.Context(), email)
	if err := errors.Join(userErr, fixture.stores.Passwords.Save(fixture.t.Context(), user.ID, hash)); err != nil {
		fixture.t.Fatal(err)
	}
}

func newHasherWith(t *testing.T, algorithm string, cost password.Cost) password.Hasher {
	t.Helper()
	hasher, err := password.NewHasherWith(algorithm, cost)
	if err != nil {
		t.Fatal(err)
	}
	return hasher
}

func pbkdf2Hash(t *testing.T, iterations int, salt, key string) string {
	t.Helper()
	decoded, err := hex.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("$pbkdf2-sha256$i=%d,l=%d$%s$%s", iterations, len(decoded), base64.RawStdEncoding.EncodeToString([]byte(salt)), base64.RawStdEncoding.EncodeToString(decoded))
}

func TestEveryAlgorithmHashesWithItsDefaultCost(t *testing.T) {
	t.Parallel()
	for algorithm, prefix := range map[string]string{
		"":              "$argon2id$v=19$m=19456,t=2,p=1$",
		password.Bcrypt: "$2a$12$",
		password.PBKDF2: "$pbkdf2-sha256$i=600000,l=32$",
	} {
		hasher := newHasherWith(t, algorithm, password.Cost{})
		if hash, err := hasher.Hash(t.Context(), "correct horse"); err != nil || !strings.HasPrefix(hash, prefix) || hasher.IsOutdated(hash) {
			t.Errorf("%q: got %s, %v", algorithm, hash, err)
		}
	}
}

func TestEveryAlgorithmSaltsAndVerifiesItsHashes(t *testing.T) {
	t.Parallel()
	for algorithm, cost := range cheapest {
		hasher := newHasherWith(t, algorithm, cost)
		first, firstErr := hasher.Hash(t.Context(), "correct horse")
		second, secondErr := hasher.Hash(t.Context(), "correct horse")
		if err := errors.Join(firstErr, secondErr); err != nil || first == second {
			t.Errorf("%s: got %s and %s, %v", algorithm, first, second, err)
		}
		for attempt, want := range map[string]bool{"correct horse": true, "Correct horse": false, "correct horse ": false, "": false} {
			if got, err := hasher.Verify(t.Context(), first, attempt); err != nil || got != want {
				t.Errorf("%s with %q: got %v, %v", algorithm, attempt, got, err)
			}
		}
	}
}

func TestHashesOfEveryAlgorithmAreVerifiedWhateverIsChosen(t *testing.T) {
	t.Parallel()
	const bcryptHash = "$10$XajjQvNhvvRt5GSeFk1xFeyqRrsxkhBkUiQeg0dt.wU1qD4aFDcga"
	references := map[string]string{
		"$2a" + bcryptHash: "allmine",
		"$2b" + bcryptHash: "allmine",
		"$2y" + bcryptHash: "allmine",
		pbkdf2Hash(t, 1, "salt", "55ac046e56e3089fec1691c22544b605f94185216dde0465e68b9d57c20dacbc49ca9cccf179b645991664b39d77ef317c71b845b1e30bd509112041d3a19783"): "passwd",
		pbkdf2Hash(t, 4096, "salt", "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"):                                                              "password",
		"$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc":                                                                     "password",
	}
	for algorithm, cost := range cheapest {
		hasher := newHasherWith(t, algorithm, cost)
		for hash, right := range references {
			isRight, rightErr := hasher.Verify(t.Context(), hash, right)
			isWrong, wrongErr := hasher.Verify(t.Context(), hash, right+"!")
			if err := errors.Join(rightErr, wrongErr); err != nil || !isRight || isWrong || !hasher.IsOutdated(hash) {
				t.Errorf("%s reading %s: got %v and %v, %v", algorithm, hash, isRight, isWrong, err)
			}
		}
	}
}

func TestMalformedHashesOfEveryAlgorithmAreErrors(t *testing.T) {
	t.Parallel()
	const salt, key = "c29tZXNhbHQ", "CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	hasher := newHasherWith(t, password.Bcrypt, cheapest[password.Bcrypt])
	for _, hash := range []string{
		"$2a$10$short", "$2a$31$XajjQvNhvvRt5GSeFk1xFeyqRrsxkhBkUiQeg0dt.wU1qD4aFDcga", "$2a$xx$XajjQvNhvvRt5GSeFk1xFeyqRrsxkhBkUiQeg0dt.wU1qD4aFDcga",
		"$pbkdf2-sha1$i=1,l=32$" + salt + "$" + key,
		"$pbkdf2-sha256$i=0,l=32$" + salt + "$" + key,
		"$pbkdf2-sha256$i=4000000000,l=32$" + salt + "$" + key,
		"$pbkdf2-sha256$i=1,l=16$" + salt + "$" + key,
		"$pbkdf2-sha256$i=1,l=32$$" + key,
		"$pbkdf2-sha256$i=1,l=32$" + salt + "$",
		"$pbkdf2-sha256$i=1,l=32$" + salt + "$not base64",
		"$pbkdf2-sha256$i=1$" + salt,
	} {
		if isRight, err := hasher.Verify(t.Context(), hash, "password"); !errors.Is(err, password.ErrInvalidHash) || isRight || !hasher.IsOutdated(hash) {
			t.Errorf("%q: got %v, %v", hash, isRight, err)
		}
	}
}

func TestInvalidAlgorithmsAndCostsNameTheirSetting(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		settings password.Settings
	}{
		{"Algorithm", password.Settings{Algorithm: "md5"}},
		{"Algorithm", password.Settings{Algorithm: "Bcrypt"}},
		{"Algorithm", password.Settings{Algorithm: password.Bcrypt, MinimumLength: 73}},
		{"Cost", password.Settings{Cost: password.Cost{Passes: 1}}},
		{"Cost", password.Settings{Algorithm: password.Bcrypt, Cost: cheap}},
		{"Cost", password.Settings{Algorithm: password.Bcrypt, Cost: password.Cost{Passes: 3}}},
		{"Cost", password.Settings{Algorithm: password.Bcrypt, Cost: password.Cost{Passes: 21}}},
		{"Cost", password.Settings{Algorithm: password.PBKDF2, Cost: cheap}},
		{"Cost", password.Settings{Algorithm: password.PBKDF2, Cost: password.Cost{Passes: 10_000_001}}},
	} {
		test.settings.Address = "https://example.com"
		_, err := password.New(password.Stores[member]{}, test.settings)
		if invalid, isSetting := errors.AsType[password.InvalidSetting](err); !isSetting || invalid.Name != test.name || !errors.Is(err, password.ErrInvalidSettings) {
			t.Errorf("%+v: got %v", test.settings, err)
		}
	}
	if _, err := password.New(password.Stores[member]{}, password.Settings{Address: "nope", Algorithm: password.Bcrypt}); err == nil {
		t.Error("a wrong address was accepted")
	} else if _, isSetting := errors.AsType[password.InvalidSetting](err); isSetting {
		t.Errorf("a wrong address blames a setting of the hash: %v", err)
	}
}

func TestPeopleMoveToTheChosenAlgorithmWhenTheySignIn(t *testing.T) {
	t.Parallel()
	const secret = "correct horse battery"
	for before := range cheapest {
		for after := range cheapest {
			fixture := newFixture(t)
			fixture.settings.Algorithm, fixture.settings.Cost = before, cheapest[before]
			if _, err := fixture.rebuilt().SignUp(t.Context(), email, secret); err != nil {
				t.Fatal(err)
			}
			old := fixture.hashOf(email)
			fixture.settings.Algorithm, fixture.settings.Cost = after, cheapest[after]
			if _, err := fixture.rebuilt().SignIn(t.Context(), email, "another password"); !errors.Is(err, auth.ErrWrongCredentials) || fixture.hashOf(email) != old {
				t.Errorf("%s to %s, a wrong password: got %v and %s", before, after, err, fixture.hashOf(email))
			}
			for range 2 {
				if _, err := fixture.rebuilt().SignIn(t.Context(), email, secret); err != nil {
					t.Errorf("%s to %s: %v", before, after, err)
				}
			}
			if hash := fixture.hashOf(email); newHasherWith(t, after, cheapest[after]).IsOutdated(hash) || (hash == old) != (before == after) {
				t.Errorf("%s to %s: %s became %s", before, after, old, hash)
			}
		}
	}
}

func TestBcryptRefusesPasswordsItCannotReadWhole(t *testing.T) {
	t.Parallel()
	longest := strings.Repeat("a", 72)
	fixture := newFixture(t)
	fixture.settings.Algorithm, fixture.settings.Cost = password.Bcrypt, cheapest[password.Bcrypt]
	provider := fixture.rebuilt()
	for _, tooLong := range []string{longest + "a", strings.Repeat("é", 37)} {
		_, err := provider.SignUp(t.Context(), email, tooLong)
		if field, isField := errors.AsType[auth.FieldError](err); !isField || field.Field != "password" || !strings.Contains(field.Message, "72") {
			t.Errorf("%d bytes: got %v", len(tooLong), err)
		}
	}
	if _, err := provider.SignUp(t.Context(), email, longest); err != nil {
		t.Errorf("72 bytes: %v", err)
	}
	if _, err := provider.SignIn(t.Context(), email, longest); err != nil {
		t.Errorf("signing in with 72 bytes: %v", err)
	}
}

func TestLongPasswordsKeepTheirHashWhenBcryptIsInvolved(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 36) + "!"
	fixture := newFixture(t)
	if _, err := fixture.rebuilt().SignUp(t.Context(), email, long); err != nil {
		t.Fatal(err)
	}
	old := fixture.hashOf(email)
	fixture.settings.Algorithm, fixture.settings.Cost = password.Bcrypt, cheapest[password.Bcrypt]
	if _, err := fixture.rebuilt().SignIn(t.Context(), email, long); err != nil || fixture.hashOf(email) != old {
		t.Errorf("to bcrypt: got %v and %s", err, fixture.hashOf(email))
	}
	truncated, err := newHasherWith(t, password.Bcrypt, cheapest[password.Bcrypt]).Hash(t.Context(), long[:72])
	if err != nil {
		t.Fatal(err)
	}
	fixture.saveHash(email, truncated)
	fixture.settings.Algorithm, fixture.settings.Cost = password.Argon2id, cheap
	if _, err := fixture.rebuilt().SignIn(t.Context(), email, long); err != nil || fixture.hashOf(email) != truncated {
		t.Errorf("from bcrypt: got %v and %s", err, fixture.hashOf(email))
	}
}
