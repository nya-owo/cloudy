package app

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// Cross-thread SetParent implicitly attaches the child thread's input queue to
// the taskbar thread, which caused repeated clicks on the app's taskbar icon
// to fail to minimize the main window. tbAttach must detach that thread-input
// link while keeping the child parented to the taskbar window.
func TestTbAttachDetachesThreadInput(t *testing.T) {
	procCreateWindowEx := user32.NewProc("CreateWindowExW")
	procDestroyWindow := user32.NewProc("DestroyWindow")

	type parentInfo struct {
		hwnd uintptr
		tid  uintptr
	}
	ready := make(chan parentInfo, 1)
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		tid, _, _ := procCurrentThreadTb.Call()
		cls := syscall.StringToUTF16Ptr("STATIC")
		hwnd, _, _ := procCreateWindowEx.Call(
			0x08000080, // WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW
			uintptr(unsafe.Pointer(cls)),
			0,
			0x80000000, // WS_POPUP (hidden)
			0, 0, 10, 10,
			0, 0, 0, 0,
		)
		ready <- parentInfo{hwnd: hwnd, tid: tid}
		if hwnd == 0 {
			return
		}
		var m struct {
			hwnd    uintptr
			message uint32
			wp, lp  uintptr
			time    uint32
			pt      [2]int32
			_       uint32
		}
		for {
			r, _, _ := procGetMessageTb.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procDispatchMsgTb.Call(uintptr(unsafe.Pointer(&m)))
		}
		procDestroyWindow.Call(hwnd)
	}()

	parent := <-ready
	if parent.hwnd == 0 {
		t.Fatal("failed to create hidden parent window")
	}
	defer func() {
		procPostThreadMsgTb.Call(parent.tid, tbQuit, 0, 0)
		<-done
	}()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	childTid, _, _ := procCurrentThreadTb.Call()
	if childTid == parent.tid {
		t.Fatal("expected distinct OS threads for parent and child windows")
	}

	makeChild := func() uintptr {
		cls := syscall.StringToUTF16Ptr("STATIC")
		hwnd, _, _ := procCreateWindowEx.Call(
			0x08000080,
			uintptr(unsafe.Pointer(cls)),
			0,
			0x80000000,
			0, 0, 1, 1,
			0, 0, 0, 0,
		)
		if hwnd == 0 {
			t.Fatal("failed to create hidden child window")
		}
		return hwnd
	}

	// Control check: raw cross-thread SetParent does attach the two threads.
	raw := makeChild()
	st, _, _ := procGetWindowLongPtrTb.Call(raw, ^uintptr(15))
	procSetWindowLongPtrTb.Call(raw, ^uintptr(15), st&^uintptr(0x80000000)|0x40000000|0x04000000)
	procSetParentTb.Call(raw, parent.hwnd)
	attached, _, _ := procAttachThreadInputTb.Call(childTid, parent.tid, 0)
	procDestroyWindow.Call(raw)
	if attached == 0 {
		t.Fatal("expected raw cross-thread SetParent to attach thread input")
	}

	// Under test: tbAttach keeps the parent relationship while detaching input.
	child := makeChild()
	defer procDestroyWindow.Call(child)
	if !tbAttach(child, parent.hwnd) {
		t.Fatal("tbAttach returned false")
	}
	if got := tbParent(child); got != parent.hwnd {
		t.Fatalf("tbParent = 0x%x, want 0x%x", got, parent.hwnd)
	}
	if stillAttached, _, _ := procAttachThreadInputTb.Call(childTid, parent.tid, 0); stillAttached != 0 {
		t.Fatal("tbAttach left child thread input attached to parent thread")
	}
}
