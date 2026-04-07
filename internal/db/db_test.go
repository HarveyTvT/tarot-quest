package db_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/db"
)

func TestNew_Ping(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set TEST_MYSQL_DSN to run; example: tarot:tarot@tcp(localhost:3306)/tarot_quest?parseTime=true")
	}

	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	defer bunDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.NoError(t, bunDB.PingContext(ctx))
}

func TestNew_BadDSN(t *testing.T) {
	_, err := db.New("not-a-valid-dsn")
	require.Error(t, err)
}

func TestNew_DSNMissingParseTime(t *testing.T) {
	// A syntactically valid DSN without parseTime=true should be rejected.
	_, err := db.New("user:pass@tcp(localhost:3306)/dbname")
	require.Error(t, err)
	require.Contains(t, err.Error(), "parseTime")
}
