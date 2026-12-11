package unit

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"project.com/conf"
	data "project.com/data/default"
	"project.com/data/default/ent"
)

var transactionDriverID atomic.Uint64

type transactionDriver struct {
	trace     []string
	commitErr error
}
type transactionConnection struct {
	*transactionDriver
	active bool
}

func (d *transactionDriver) Open(string) (driver.Conn, error) {
	return &transactionConnection{transactionDriver: d}, nil
}
func (d *transactionConnection) Close() error { return nil }
func (d *transactionConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (d *transactionConnection) Begin() (driver.Tx, error) {
	d.trace = append(d.trace, "begin")
	d.active = true
	return d, nil
}
func (d *transactionConnection) Commit() error {
	d.trace = append(d.trace, "commit")
	d.active = false
	return d.commitErr
}
func (d *transactionConnection) Rollback() error {
	d.trace = append(d.trace, "rollback")
	d.active = false
	return nil
}
func (d *transactionConnection) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	if !d.active {
		return nil, errors.New("query escaped transaction")
	}
	d.trace = append(d.trace, "query")
	return emptyTransactionRows{}, nil
}
func (d *transactionConnection) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	if !d.active {
		return nil, errors.New("write escaped transaction")
	}
	d.trace = append(d.trace, "exec")
	return driver.RowsAffected(1), nil
}

type emptyTransactionRows struct{}

func (emptyTransactionRows) Columns() []string         { return []string{"id"} }
func (emptyTransactionRows) Close() error              { return nil }
func (emptyTransactionRows) Next([]driver.Value) error { return io.EOF }

func TestTransactionProvidersShareScope(t *testing.T) {
	failure := errors.New("transaction failure")
	for _, tc := range []struct {
		name                   string
		callbackErr, commitErr error
		end                    string
	}{{"commit", nil, nil, "commit"}, {"rollback", failure, nil, "rollback"}, {"commit failure", nil, failure, "commit"}} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &transactionDriver{commitErr: tc.commitErr}
			name := fmt.Sprintf("transaction-test-%d", transactionDriverID.Add(1))
			sql.Register(name, fake)
			db, closeDB, err := data.NewData(&conf.Configs{Data: conf.Data{Database: conf.Database{Driver: name, Source: "test"}}})
			if err != nil {
				t.Fatal(err)
			}
			defer closeDB()
			err = db.WithTransactionProviders(context.Background(), func(p *data.TransactionProviders) error {
				if _, err := p.Admins.Get(context.Background(), 1); !ent.IsNotFound(err) {
					return fmt.Errorf("admin query: %w", err)
				}
				if _, err := p.Groups.FindByIDs(context.Background(), []int{1}); err != nil {
					return err
				}
				if _, err := p.Permissions.List(context.Background()); err != nil {
					return err
				}
				if _, err := p.OperationLogs.PurgeBefore(context.Background(), time.Now()); err != nil {
					return err
				}
				if _, err := p.LoginLogs.PurgeBefore(context.Background(), time.Now()); err != nil {
					return err
				}
				return tc.callbackErr
			})
			wantErr := tc.callbackErr
			if wantErr == nil {
				wantErr = tc.commitErr
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("error=%v want=%v", err, wantErr)
			}
			want := []string{"begin", "query", "query", "query", "exec", "exec", tc.end}
			if !reflect.DeepEqual(fake.trace, want) {
				t.Fatalf("trace=%v want=%v", fake.trace, want)
			}
		})
	}
}
