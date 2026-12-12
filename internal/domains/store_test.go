package domains

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/commander"
)

type memoryDB struct {
	mu      sync.Mutex
	domains map[string]Registration
	replays map[string]time.Time
}

func newMemoryDB() *memoryDB {
	return &memoryDB{domains: map[string]Registration{}, replays: map[string]time.Time{}}
}

func (db *memoryDB) Query(_ context.Context, query string, bindings map[string]any) (commander.QueryResult, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if strings.HasPrefix(query, "DEFINE ") {
		return queryResult(nil), nil
	}
	manager, _ := bindings["manager"].(string)
	domain, _ := bindings["domain"].(string)
	key := manager + "\x00" + domain
	switch {
	case strings.Contains(query, "LET $existing"):
		if row, ok := db.domains[key]; ok {
			return queryResult(row), nil
		}
		row := Registration{ManagerID: manager, Domain: domain, Status: Pending}
		db.domains[key] = row
		return queryResult(row), nil
	case strings.HasPrefix(query, "SELECT * FROM sender_domain WHERE manager_id"):
		rows := []Registration{}
		for _, row := range db.domains {
			if row.ManagerID == manager && (domain == "" || row.Domain == domain) {
				rows = append(rows, row)
			}
		}
		return queryResult(rows), nil
	case strings.HasPrefix(query, "SELECT status FROM sender_domain"):
		rows := []struct {
			Status Status `json:"status"`
		}{}
		if row, ok := db.domains[key]; ok {
			rows = append(rows, struct {
				Status Status `json:"status"`
			}{row.Status})
		}
		return queryResult(rows), nil
	case strings.HasPrefix(query, "DELETE sender_domain"):
		delete(db.domains, key)
		return queryResult(nil), nil
	case strings.HasPrefix(query, "UPDATE sender_domain"):
		from, _ := bindings["from"].(string)
		row, ok := db.domains[key]
		if !ok || string(row.Status) != from {
			return queryResult([]Registration{}), nil
		}
		to, _ := bindings["to"].(string)
		row.Status = Status(to)
		db.domains[key] = row
		return queryResult([]Registration{row}), nil
	case strings.Contains(query, "CREATE sender_replay"):
		for existing, expiry := range db.replays {
			if expiry.Before(time.Now()) {
				delete(db.replays, existing)
			}
		}
		id, _ := bindings["id"].(string)
		if _, ok := db.replays[id]; ok {
			return commander.QueryResult{}, errors.New("unique replay")
		}
		db.replays[id] = bindings["expires"].(time.Time)
		return queryResult(nil), nil
	case strings.HasPrefix(query, "SELECT id, expires_at FROM sender_replay"):
		id, _ := bindings["id"].(string)
		if expiry, ok := db.replays[id]; ok {
			return queryResult([]struct {
				ID        string    `json:"id"`
				ExpiresAt time.Time `json:"expires_at"`
			}{{ID: id, ExpiresAt: expiry}}), nil
		}
		return queryResult([]any{}), nil
	default:
		return commander.QueryResult{}, errors.New("unexpected query")
	}
}

func TestConcurrentRegistrationKeepsOneUniquePendingRecord(t *testing.T) {
	db := newMemoryDB()
	store := Store{DB: db}
	const count = 24
	results := make(chan Registration, count)
	errors := make(chan error, count)
	var workers sync.WaitGroup
	for range count {
		workers.Add(1)
		go func() {
			defer workers.Done()
			row, err := store.Register(context.Background(), "manager-a", "api.example.com")
			if err != nil {
				errors <- err
				return
			}
			results <- row
		}()
	}
	workers.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Errorf("concurrent registration failed: %v", err)
	}
	for row := range results {
		if row.Status != Pending {
			t.Errorf("unexpected status: %s", row.Status)
		}
	}
	if got := len(db.domains); got != 1 {
		t.Fatalf("got %d registration records, want 1", got)
	}
}

func queryResult(value any) commander.QueryResult {
	encoded, _ := json.Marshal(value)
	return commander.QueryResult{Results: []struct {
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	}{{Status: "OK", Result: encoded}}}
}

func TestStoreIsolatesRegistrationAndPreservesStatus(t *testing.T) {
	db := newMemoryDB()
	store := Store{DB: db}
	ctx := context.Background()
	a, err := store.Register(ctx, "manager-a", "EXAMPLE.com.")
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Transition(ctx, "manager-a", "example.com", Pending, Approved); err != nil {
		t.Fatal(err)
	}
	repeat, err := (Store{DB: db}).Register(ctx, "manager-a", "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if repeat.Status != Approved {
		t.Fatalf("repeat reset status to %s", repeat.Status)
	}
	if _, err = store.Register(ctx, "manager-b", "example.com"); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListForManager(ctx, "manager-a", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ManagerID != a.ManagerID {
		t.Fatalf("manager isolation failed: %#v", rows)
	}
	approved, err := store.IsApproved(ctx, "manager-a", "example.com")
	if err != nil || !approved {
		t.Fatalf("approval = %v, %v", approved, err)
	}
	approved, err = store.IsApproved(ctx, "manager-b", "example.com")
	if err != nil || approved {
		t.Fatalf("cross-manager approval = %v, %v", approved, err)
	}
}

type conflictQueryer struct{ row Registration }

func (q conflictQueryer) Query(_ context.Context, query string, _ map[string]any) (commander.QueryResult, error) {
	if strings.Contains(query, "LET $existing") {
		return commander.QueryResult{}, errors.New("unique index conflict")
	}
	if strings.HasPrefix(query, "SELECT * FROM sender_domain") {
		return queryResult([]Registration{q.row}), nil
	}
	return commander.QueryResult{}, errors.New("unexpected query")
}

func TestRegisterReturnsWinnerAfterCompositeUniqueConflict(t *testing.T) {
	winner := Registration{ManagerID: "manager-a", Domain: "example.com", Status: Approved}
	got, err := (Store{DB: conflictQueryer{row: winner}}).Register(context.Background(), "manager-a", "EXAMPLE.com.")
	if err != nil || got.Status != Approved || got.Domain != winner.Domain {
		t.Fatalf("registration=%#v err=%v", got, err)
	}
}

func TestStoreSchemaInitializationIsRepeatableAndApprovalIsExact(t *testing.T) {
	db := newMemoryDB()
	store := Store{DB: db}
	if err := store.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := store.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Register(context.Background(), "manager-a", "example.com"); err != nil {
		t.Fatal(err)
	}
	if err := store.Transition(context.Background(), "manager-a", "example.com", Pending, Approved); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{"example.com": true, "api.example.com": false, "notexample.com": false} {
		got, err := store.IsApproved(context.Background(), "manager-a", host)
		if err != nil || got != want {
			t.Errorf("IsApproved(%q)=%v, %v; want %v", host, got, err, want)
		}
	}
}

func TestStoreRejectsStaleTransitionAndRemovesOnlyCallerRecord(t *testing.T) {
	db := newMemoryDB()
	store := Store{DB: db}
	ctx := context.Background()
	_, _ = store.Register(ctx, "manager-a", "api.example.com")
	_, _ = store.Register(ctx, "manager-b", "api.example.com")
	if err := store.Transition(ctx, "manager-a", "api.example.com", Denied, Approved); err == nil {
		t.Fatal("stale transition succeeded")
	}
	if err := store.Remove(ctx, "manager-a", "api.example.com"); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListForManager(ctx, "manager-b", 50, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("other manager record lost: %#v %v", rows, err)
	}
}

func TestReplayClaimIsSingleUse(t *testing.T) {
	db := newMemoryDB()
	store := Store{DB: db}
	expires := time.Now().Add(time.Minute)
	if err := store.ClaimRequest(context.Background(), "request-id", expires); err != nil {
		t.Fatal(err)
	}
	if err := store.ClaimRequest(context.Background(), "request-id", expires); err == nil {
		t.Fatal("duplicate replay accepted")
	}
}

func TestConcurrentReplayClaimHasOneWinner(t *testing.T) {
	db := newMemoryDB()
	store := Store{DB: db}
	const contenders = 20
	var workers sync.WaitGroup
	results := make(chan error, contenders)
	for range contenders {
		workers.Add(1)
		go func() {
			defer workers.Done()
			results <- store.ClaimRequest(context.Background(), "one-request", time.Now().Add(time.Minute))
		}()
	}
	workers.Wait()
	close(results)
	winners, replays := 0, 0
	for err := range results {
		switch {
		case err == nil:
			winners++
		case errors.Is(err, ErrReplay):
			replays++
		default:
			t.Errorf("unexpected replay claim error: %v", err)
		}
	}
	if winners != 1 || replays != contenders-1 {
		t.Fatalf("winners=%d replays=%d", winners, replays)
	}
}
