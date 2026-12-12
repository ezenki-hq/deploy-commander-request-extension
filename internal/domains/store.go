package domains

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/commander"
)

type Status string

var (
	ErrInvalidFilter = fmt.Errorf("invalid domain filter")
	ErrInvalidStatus = fmt.Errorf("invalid domain status")
	ErrConflict      = fmt.Errorf("registration changed or was removed")
	ErrReplay        = fmt.Errorf("request replayed")
)

const (
	Pending  Status = "pending"
	Approved Status = "approved"
	Denied   Status = "denied"
)

type Registration struct {
	ManagerID string    `json:"manager_id"`
	Domain    string    `json:"domain"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Querier interface {
	Query(context.Context, string, map[string]any) (commander.QueryResult, error)
}

type Store struct{ DB Querier }

func (s Store) Init(ctx context.Context) error {
	_, err := s.DB.Query(ctx, `DEFINE TABLE IF NOT EXISTS sender_domain SCHEMAFULL; DEFINE FIELD IF NOT EXISTS manager_id ON sender_domain TYPE string; DEFINE FIELD IF NOT EXISTS domain ON sender_domain TYPE string; DEFINE FIELD IF NOT EXISTS status ON sender_domain TYPE string; DEFINE FIELD IF NOT EXISTS created_at ON sender_domain TYPE datetime; DEFINE FIELD IF NOT EXISTS updated_at ON sender_domain TYPE datetime; DEFINE INDEX IF NOT EXISTS manager_domain ON sender_domain FIELDS manager_id, domain UNIQUE; DEFINE TABLE IF NOT EXISTS sender_replay SCHEMAFULL; DEFINE FIELD IF NOT EXISTS id ON sender_replay TYPE string; DEFINE FIELD IF NOT EXISTS expires_at ON sender_replay TYPE datetime; DEFINE INDEX IF NOT EXISTS replay_id ON sender_replay FIELDS id UNIQUE; DEFINE INDEX IF NOT EXISTS replay_expiry ON sender_replay FIELDS expires_at;`, nil)
	return err
}

func (s Store) Register(ctx context.Context, manager, domain string) (Registration, error) {
	host, err := Normalize(domain)
	if err != nil {
		return Registration{}, err
	}
	r, err := s.DB.Query(ctx, `LET $existing = (SELECT * FROM sender_domain WHERE manager_id = $manager AND domain = $domain LIMIT 1); IF array::len($existing) > 0 { RETURN $existing[0]; }; CREATE sender_domain CONTENT { manager_id: $manager, domain: $domain, status: 'pending', created_at: time::now(), updated_at: time::now() } RETURN AFTER;`, map[string]any{"manager": manager, "domain": host})
	if err != nil {
		// A concurrent registration may win the composite unique index between
		// the initial lookup and CREATE. Read that winner so repeats stay
		// idempotent and never reset an existing approval.
		existing, readErr := s.DB.Query(ctx, `SELECT * FROM sender_domain WHERE manager_id = $manager AND domain = $domain LIMIT 1;`, map[string]any{"manager": manager, "domain": host})
		if readErr == nil {
			var rows []Registration
			if json.Unmarshal(resultPayload(existing), &rows) == nil && len(rows) == 1 {
				return rows[0], nil
			}
		}
		return Registration{}, err
	}
	return decodeRegistration(r)
}

func (s Store) ListForManager(ctx context.Context, manager string, limit, offset int) ([]Registration, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	r, err := s.DB.Query(ctx, `SELECT * FROM sender_domain WHERE manager_id = $manager ORDER BY domain LIMIT $limit START $offset;`, map[string]any{"manager": manager, "limit": limit, "offset": offset})
	if err != nil {
		return nil, err
	}
	return decodeRegistrations(r)
}

func (s Store) Remove(ctx context.Context, manager, domain string) error {
	host, err := Normalize(domain)
	if err != nil {
		return err
	}
	_, err = s.DB.Query(ctx, `DELETE sender_domain WHERE manager_id = $manager AND domain = $domain;`, map[string]any{"manager": manager, "domain": host})
	return err
}

func (s Store) IsApproved(ctx context.Context, manager, domain string) (bool, error) {
	host, err := Normalize(domain)
	if err != nil {
		return false, err
	}
	r, err := s.DB.Query(ctx, `SELECT status FROM sender_domain WHERE manager_id = $manager AND domain = $domain LIMIT 1;`, map[string]any{"manager": manager, "domain": host})
	if err != nil {
		return false, err
	}
	var rows []struct {
		Status Status `json:"status"`
	}
	if err = json.Unmarshal(resultPayload(r), &rows); err != nil {
		return false, fmt.Errorf("decode domain status")
	}
	return len(rows) == 1 && rows[0].Status == Approved, nil
}

func (s Store) ListForAdmin(ctx context.Context, managerFilter, domainFilter string, status Status, limit, offset int) ([]Registration, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	host := strings.ToLower(strings.TrimSpace(domainFilter))
	if len(host) > 253 || strings.ContainsAny(host, "\r\n\x00") {
		return nil, ErrInvalidFilter
	}
	r, err := s.DB.Query(ctx, `SELECT * FROM sender_domain WHERE ($manager = '' OR manager_id = $manager) AND ($domain = '' OR domain CONTAINS $domain) AND ($status = '' OR status = $status) ORDER BY updated_at DESC LIMIT $limit START $offset;`, map[string]any{"manager": managerFilter, "domain": host, "status": string(status), "limit": limit, "offset": offset})
	if err != nil {
		return nil, err
	}
	return decodeRegistrations(r)
}

func (s Store) Transition(ctx context.Context, manager, domain string, from, to Status) error {
	if to != Pending && to != Approved && to != Denied {
		return ErrInvalidStatus
	}
	host, err := Normalize(domain)
	if err != nil {
		return err
	}
	result, err := s.DB.Query(ctx, `UPDATE sender_domain SET status = $to, updated_at = time::now() WHERE manager_id = $manager AND domain = $domain AND status = $from RETURN AFTER;`, map[string]any{"manager": manager, "domain": host, "from": string(from), "to": string(to)})
	if err != nil {
		return err
	}
	var changed []Registration
	if err = json.Unmarshal(resultPayload(result), &changed); err != nil {
		return fmt.Errorf("decode domain transition")
	}
	if len(changed) != 1 {
		return ErrConflict
	}
	return nil
}

func (s Store) ClaimRequest(ctx context.Context, id string, expires time.Time) error {
	bindings := map[string]any{"id": id, "expires": expires}
	_, err := s.DB.Query(ctx, `DELETE sender_replay WHERE expires_at < time::now(); CREATE sender_replay CONTENT { id: $id, expires_at: $expires };`, bindings)
	if err == nil {
		return nil
	}
	claimed, readErr := s.DB.Query(ctx, `SELECT id, expires_at FROM sender_replay WHERE id = $id LIMIT 1;`, map[string]any{"id": id})
	if readErr == nil {
		var rows []struct {
			ID        string    `json:"id"`
			ExpiresAt time.Time `json:"expires_at"`
		}
		if json.Unmarshal(resultPayload(claimed), &rows) == nil && len(rows) == 1 && rows[0].ExpiresAt.After(time.Now()) {
			return ErrReplay
		}
	}
	return err
}

func resultPayload(result commander.QueryResult) json.RawMessage {
	if len(result.Results) == 0 {
		return nil
	}
	return result.Results[len(result.Results)-1].Result
}
func decodeRegistration(r commander.QueryResult) (Registration, error) {
	var row Registration
	if err := json.Unmarshal(resultPayload(r), &row); err != nil {
		return row, fmt.Errorf("decode domain registration")
	}
	return row, nil
}
func decodeRegistrations(r commander.QueryResult) ([]Registration, error) {
	var rows []Registration
	if len(r.Results) == 0 {
		return []Registration{}, nil
	}
	if err := json.Unmarshal(resultPayload(r), &rows); err != nil {
		return nil, fmt.Errorf("decode domain registrations")
	}
	return rows, nil
}
