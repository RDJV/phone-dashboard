package main

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	bthAPI       = windows.NewLazySystemDLL("bluetoothapis.dll")
	bthFindFirst = bthAPI.NewProc("BluetoothFindFirstDevice")
	bthFindNext  = bthAPI.NewProc("BluetoothFindNextDevice")
	bthFindClose = bthAPI.NewProc("BluetoothFindDeviceClose")
	bthFindRadio = bthAPI.NewProc("BluetoothFindFirstRadio")
	bthRadioInfo = bthAPI.NewProc("BluetoothGetRadioInfo")
	bthRadioDone = bthAPI.NewProc("BluetoothFindRadioClose")
)

const (
	btprotoRFCOMM     = 3
	solRFCOMM         = 3
	soBTHAuthenticate = -0x7fffffff // 0x80000001
	soBTHEncrypt      = 2
)

// btSearch is BLUETOOTH_DEVICE_SEARCH_PARAMS.
type btSearch struct {
	size                                                uint32
	authenticated, remembered, unknown, connected, scan int32
	timeout                                             uint8
	radio                                               windows.Handle
}

// btInfo is BLUETOOTH_DEVICE_INFO.
type btInfo struct {
	size                                 uint32
	addr                                 uint64
	class                                uint32
	connected, remembered, authenticated int32
	seen, used                           windows.Systemtime
	name                                 [248]uint16
}

func systemRadio() *btRadio {
	if bthFindFirst.Find() != nil {
		return nil // for example Windows Server
	}
	return &btRadio{paired: btPaired, dial: btDial, self: btSelf, setup: "ms-settings:bluetooth"}
}

// btRadioInfo is BLUETOOTH_RADIO_INFO.
type btRadioInfo struct {
	size            uint32
	addr            uint64
	name            [248]uint16
	class           uint32
	subversion, man uint16
}

// btSelf returns the address of this computer. Without a radio, or with Bluetooth off, Windows finds none.
func btSelf() (uint64, error) {
	size := uint32(4) // BLUETOOTH_FIND_RADIO_PARAMS holds only its own size
	var radio windows.Handle
	h, _, e := bthFindRadio.Call(uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&radio)))
	if h == 0 {
		if errors.Is(e, windows.ERROR_NO_MORE_ITEMS) {
			return 0, errRadioOff
		}
		return 0, fmt.Errorf("finding the radio: %w", e)
	}
	defer bthRadioDone.Call(h)
	defer windows.CloseHandle(radio)
	i := btRadioInfo{}
	i.size = uint32(unsafe.Sizeof(i))
	if st, _, _ := bthRadioInfo.Call(uintptr(radio), uintptr(unsafe.Pointer(&i))); st != 0 {
		return 0, fmt.Errorf("reading the radio: %w", windows.Errno(st))
	}
	return i.addr, nil
}

// btPaired reads the list of Windows and does not search the surroundings, so this is quick.
func btPaired() (out []btDevice, err error) {
	q := btSearch{authenticated: 1, remembered: 1}
	q.size = uint32(unsafe.Sizeof(q))
	d := btInfo{}
	d.size = uint32(unsafe.Sizeof(d))
	h, _, e := bthFindFirst.Call(uintptr(unsafe.Pointer(&q)), uintptr(unsafe.Pointer(&d)))
	if h == 0 {
		if errors.Is(e, windows.ERROR_NO_MORE_ITEMS) {
			return nil, nil
		}
		return nil, fmt.Errorf("listing the paired devices: %w", e)
	}
	defer bthFindClose.Call(h)
	for {
		// Only computers (tablets too) and phones; no headphones, mice and such.
		if major := d.class >> 8 & 0x1f; d.authenticated != 0 && (major == 1 || major == 2) {
			out = append(out, btDevice{formatBTAddr(d.addr), windows.UTF16ToString(d.name[:])})
		}
		if ok, _, _ := bthFindNext.Call(h, uintptr(unsafe.Pointer(&d))); ok == 0 {
			return out, nil
		}
	}
}

type btSocket struct {
	h    windows.Handle
	once sync.Once
}

var startWSA = sync.OnceValue(func() error {
	var d windows.WSAData
	return windows.WSAStartup(0x0202, &d)
})

func btDial(addr uint64) (io.ReadWriteCloser, error) {
	if err := startWSA(); err != nil {
		return nil, err
	}
	service, err := windows.GUIDFromString("{" + btService + "}")
	if err != nil {
		return nil, err
	}
	h, err := windows.Socket(windows.AF_BTH, windows.SOCK_STREAM, btprotoRFCOMM)
	if err != nil {
		return nil, fmt.Errorf("socket: %w", err)
	}
	for _, o := range []int{soBTHAuthenticate, soBTHEncrypt} {
		if err := windows.SetsockoptInt(h, solRFCOMM, o, 1); err != nil {
			windows.Closesocket(h)
			return nil, fmt.Errorf("encryption: %w", err)
		}
	}
	if err := windows.Connect(h, &windows.SockaddrBth{BtAddr: addr, ServiceClassId: service}); err != nil {
		windows.Closesocket(h)
		return nil, err
	}
	return &btSocket{h: h}, nil
}

func (s *btSocket) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	var n, flags uint32
	buf := windows.WSABuf{Len: uint32(len(b)), Buf: &b[0]}
	if err := windows.WSARecv(s.h, &buf, 1, &n, &flags, nil, nil); err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}

func (s *btSocket) Write(b []byte) (int, error) {
	done := 0
	for done < len(b) {
		var n uint32
		buf := windows.WSABuf{Len: uint32(len(b) - done), Buf: &b[done]}
		if err := windows.WSASend(s.h, &buf, 1, &n, 0, nil, nil); err != nil {
			return done, err
		}
		done += int(n)
	}
	return done, nil
}

func (s *btSocket) Close() (err error) {
	s.once.Do(func() { err = windows.Closesocket(s.h) })
	return
}
