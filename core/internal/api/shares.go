package api

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/accounts"
)

// A share link's token is kept only as a hash, so it cannot be shown again.
// Each link is named by the first 8 bytes of that hash in hex ("share id"),
// enough to list it and turn it off; it does not open the report.
const shareIDBytes = 8

// shareRow is one of the caller's share links.
type shareRow struct {
	ID           string     `json:"id"`
	ReportID     string     `json:"report_id"`
	Address      string     `json:"address"`
	Label        *string    `json:"label"`
	MadeAt       time.Time  `json:"made_at"`
	Opens        int        `json:"opens"`
	LastOpenedAt *time.Time `json:"last_opened_at"`
	TurnedOff    bool       `json:"turned_off"`
	TurnedOffAt  *time.Time `json:"turned_off_at"`
	// EndsAt is when the link stops opening the report (30 days after it
	// was made; null for links made before links ended).
	EndsAt *time.Time `json:"ends_at"`
	Ended  bool       `json:"ended"`
}

// myShares is GET /api/me/shares: every share link the caller made, live
// and turned off, newest first.
func (s *Server) myShares(w http.ResponseWriter, r *http.Request) {
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusUnauthorized, "sign_in", "Sign in to see your share links.")
		return
	}
	rows, err := s.DB.Query(r.Context(), `select encode(substring(s.token_hash from 1 for $2), 'hex'), coalesce(w.token, ''), w.address,
		coalesce((select f.label from follows f where f.wallet_id = w.id and f.user_id = $1 limit 1), case when w.public then w.label end),
		s.created_at, s.opens, s.last_opened_at, s.revoked_at, s.expires_at, coalesce(s.expires_at <= now(), false)
		from shares s join wallets w on w.id = s.wallet_id
		where s.user_id = $1 order by s.created_at desc, s.token_hash`, who.UserID, shareIDBytes)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	defer rows.Close()
	out := []shareRow{}
	for rows.Next() {
		var x shareRow
		if err := rows.Scan(&x.ID, &x.ReportID, &x.Address, &x.Label, &x.MadeAt, &x.Opens, &x.LastOpenedAt, &x.TurnedOffAt, &x.EndsAt, &x.Ended); err != nil {
			s.dbFail(w, err)
			return
		}
		x.TurnedOff = x.TurnedOffAt != nil
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		s.dbFail(w, err)
		return
	}
	live := 0
	for _, x := range out {
		if !x.TurnedOff && !x.Ended {
			live++
		}
	}
	ok(w, map[string]any{"rows": out, "total": len(out), "live": live})
}

// turnOffShare is DELETE /api/me/shares/{share_id}: the caller's own link
// stops opening the report. Turning off a link already off is not an error.
func (s *Server) turnOffShare(w http.ResponseWriter, r *http.Request) {
	who := whoOf(r)
	if !who.SignedIn() {
		fail(w, http.StatusUnauthorized, "sign_in", "Sign in to turn off a share link.")
		return
	}
	id, err := hex.DecodeString(r.PathValue("share_id"))
	if err != nil || len(id) != shareIDBytes {
		fail(w, http.StatusNotFound, "not_found", "There is no such link.")
		return
	}
	var at time.Time
	err = s.DB.QueryRow(r.Context(), `update shares set revoked_at = coalesce(revoked_at, now())
		where user_id = $1 and substring(token_hash from 1 for $2) = $3 returning revoked_at`, who.UserID, shareIDBytes, id).Scan(&at)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			fail(w, http.StatusNotFound, "not_found", "There is no such link.")
			return
		}
		s.dbFail(w, err)
		return
	}
	ok(w, map[string]any{"revoked": true, "turned_off": true, "turned_off_at": at})
}

// countShareOpen records a visit through a share link by someone other
// than the person who made it (a user, or the visitor who made it).
func (s *Server) countShareOpen(ctx context.Context, who accounts.Who, walletID int64, share string) {
	_, _ = s.DB.Exec(ctx, `update shares set last_opened_at = now(),
		opens = opens + case when last_opened_at is null or last_opened_at < now() - interval '30 minutes' then 1 else 0 end
		where token_hash = $1 and wallet_id = $2 and revoked_at is null and (expires_at is null or expires_at > now())
		and (user_id is null or user_id <> $3) and (visitor_hash is null or visitor_hash <> $4)`,
		accounts.ShareHash(share), walletID, who.UserID, who.VisitorHash)
}
