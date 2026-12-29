package status_page

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordLength = 8
	// maxPasswordBytes is all that bcrypt takes
	maxPasswordBytes = 72
	// unlockedFor is how long a visitor who entered the password reads the page without it
	unlockedFor = 30 * 24 * time.Hour
)

// bcryptHash is a whole bcrypt hash: its version, cost, and 53 characters of salt and digest. The
// last one holds 4 bits, so only 16 characters can end a digest.
var bcryptHash = regexp.MustCompile(`^\$2[aby]\$\d\d\$[./A-Za-z0-9]{52}[.CGKOSWaeimquy26]$`)

// ErrInvalidPassword is a password that a status page can't have
var ErrInvalidPassword = fmt.Errorf("password must have at least %d characters and at most %d bytes", minPasswordLength, maxPasswordBytes)

// ErrWrongPassword is a password that isn't the page's
var ErrWrongPassword = errors.New("wrong status page password")

// PasswordRequiredError is a published page with a password that its visitor hasn't entered
type PasswordRequiredError struct{ Slug string }

func (e *PasswordRequiredError) Error() string { return "status page needs a password" }

// hashPassword is the password as it is stored. An empty password is none, and so is its hash.
func hashPassword(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	if utf8.RuneCountInString(password) < minPasswordLength || len(password) > maxPasswordBytes {
		return "", ErrInvalidPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// CheckPasswordHash refuses a hash from a file that isn't one this server makes: a visitor could
// never match it, or a high cost would tie up the server with each password tried.
func CheckPasswordHash(hash string) error {
	if hash == "" {
		return nil
	}
	// Cost reads the start of the hash alone
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil || cost > bcrypt.DefaultCost || !bcryptHash.MatchString(hash) {
		return fmt.Errorf("passwordHash must be a bcrypt hash with a cost of at most %d", bcrypt.DefaultCost)
	}
	return nil
}

// unlock gives a token to a visitor who has the page's password
func unlock(page *Model, password string, now time.Time) (*UnlockedStatusPageDTO, error) {
	if page.PasswordProtected && bcrypt.CompareHashAndPassword([]byte(page.PasswordHash), []byte(password)) != nil {
		return nil, ErrWrongPassword
	}
	expiresAt := now.Add(unlockedFor).UTC().Truncate(time.Second)
	expiry := strconv.FormatInt(expiresAt.Unix(), 10)
	return &UnlockedStatusPageDTO{Token: expiry + "." + signature(page, expiry), ExpiresAt: expiresAt}, nil
}

// unlocked is whether a visitor with the token may read the page
func unlocked(page *Model, token string, now time.Time) bool {
	if !page.PasswordProtected {
		return true
	}
	expiry, signed, _ := strings.Cut(token, ".")
	if !hmac.Equal([]byte(signed), []byte(signature(page, expiry))) {
		return false
	}
	expiresAt, err := strconv.ParseInt(expiry, 10, 64)
	return err == nil && now.Unix() < expiresAt
}

// signature signs an unlock token's expiry for the page. Its key is the stored password hash, which
// no answer to a visitor has, so nothing is stored for each visitor and a new password ends every
// token given for the old one.
func signature(page *Model, expiry string) string {
	mac := hmac.New(sha256.New, []byte(page.PasswordHash))
	mac.Write([]byte("status-page-unlock\n" + page.ID + "\n" + expiry))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
