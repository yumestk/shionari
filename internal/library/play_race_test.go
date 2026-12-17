package library_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/yumestk/shionari/internal/library"
	"github.com/yumestk/shionari/internal/storage"
)

func TestSettlementAcrossConnections(t *testing.T) {
	for _, order := range []string{"observer first", "writer first", "observer clock behind", "owner clock behind", "obsolete claim"} {
		t.Run(order, func(t *testing.T) {
			ctx, dir := t.Context(), t.TempDir()
			open := func() *library.Library {
				t.Helper()
				db, err := storage.Open(ctx, filepath.Join(dir, "library.db"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Close() })
				return library.New(db, dir)
			}
			writer, observer := open(), open()
			path := "game.exe"
			work, err := writer.Create(ctx, library.WorkInput{Title: "合成", LaunchPath: &path})
			if err != nil {
				t.Fatal(err)
			}
			pid := library.ProcessIdentity{PID: 10, Created: 200}
			run, _, err := writer.ReserveLaunch(ctx, work.ID, pid)
			if err != nil {
				t.Fatal(err)
			}
			run.Root = library.ProcessIdentity{PID: 11, Created: 300}
			if err := writer.PrepareLaunch(ctx, run.Token, run.Root); err != nil {
				t.Fatal(err)
			}
			if err := writer.ActivateLaunch(ctx, run.Token); err != nil {
				t.Fatal(err)
			}
			run.Phase = "running"
			run = bindFixture(t, writer, run)
			claim := func(token string) bool {
				t.Helper()
				owner := library.PlayOwner{ID: "session", Epoch: run.Epoch, Token: token, ProcessIdentity: pid}
				ok, err := writer.SyncPlay(ctx, run, owner, func() (int64, bool) { return 1000, true },
					func(library.ProcessIdentity) bool { return false })
				if err != nil {
					t.Fatal(err)
				}
				return ok
			}
			if order == "obsolete claim" && claim("previous-token") {
				t.Fatal("claimed a different reservation with stale authority")
			}
			if !claim(run.Token) {
				t.Fatal("fresh claim refused")
			}
			point := library.PlayCheckpoint{
				PlayOwner: library.PlayOwner{ID: "session", Epoch: run.Epoch, Token: run.Token, ProcessIdentity: pid},
				Sequence:  1, UptimeMS: 6000, Start: 1000, Credited: 5000, Confirmed: 6000,
			}
			if err := writer.CheckpointPlay(ctx, point); err != nil {
				t.Fatal(err)
			}

			point.UptimeMS = 8000
			point.Credited, point.Confirmed, point.Revision = 7000, 8000, 1
			at := int64(8100)
			first, second := observer, writer
			end := library.PlaySettlement{Reason: library.PlayJobEmpty, At: &at}
			late := end
			late.Point = &point
			want := int64(5000)
			switch order {
			case "owner clock behind":
				at = 900
				if err := writer.CloseOwnedPlay(ctx, point.PlayOwner, library.PlayManagerClosed, &at, nil); err != nil {
					t.Fatal(err)
				}
			case "observer clock behind":
				at = 900
			case "writer first":
				first, second = second, first
				end, late = late, end
				want = 7000
			}
			runs, err := first.Launches(ctx)
			if err != nil || len(runs) != 1 {
				t.Fatal(runs, err)
			}
			run = runs[0]
			if err := first.ReleaseObservedLaunch(ctx, run, end); err != nil {
				t.Fatal(err)
			}
			if err := second.ReleaseObservedLaunch(ctx, run, late); !errors.Is(err, library.ErrLaunchChanged) {
				t.Fatal("second settlement", err)
			}
			if err := writer.CheckpointPlay(ctx, point); !errors.Is(err, library.ErrPlayChanged) {
				t.Fatal("late checkpoint", err)
			}
			h, err := open().PlayHistory(ctx, work.ID)
			if err != nil || len(h.History) != 1 || h.Current != nil || h.TotalMs != want {
				t.Fatal("ledger after reopen", h, err)
			}
			row := h.History[0]
			if row.ClosedAtUtcMs == nil || *row.ClosedAtUtcMs < row.ConfirmedAtUtcMs || row.ConfirmedAtUtcMs != 1000+want {
				t.Fatalf("settlement predates committed evidence: %+v", row)
			}
		})
	}
}
