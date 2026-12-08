// Package accounts knows who is asking: a signed-in user
// (a Solana wallet that signed a one-time message), or an anonymous visitor
// (a random cookie). Only hashes of cookie values are stored. It also
// keeps the per-owner allowances that share the service's keys fairly.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	platformauth "github.com/mide-clp/longtail-platform/go/auth"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/internal/solana/decode"
)

// Cookie names.
const (
	SessionCookie = app.Slug + "_session"
	VisitorCookie = app.Slug + "_visitor"
)

// Lifetimes.
const (
	SessionTTL = 7 * 24 * time.Hour
	VisitorTTL = 180 * 24 * time.Hour
	NonceTTL   = 5 * time.Minute
)

// Who is the caller.
type Who struct {
	UserID      int64  // 0 when not signed in
	Address     string // the signed-in wallet
	VisitorHash string // the anonymous browser, "" when it sent no cookie yet
	IPHash      string
}

// SignedIn is true for a user.
func (w Who) SignedIn() bool { return w.UserID != 0 }

// Owner is the allowance key: the user, else the visitor, else the address.
func (w Who) Owner() string {
	switch {
	case w.UserID != 0:
		return fmt.Sprintf("user:%d", w.UserID)
	case w.VisitorHash != "":
		return "visitor:" + w.VisitorHash
	default:
		return "ip:" + w.IPHash
	}
}

// Service holds the database and the cookie settings.
type Service struct {
	DB *pgxpool.Pool
	// Salt hashes IP addresses (the database's address salt).
	Salt string
	// Secure marks cookies Secure (the hosted copy runs on HTTPS).
	Secure bool
	// TrustProxy takes the client address from X-Forwarded-For: its last entry, the one the proxy in front added.
	TrustProxy bool
	Now        func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func hashOf(v string) []byte {
	h := sha256.Sum256([]byte(v))
	return h[:]
}

func randomToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// NewToken is a random URL-safe token (report addresses, share links).
func NewToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *Service) clientIP(r *http.Request) string {
	if s.TrustProxy {
		if f := r.Header.Get("X-Forwarded-For"); f != "" {
			// the last entry is the one our proxy added; earlier ones are whatever the visitor sent
			parts := strings.Split(f, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Identify reads the caller from the request, giving a new visitor a
// cookie. It never fails: a database error is an anonymous caller.
func (s *Service) Identify(w http.ResponseWriter, r *http.Request) Who {
	who := Who{IPHash: hex.EncodeToString(hashOf(s.Salt + ":ip:" + s.clientIP(r)))[:16]}
	if c, err := r.Cookie(VisitorCookie); err == nil && len(c.Value) >= 32 {
		who.VisitorHash = hex.EncodeToString(hashOf(c.Value))[:24]
	} else if w != nil {
		v := randomToken()
		http.SetCookie(w, &http.Cookie{Name: VisitorCookie, Value: v, Path: "/", MaxAge: int(VisitorTTL.Seconds()),
			HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode})
		who.VisitorHash = hex.EncodeToString(hashOf(v))[:24]
	}
	if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
		ctx := r.Context()
		err := s.DB.QueryRow(ctx, `update sessions s set last_used_at = now() from users u
			where s.id_hash = $1 and s.expires_at > now() and u.id = s.user_id and not u.blocked
			returning u.id, u.address`, hashOf(c.Value)).Scan(&who.UserID, &who.Address)
		if err != nil {
			who.UserID, who.Address = 0, ""
		}
	}
	return who
}

// Message is the text a wallet signs to sign in. It moves nothing. Its
// first line and URI line name the site that asked, origin (scheme and
// host), so a signature made for another site is refused here.
func Message(origin, address, nonce string, issued, expires time.Time) string {
	return hostOf(origin) + " wants you to sign in with your Solana wallet:\n" +
		address + "\n\n" +
		app.DisplayName + " sign-in. This proves you hold this wallet. It is not a transaction: nothing is sent and no SOL is spent.\n\n" +
		"URI: " + origin + "\n" +
		"Nonce: " + nonce + "\n" +
		"Issued At: " + issued.UTC().Format(time.RFC3339) + "\n" +
		"Expiration Time: " + expires.UTC().Format(time.RFC3339)
}

// hostOf is the host of an origin such as "https://tare.example".
func hostOf(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		return u.Host
	}
	return origin
}

// ForOrigin reports whether message names origin on its first line and
// its URI line.
func ForOrigin(message, origin string) bool {
	lines := strings.Split(message, "\n")
	if origin == "" || len(lines) < 2 || lines[0] != hostOf(origin)+" wants you to sign in with your Solana wallet:" {
		return false
	}
	for _, l := range lines {
		if l == "URI: "+origin {
			return true
		}
	}
	return false
}

// ErrBadSignature is the refusal of a sign-in that does not check out.
var ErrBadSignature = errors.New("The signature does not match this wallet, or the message expired. Try signing in again.")

// Nonce starts a sign-in for address.
// origin is the site asking (scheme and host).
func (s *Service) Nonce(ctx context.Context, origin, address string) (nonce, message string, err error) {
	if b, err := decode.FromBase58(address); err != nil || len(b) != 32 {
		return "", "", errors.New("That is not a Solana address.")
	}
	now := s.now().UTC().Truncate(time.Second)
	nonce = NewToken(16)
	message = Message(origin, address, nonce, now, now.Add(NonceTTL))
	_, err = s.DB.Exec(ctx, `insert into auth_nonces (nonce, address, message, expires_at) values ($1, $2, $3, $4)`,
		nonce, address, message, now.Add(NonceTTL))
	return nonce, message, err
}

// Verify checks a signed sign-in message, uses up its nonce, and opens a
// session. A caller already signed in keeps its user and adds the address
// to the ones it proved. A message made for another origin is refused.
func (s *Service) Verify(ctx context.Context, w http.ResponseWriter, current Who, origin, address, message, signature string) (Who, error) {
	if !ForOrigin(message, origin) || !platformauth.VerifySignature(address, message, signature) {
		return current, ErrBadSignature
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return current, err
	}
	defer tx.Rollback(ctx)
	var stored string
	err = tx.QueryRow(ctx, `update auth_nonces set used = true where address = $1 and message = $2 and not used and expires_at > $3
		returning message`, address, message, s.now()).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return current, ErrBadSignature
	}
	if err != nil {
		return current, err
	}
	uid := current.UserID
	if uid == 0 {
		if err := tx.QueryRow(ctx, `insert into users (address) values ($1)
			on conflict (address) do update set last_seen_at = now() returning id`, address).Scan(&uid); err != nil {
			return current, err
		}
		var blocked bool
		_ = tx.QueryRow(ctx, `select blocked from users where id = $1`, uid).Scan(&blocked)
		if blocked {
			return current, errors.New("This account is blocked.")
		}
	}
	if _, err := tx.Exec(ctx, `insert into user_addresses (user_id, address) values ($1, $2) on conflict do nothing`, uid, address); err != nil {
		return current, err
	}
	// Reports this visitor made before signing in become the user's.
	if current.VisitorHash != "" {
		if _, err := tx.Exec(ctx, `insert into follows (wallet_id, user_id, label)
			select wallet_id, $1, label from follows where visitor_hash = $2 on conflict do nothing`, uid, current.VisitorHash); err != nil {
			return current, err
		}
		if _, err := tx.Exec(ctx, `delete from follows where visitor_hash = $1`, current.VisitorHash); err != nil {
			return current, err
		}
		// and the limits set in this browser go with them, where the user has none on that wallet yet
		user, visitor := fmt.Sprintf("user:%d", uid), "visitor:"+current.VisitorHash
		if _, err := tx.Exec(ctx, `update wallet_limits l set owner = $1 where l.owner = $2
			and not exists (select 1 from wallet_limits u where u.wallet_id = l.wallet_id and u.owner = $1)`, user, visitor); err != nil {
			return current, err
		}
		if _, err := tx.Exec(ctx, `delete from wallet_limits where owner = $1`, visitor); err != nil {
			return current, err
		}
		// the same for exit plans and the moves marked as known
		if _, err := tx.Exec(ctx, `update exit_plans p set owner = $1 where p.owner = $2
			and not exists (select 1 from exit_plans u where u.wallet_id = p.wallet_id and u.mint = p.mint and u.owner = $1)`, user, visitor); err != nil {
			return current, err
		}
		if _, err := tx.Exec(ctx, `delete from exit_plans where owner = $1`, visitor); err != nil {
			return current, err
		}
		if _, err := tx.Exec(ctx, `update known_moves k set owner = $1 where k.owner = $2
			and not exists (select 1 from known_moves u where u.wallet_id = k.wallet_id and u.signature = k.signature and u.owner = $1)`, user, visitor); err != nil {
			return current, err
		}
		if _, err := tx.Exec(ctx, `delete from known_moves where owner = $1`, visitor); err != nil {
			return current, err
		}
	}
	if current.UserID == 0 {
		v := randomToken()
		if _, err := tx.Exec(ctx, `insert into sessions (id_hash, user_id, expires_at) values ($1, $2, $3)`,
			hashOf(v), uid, s.now().Add(SessionTTL)); err != nil {
			return current, err
		}
		http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: v, Path: "/", MaxAge: int(SessionTTL.Seconds()),
			HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode})
	}
	if err := tx.Commit(ctx); err != nil {
		return current, err
	}
	current.UserID = uid
	if current.Address == "" {
		current.Address = address
	}
	return current, nil
}

// SignOut ends the caller's session.
func (s *Service) SignOut(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		_, _ = s.DB.Exec(ctx, `delete from sessions where id_hash = $1`, hashOf(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteStrictMode})
}

// Proved is true when the user signed with address.
func (s *Service) Proved(ctx context.Context, userID int64, address string) bool {
	var ok bool
	_ = s.DB.QueryRow(ctx, `select exists (select 1 from user_addresses where user_id = $1 and address = $2)`, userID, address).Scan(&ok)
	return ok
}

// ShareHash is how a share token is stored.
func ShareHash(token string) []byte { return hashOf("share:" + token) }

// --- allowances

// Limit is one allowance: at most N in each Window.
type Limit struct {
	Kind   string
	N      int
	Window time.Duration
}

// Take uses one unit of every limit for owner, or none when any is used
// up; then it returns how long until the first full one frees a unit.
func (s *Service) Take(ctx context.Context, owner string, limits ...Limit) (bool, time.Duration, error) {
	now := s.now().UTC()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback(ctx)
	for _, l := range limits {
		start := now.Truncate(l.Window)
		var n int
		if err := tx.QueryRow(ctx, `select coalesce((select n from allowances where owner = $1 and kind = $2 and window_start = $3 for update), 0)`,
			owner, l.Kind, start).Scan(&n); err != nil {
			return false, 0, err
		}
		if n >= l.N {
			return false, start.Add(l.Window).Sub(now), nil
		}
	}
	for _, l := range limits {
		if _, err := tx.Exec(ctx, `insert into allowances (owner, kind, window_start, n) values ($1, $2, $3, 1)
			on conflict (owner, kind, window_start) do update set n = allowances.n + 1`, owner, l.Kind, now.Truncate(l.Window)); err != nil {
			return false, 0, err
		}
	}
	return true, 0, tx.Commit(ctx)
}

// Give returns one use of each limit taken in this window.
// Use it when an attempt fails or is refused after Take.
// A failed attempt never counts against the next attempt.
func (s *Service) Give(ctx context.Context, owner string, limits ...Limit) {
	now := s.now().UTC()
	for _, l := range limits {
		_, _ = s.DB.Exec(ctx, `update allowances set n = n - 1 where owner = $1 and kind = $2 and window_start = $3 and n > 0`,
			owner, l.Kind, now.Truncate(l.Window))
	}
}

// Cleanup removes expired sessions, nonces and old allowance windows, and
// the reports nobody saved to an account that nobody opened in retain (the
// retention rule). A public report is kept. It returns the reports removed.
func (s *Service) Cleanup(ctx context.Context, retain time.Duration) (int64, error) {
	if _, err := s.DB.Exec(ctx, `delete from sessions where expires_at < now()`); err != nil {
		return 0, err
	}
	if _, err := s.DB.Exec(ctx, `delete from auth_nonces where expires_at < now() - interval '1 hour'`); err != nil {
		return 0, err
	}
	if _, err := s.DB.Exec(ctx, `delete from allowances where window_start < now() - interval '2 days'`); err != nil {
		return 0, err
	}
	ct, err := s.DB.Exec(ctx, `delete from wallets w where not w.public
		and not exists (select 1 from follows f where f.wallet_id = w.id and f.user_id is not null and f.saved)
		and coalesce(w.viewed_at, w.created_at) < $1`, s.now().Add(-retain))
	if err != nil {
		return 0, err
	}
	return ct.RowsAffected(), nil
}
