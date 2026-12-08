package store

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Uses an isolated schema in the explicitly supplied test database. Never
// targets the configured production database or removes existing schemas.
func TestCancelBuildOwnershipAndSingleRefund(t *testing.T) {
	url := os.Getenv("EMBERFALL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set EMBERFALL_TEST_DATABASE_URL to run PostgreSQL authorization checks")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "cancel_test_" + uuid.New().String()[:8]
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Store{DB: db}
	if err := s.RunMigrations(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	owner, intruder, city, building, queue := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO players(id) VALUES($1),($2)", owner, intruder)
	var world int
	if err := db.QueryRow(ctx, "INSERT INTO worlds(name) VALUES('Cancellation regression') RETURNING id").Scan(&world); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO cities(id,player_id,world_id,name,tile_x,tile_y) VALUES($1,$2,$3,'Fixture',0,0)", city, owner, world)
	exec("INSERT INTO city_resources(city_id,wood_amt,stone_amt,food_amt,gold_amt,updated_at) VALUES($1,100,100,100,100,$2)", city, now)
	exec("INSERT INTO buildings(id,city_id,world_id,type,level,state) VALUES($1,$2,$3,'farm',1,'building')", building, city, world)
	exec("INSERT INTO build_queue(id,city_id,world_id,building_id,building_type,target_level,starts_at,ends_at) VALUES($1,$2,$3,$4,'farm',2,$5,$6)", queue, city, world, building, now, now.Add(time.Hour))
	assertState := func(wantState, wantBuilding string, wantWood int64) {
		t.Helper()
		var state, status string
		var wood int64
		if err := db.QueryRow(ctx, "SELECT q.state,b.state,r.wood_amt FROM build_queue q JOIN buildings b ON b.id=q.building_id JOIN city_resources r ON r.city_id=q.city_id WHERE q.id=$1", queue).Scan(&state, &status, &wood); err != nil {
			t.Fatal(err)
		}
		if state != wantState || status != wantBuilding || wood != wantWood {
			t.Fatalf("state=%s building=%s wood=%d; want %s %s %d", state, status, wood, wantState, wantBuilding, wantWood)
		}
	}
	if err := s.CancelBuild(ctx, queue, intruder, now); err == nil {
		t.Fatal("another player's cancellation was accepted")
	}
	assertState("queued", "building", 100)
	if err := s.CancelBuild(ctx, uuid.NewString(), owner, now); err == nil {
		t.Fatal("missing queue was accepted")
	}
	assertState("queued", "building", 100)
	// Two different idempotency keys must still produce at most one refund.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- s.CancelBuild(ctx, queue, owner, now)
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent cancellations: got %d successes, want 1", successes)
	}
	// Level 2 farm wood cost is 145; existing 50% refund is integer 72.
	assertState("cancelled", "active", 172)
	if err := s.CancelBuild(ctx, queue, owner, now); err == nil {
		t.Fatal("cancelled queue refunded twice")
	}
	assertState("cancelled", "active", 172)
}
