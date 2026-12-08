package postgres

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPostgresConcurrentPartialIndexDDL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	registry := partialIndexRegistry(t, `[{field: state, op: eq, value: active}, {field: enabled, op: eq, value: true}]`)
	stores, err := RenderDDL(registry)
	if err != nil || len(stores) != 1 || len(stores[0].Statements) != 2 {
		t.Fatalf("DDL = %+v, err = %v", stores, err)
	}
	// Both connections must see the relation. Use a new schema which the
	// disposable PostgreSQL service removes with the rest of the fixture.
	schema := newFixtureSchema(t, "concurrent")
	selectSchema := "SET search_path = " + schema.SQL() + ", pg_catalog;\n"
	runFixtureSQL(t, ctx, "CREATE SCHEMA "+schema.SQL()+";\n"+selectSchema+strings.Join(stores[0].Statements, "\n"))
	index := constraintName("idx", Identifier{name: "tasks"}, Identifier{name: "active_work"})

	const firstID = "0123456789abcdef01234567"
	const secondID = "0123456789abcdef01234568"
	for _, tc := range []struct {
		name       string
		finish     string
		firstID    string
		secondID   string
		winner     string
		mustReject bool
	}{
		{name: "commit", finish: "COMMIT;", firstID: firstID, secondID: secondID, winner: firstID, mustReject: true},
		{name: "rollback", finish: "ROLLBACK;", firstID: "0123456789abcdef01234569", secondID: "0123456789abcdef01234570", winner: "0123456789abcdef01234570"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			insert := func(id string) string {
				return fmt.Sprintf(`INSERT INTO tasks (id, account, key, state, enabled) VALUES (%s, 'one', %s, 'active', true);`, quoteText(id), quoteText(tc.name))
			}
			first := startFixturePSQL(t, ctx)
			first.write(t, selectSchema+"BEGIN;\n"+insert(tc.firstID)+"\nSELECT pg_backend_pid();")
			firstPID := first.readPID(t)

			second := startFixturePSQL(t, ctx)
			secondWrite := insert(tc.secondID)
			if tc.mustReject {
				secondWrite = `DO $insert$
DECLARE rejected_by text;
BEGIN
` + secondWrite + `
  RAISE EXCEPTION 'duplicate active work accepted';
EXCEPTION WHEN unique_violation THEN
  GET STACKED DIAGNOSTICS rejected_by = CONSTRAINT_NAME;
  IF rejected_by IS DISTINCT FROM ` + quoteText(index.name) + ` THEN
    RAISE EXCEPTION 'unexpected rejecting index: %', rejected_by;
  END IF;
END
$insert$;`
			}
			second.write(t, selectSchema+"BEGIN;\nSET LOCAL lock_timeout = '8s';\nSELECT pg_backend_pid();\n"+secondWrite+"\nCOMMIT;")
			secondPID := second.readPID(t)
			if firstPID == secondPID {
				t.Fatalf("contenders share PostgreSQL backend %d", firstPID)
			}

			// Observe a real transaction dependency before finalizing the first
			// insert. An arbitrary delay would also pass some sequential runs.
			runFixtureSQL(t, ctx, fmt.Sprintf(`DO $wait$
DECLARE deadline timestamptz := clock_timestamp() + interval '5 seconds';
BEGIN
  LOOP
    IF %d = ANY (pg_blocking_pids(%d)) THEN RETURN; END IF;
    IF clock_timestamp() >= deadline THEN
      RAISE EXCEPTION 'second insert did not block on the first transaction';
    END IF;
    PERFORM pg_sleep(0.025);
  END LOOP;
END
$wait$;`, firstPID, secondPID))
			first.write(t, tc.finish)
			first.finish(t)
			second.finish(t)
			winner := runFixtureSQL(t, ctx, selectSchema+"SELECT id FROM tasks WHERE account = 'one' AND key = "+quoteText(tc.name)+" AND state = 'active';")
			if winner != tc.winner {
				t.Fatalf("active occurrence = %q, want exactly %q", winner, tc.winner)
			}
		})
	}
}

func newFixtureSchema(t *testing.T, purpose string) Identifier {
	t.Helper()
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	return Identifier{name: fmt.Sprintf("forge_%s_%x", purpose, token)}
}

func runFixtureSQL(t *testing.T, ctx context.Context, script string) string {
	t.Helper()
	cmd := schemaPSQL(t, ctx, "-qAt")
	cmd.Stdin = strings.NewReader(script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture SQL failed: %v\n%s", err, output)
	}
	return strings.TrimSpace(string(output))
}

type fixturePSQL struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Scanner
	errors bytes.Buffer
}

func startFixturePSQL(t *testing.T, ctx context.Context) *fixturePSQL {
	t.Helper()
	cmd := schemaPSQL(t, ctx, "-qAt")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	session := &fixturePSQL{cmd: cmd, input: input, output: bufio.NewScanner(output)}
	cmd.Stderr = &session.errors
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return session
}

func (s *fixturePSQL) write(t *testing.T, statement string) {
	t.Helper()
	if _, err := fmt.Fprintln(s.input, statement); err != nil {
		t.Fatal(err)
	}
}

func (s *fixturePSQL) readPID(t *testing.T) int {
	t.Helper()
	if !s.output.Scan() {
		s.finish(t)
		t.Fatalf("missing PostgreSQL backend PID: %v", s.output.Err())
	}
	pid, err := strconv.Atoi(s.output.Text())
	if err != nil || pid <= 0 {
		t.Fatalf("invalid backend PID %q", s.output.Text())
	}
	return pid
}

func (s *fixturePSQL) finish(t *testing.T) {
	t.Helper()
	_ = s.input.Close()
	if err := s.cmd.Wait(); err != nil {
		t.Fatalf("fixture session failed: %v\n%s", err, s.errors.String())
	}
}
