package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
)

// Wallet is the wallet object of the contract.
type Wallet struct {
	ID          int64      `json:"id"`
	Address     string     `json:"address"`
	Label       *string    `json:"label"`
	Demo        bool       `json:"demo"`
	Private     bool       `json:"private"`
	Status      string     `json:"status"`
	StatusNote  *string    `json:"status_note"`
	TxsRead     int        `json:"txs_read"`
	TxsTotal    int        `json:"txs_total"`
	SwapsFound  int        `json:"swaps_found"`
	SwapsPriced int        `json:"swaps_priced"`
	WindowFrom  *time.Time `json:"window_from"`
	WindowTo    *time.Time `json:"window_to"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

const walletCols = `w.id, w.address, w.label, w.demo, w.private, w.status, w.status_note, w.txs_read, w.txs_total, w.swaps_found,
	(select count(*) from swaps s where s.wallet_id = w.id and s.status = 'priced')::int, w.window_from, w.window_to, w.created_at, w.updated_at`

type scanner interface{ Scan(...any) error }

func scanWallet(r scanner) (Wallet, error) {
	var w Wallet
	err := r.Scan(&w.ID, &w.Address, &w.Label, &w.Demo, &w.Private, &w.Status, &w.StatusNote, &w.TxsRead, &w.TxsTotal,
		&w.SwapsFound, &w.SwapsPriced, &w.WindowFrom, &w.WindowTo, &w.CreatedAt, &w.UpdatedAt)
	return w, err
}

func (s *Server) wallet(ctx context.Context, id int64) (Wallet, error) {
	return scanWallet(s.DB.QueryRow(ctx, `select `+walletCols+` from wallets w where w.id = $1`, id))
}

// walletFor reads the {id} wallet or answers the error itself.
func (s *Server) walletFor(w http.ResponseWriter, r *http.Request) (Wallet, bool) {
	id, good := walletID(r)
	if !good {
		fail(w, http.StatusNotFound, "not_found", "There is no such wallet.")
		return Wallet{}, false
	}
	wl, err := s.wallet(r.Context(), id)
	if err != nil {
		s.dbFail(w, err)
		return Wallet{}, false
	}
	return wl, true
}

func (s *Server) listWallets(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `select `+walletCols+` from wallets w order by w.demo desc, w.id`)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	defer rows.Close()
	out := []Wallet{}
	for rows.Next() {
		wl, err := scanWallet(rows)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		out = append(out, wl)
	}
	ok(w, map[string]any{"rows": out, "total": len(out)})
}

func (s *Server) getWallet(w http.ResponseWriter, r *http.Request) {
	if wl, good := s.walletFor(w, r); good {
		ok(w, wl)
	}
}

// AddsPerMinute bounds how many wallets can be added a minute.
const AddsPerMinute = 5

func (s *Server) allowAdd(now time.Time) (bool, int) {
	s.addMu.Lock()
	defer s.addMu.Unlock()
	keep := s.addLast[:0]
	for _, t := range s.addLast {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	s.addLast = keep
	if len(keep) >= AddsPerMinute {
		return false, int(time.Minute-now.Sub(keep[0]))/int(time.Second) + 1
	}
	s.addLast = append(s.addLast, now)
	return true, 0
}

func (s *Server) addWallet(w http.ResponseWriter, r *http.Request) {
	if s.Info.Mode != "live" {
		fail(w, http.StatusConflict, "replay", "Adding an address needs live mode.")
		return
	}
	var body struct {
		Address string `json:"address"`
		Label   string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the address as JSON.")
		return
	}
	if _, err := pipeline.CleanAddress(body.Address); err != nil {
		fail(w, http.StatusBadRequest, "bad_address", pipeline.ErrBadAddress.Error())
		return
	}
	if good, after := s.allowAdd(time.Now()); !good {
		send(w, http.StatusTooManyRequests, map[string]any{"error": "Too many wallets added in a minute. Try again shortly.",
			"code": "rate_limited", "retry_after_s": after})
		return
	}
	id, err := s.Engine.AddWallet(r.Context(), body.Address, body.Label, false, nil, nil)
	if errors.Is(err, pipeline.ErrBadAddress) {
		fail(w, http.StatusBadRequest, "bad_address", err.Error())
		return
	}
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if s.Wake != nil {
		s.Wake()
	}
	wl, err := s.wallet(r.Context(), id)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	send(w, http.StatusCreated, wl)
}

func (s *Server) refreshWallet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	if s.Info.Mode != "live" {
		fail(w, http.StatusConflict, "replay", "Reading new transactions needs live mode.")
		return
	}
	if err := s.Engine.Refresh(r.Context(), wl.ID); err != nil {
		s.dbFail(w, err)
		return
	}
	if s.Wake != nil {
		s.Wake()
	}
	wl, err := s.wallet(r.Context(), wl.ID)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, wl)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
