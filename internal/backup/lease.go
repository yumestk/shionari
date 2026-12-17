package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrBusy = errors.New("数据目录正在被另一 Shionari 实例使用，请关闭其他实例后重试。")

// Lease stays open until the application has stopped its observers and closed
// the database. The admission lock protects every shared/exclusive conversion.
type Lease struct {
	gate, users *os.File
	valid       bool
}

func OpenLease(root string) (*Lease, error) {
	if err := plainDirectory(root); err != nil {
		return nil, err
	}
	// A published generation is already protected by its parent library's lease.
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Base(filepath.Dir(resolved)), generations) {
		id, generated := strings.CutPrefix(strings.ToLower(filepath.Base(resolved)), "gen-")
		if generated && lowerHex(id, 32) {
			return nil, errLibraryAlias
		}
	}
	for _, name := range []string{".shionari-admission", ".shionari-users"} {
		if _, err := privateFile(filepath.Join(root, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	gate, err := os.OpenFile(filepath.Join(root, ".shionari-admission"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			gate.Close()
		}
	}()
	if err := fileLock(gate, true); err != nil {
		return nil, err
	}
	defer fileUnlock(gate)
	users, err := os.OpenFile(filepath.Join(root, ".shionari-users"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := fileLock(users, false); err != nil {
		users.Close()
		return nil, err
	}
	keep = true
	return &Lease{gate: gate, users: users, valid: true}, nil
}

func (l *Lease) Valid() bool { return l.valid }

func (l *Lease) covers(root string) bool {
	if l == nil || !l.Valid() || l.gate.Name() != filepath.Join(root, ".shionari-admission") {
		return false
	}
	for _, lock := range []*os.File{l.gate, l.users} {
		held, err := lock.Stat()
		if err != nil {
			return false
		}
		current, err := privateFile(lock.Name())
		if err != nil || !os.SameFile(held, current) {
			return false
		}
	}
	return true
}

func (l *Lease) Close() error {
	l.valid = false
	return errors.Join(l.users.Close(), l.gate.Close())
}

// Exclusive returns a downgrade function. All calls are serialized by the
// application operation lock. keepExclusive is used after a committed restore.
func (l *Lease) Exclusive() (release func(keepExclusive bool) error, err error) {
	if err := fileLock(l.gate, true); err != nil {
		return nil, err
	}
	if err := fileUnlock(l.users); err != nil {
		return nil, errors.Join(err, fileUnlock(l.gate))
	}
	if err := fileLock(l.users, true); err != nil {
		sharedErr := fileLock(l.users, false)
		l.valid = sharedErr == nil
		return nil, errors.Join(err, sharedErr, fileUnlock(l.gate))
	}
	return func(keepExclusive bool) error {
		if keepExclusive {
			return nil // Close releases both handles at process shutdown.
		}
		if err := fileUnlock(l.users); err != nil {
			return fmt.Errorf("restore shared data lock: %w", err)
		}
		sharedErr := fileLock(l.users, false)
		l.valid = sharedErr == nil
		return errors.Join(sharedErr, fileUnlock(l.gate))
	}, nil
}

// ResolveActive serializes validation of a newly published generation before
// any instance can open that database for normal operations.
func (l *Lease) ResolveActive(ctx context.Context, root string) (dir string, err error) {
	if err := fileLock(l.gate, true); err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, fileUnlock(l.gate)) }()
	return ActiveDirectory(ctx, root)
}
