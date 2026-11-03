package gorm

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestParseDSNAddsSessionDefaults(t *testing.T) {
	cfg, err := parseDSN("apollo:password@tcp(mysql:3306)/apollo")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ParseTime || cfg.Loc != time.UTC {
		t.Fatalf("time config = parseTime:%v loc:%v", cfg.ParseTime, cfg.Loc)
	}
	if cfg.Params["charset"] != "utf8mb4" || cfg.Params["time_zone"] != "'+00:00'" {
		t.Fatalf("params = %v", cfg.Params)
	}
}

func TestTransactionReusesExistingTransaction(t *testing.T) {
	tx := &gorm.DB{}
	ctx := context.WithValue(context.Background(), transactionContextKey{}, tx)
	c := &client{}

	called := false
	err := c.Transaction(ctx, func(txCtx context.Context) error {
		called = true
		got, ok := transactionFromContext(txCtx)
		if !ok || got != tx {
			t.Fatalf("transaction = %p, want %p", got, tx)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("transaction callback was not called")
	}
}
