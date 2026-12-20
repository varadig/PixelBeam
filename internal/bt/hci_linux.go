package bt

import (
	"encoding/binary"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Scan lists the discoverable devices that may run PixelBeam. It takes about
// twenty seconds; a shorter inquiry often misses a GamePi20.
func Scan() ([]string, error) {
	const (
		hciInquiry  = 0x800448F0
		flushCache  = 1
		units       = 16 // of 1.28 s
		maxReplies  = 32
		header, rec = 10, 14
	)
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.BTPROTO_HCI)
	if err != nil {
		return nil, fmt.Errorf("Bluetooth search: %w", err)
	}
	defer unix.Close(fd)
	// struct hci_inquiry_req followed by the replies; device 0 is hci0.
	buf := make([]byte, header+maxReplies*rec)
	binary.NativeEndian.PutUint16(buf[2:], flushCache)
	copy(buf[4:], []byte{0x33, 0x8b, 0x9e, units, maxReplies})
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), hciInquiry, uintptr(unsafe.Pointer(&buf[0]))); errno != 0 {
		return nil, fmt.Errorf("Bluetooth search: %w", errno)
	}
	var out []string
	for i := range min(int(buf[8]), maxReplies) {
		r := buf[header+i*rec:]
		// Asking a PC, a phone or a speaker could pop up a pairing request on
		// it. A Linux PC has to do the searching itself.
		switch r[10] & 0x1f {
		case 1, 2, 4, 5, 7: // computer, phone, audio/video, peripheral, wearable
			continue
		}
		out = append(out, hostOf([6]uint8(r[:6])))
	}
	return out, nil
}

// The kernel's management interface; changing settings needs root.
const (
	opReadInfo        = 0x0004
	opSetPowered      = 0x0005
	opSetDiscoverable = 0x0006
	opSetConnectable  = 0x0007

	bitPowered      = 1 << 0
	bitConnectable  = 1 << 1
	bitDiscoverable = 1 << 3

	statusDenied = 0x14
)

func management(fd int, op uint16, params ...byte) ([]byte, error) {
	cmd := binary.LittleEndian.AppendUint16(nil, op)
	cmd = binary.LittleEndian.AppendUint16(cmd, 0) // hci0
	cmd = binary.LittleEndian.AppendUint16(cmd, uint16(len(params)))
	if _, err := unix.Write(fd, append(cmd, params...)); err != nil {
		return nil, err
	}
	buf := make([]byte, 1024)
	for {
		n, err := unix.Read(fd, buf)
		if err != nil {
			return nil, err
		}
		const commandComplete, commandStatus = 0x0001, 0x0002
		event := binary.LittleEndian.Uint16(buf)
		if n < 9 || (event != commandComplete && event != commandStatus) || binary.LittleEndian.Uint16(buf[6:]) != op {
			continue
		}
		switch buf[8] {
		case 0:
			return buf[9:n], nil
		case statusDenied:
			return nil, os.ErrPermission
		}
		return nil, fmt.Errorf("Bluetooth command 0x%04x: status 0x%02x", op, buf[8])
	}
}

func control() (int, error) {
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.BTPROTO_HCI)
	if err != nil {
		return 0, err
	}
	err = unix.Bind(fd, &unix.SockaddrHCI{Dev: 0xffff, Channel: unix.HCI_CHANNEL_CONTROL})
	if err == nil {
		err = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 3})
	}
	if err != nil {
		unix.Close(fd)
		return 0, err
	}
	return fd, nil
}

// Enable powers the adapter and makes it connectable and discoverable. It
// returns the earlier settings for Restore.
func Enable() (uint32, error) {
	fd, err := control()
	if err != nil {
		return 0, err
	}
	defer unix.Close(fd)
	info, err := management(fd, opReadInfo)
	if err != nil {
		return 0, err
	}
	if len(info) < 17 {
		return 0, fmt.Errorf("Bluetooth: short adapter information")
	}
	before := binary.LittleEndian.Uint32(info[13:])
	if before&bitPowered == 0 {
		if _, err := management(fd, opSetPowered, 1); err != nil {
			return before, err
		}
	}
	// bluetoothd otherwise accepts paired devices only.
	if _, err := management(fd, opSetConnectable, 1); err != nil {
		return before, err
	}
	_, err = management(fd, opSetDiscoverable, 1, 0, 0)
	return before, err
}

// Restore undoes Enable. The adapter stays powered: something else may use it
// by now.
func Restore(before uint32) error {
	fd, err := control()
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if before&bitDiscoverable == 0 {
		if _, err := management(fd, opSetDiscoverable, 0, 0, 0); err != nil {
			return err
		}
	}
	if before&bitConnectable == 0 {
		_, err = management(fd, opSetConnectable, 0)
	}
	return err
}
