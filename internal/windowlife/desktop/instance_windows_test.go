//go:build windows && phase7qa

package desktop

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestSecondInstanceWaitsForVisibleWindow(t *testing.T) {
	key := fmt.Sprintf(`Local\Shionari-Phase7-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	first, err := claim(key)
	if err != nil || first == nil {
		t.Fatalf("first claim: %v", err)
	}
	defer first.Close()
	for range 2 {
		result := make(chan error, 1)
		go func() {
			other, err := claim(key)
			if other != nil {
				other.Close()
				err = fmt.Errorf("unexpected second owner")
			}
			result <- err
		}()
		if status, err := windows.WaitForSingleObject(first.request, 3000); err != nil || status != windows.WAIT_OBJECT_0 {
			t.Fatalf("no wake request: %d %v", status, err)
		}
		select {
		case err := <-result:
			t.Fatalf("completed without a new acknowledgement: %v", err)
		default:
		}
		first.confirmShown()
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
}
