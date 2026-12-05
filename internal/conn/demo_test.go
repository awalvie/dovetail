package conn

import (
	"os"
	"testing"
)

func TestDemoSQLMatchesFixture(t *testing.T) {
	want, err := os.ReadFile("../../testdata/complex_sqlite.sql")
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != demoSQL {
		t.Fatal("internal/conn/demo.sql differs from testdata/complex_sqlite.sql; run: cp testdata/complex_sqlite.sql internal/conn/demo.sql")
	}
}
